package snowflake

import (
	"fmt"
	"sync"
	"time"
)

// 时钟序列版本 1位符号位 + 41位时间戳 + 3位时钟序列 + 7位机器码 + 12位序列号
//
// 位布局(从高位到低位):
// [1位符号位][41位时间戳][3位时钟序列][7位机器码][12位序列号]
//
// 3 位时钟序列专职处理时钟回拨:时间戳回退时消耗一档序列,
// 保证 (时间戳,机器码,时钟序列,序列号) 四元组唯一。
//
// 注意:时钟序列不再兼作"单毫秒序列号耗尽后续发"的备用桶。
// 序列号用尽时直接阻塞到下一毫秒,避免同一时间戳下
// "借用"与"回拨"两种语义抢同一个计数器而导致 ID 撞车。
//
// 关键点:时钟序列在回拨之后不能立即归零,否则时钟再抖回来时会和历史 ID 撞车。
// 用 recoverUntil 记录恢复边界,真实时间越过它之后才允许时钟序列归零。

const (
	// 部分长度
	sequenceIDBits = 3  // 时钟序列位数
	workerIDBits   = 7  // 机器码位数
	sequenceBits   = 12 // 序列号位数

	// 最大值
	maxSequenceID = (1 << sequenceIDBits) - 1 // 时钟序列最大值(3位,即 7)
	maxWorkerID   = (1 << workerIDBits) - 1   // 机器码最大值(7位,即 127)
	maxSequence   = (1 << sequenceBits) - 1   // 序列号最大值(12位,即 4095)

	// 位移量
	workerIDShift   = sequenceBits                                 // 12
	sequenceIDShift = sequenceBits + workerIDBits                  // 19
	timestampShift  = sequenceIDBits + workerIDBits + sequenceBits // 22

	epoch = int64(1735660800000) // 起始时间戳(2025-01-01 UTC)

	// maxBackwardMs 小幅回拨阈值(毫秒)
	// 回拨幅度在此范围内,原地等待真实时间追平,不消耗时钟序列
	// 超过它才认为是真回拨,动用 3 位时钟序列
	maxBackwardMs = 100
)

type SnowflakeIDGenerator struct {
	workerID      int64
	sequence      int64 // 12 位序列号
	sequenceID    int64 // 3 位时钟序列
	lastTimestamp int64 // 上一次发号使用的时间戳
	recoverUntil  int64 // 恢复边界:真实时间越过它之后才允许 sequenceID 归零
	now           func() time.Time
	mu            sync.Mutex
}

// NewSnowflakeIDGenerator 雪花ID生成器
func NewSnowflakeIDGenerator(workerID int64) (*SnowflakeIDGenerator, error) {
	if workerID < 0 || workerID > maxWorkerID {
		return nil, fmt.Errorf("workerID out of range")
	}
	return &SnowflakeIDGenerator{
		now:           time.Now,
		workerID:      workerID,
		sequence:      0,
		sequenceID:    0, // 时钟序列ID初始值
		lastTimestamp: -1,
		recoverUntil:  0,
	}, nil
}

// currentTimestamp 取当前毫秒时间戳(相对 epoch)
func (s *SnowflakeIDGenerator) currentTimestamp() int64 {
	return s.now().UnixNano()/int64(time.Millisecond) - epoch
}

// waitForNextMillis 自旋等到下一毫秒
func (s *SnowflakeIDGenerator) waitForNextMillis(lastTimestamp int64) int64 {
	timestamp := s.currentTimestamp()
	for timestamp <= lastTimestamp {
		time.Sleep(time.Millisecond)
		timestamp = s.currentTimestamp()
	}
	return timestamp
}

// GenerateID 生成 64 位全局唯一 ID
func (s *SnowflakeIDGenerator) GenerateID() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	timestamp := s.currentTimestamp()

	switch {
	// 情况一:时间正常前进
	case timestamp > s.lastTimestamp:
		s.sequence = 0
		// 只有真实时间越过恢复边界,时钟序列才允许归零
		// 否则回拨期间每次时间恢复都清零,二次回拨必然和历史 ID 冲突
		if timestamp > s.recoverUntil {
			s.sequenceID = 0
		}
		s.lastTimestamp = timestamp

	// 情况二:同一毫秒内连续发号
	case timestamp == s.lastTimestamp:
		if s.sequence < maxSequence {
			s.sequence++ // 序列号还有余量,直接递增
		} else {
			// 序列号用尽:阻塞到下一毫秒,不借用时钟序列
			// 时钟序列只服务于回拨,借用会污染回拨代际、导致 ID 撞车
			timestamp = s.waitForNextMillis(s.lastTimestamp)
			s.lastTimestamp = timestamp
			s.sequence = 0
			if timestamp > s.recoverUntil {
				s.sequenceID = 0
			}
		}

	// 情况三:时钟回拨(当前时间戳小于上次发号时间戳)
	default:
		offset := s.lastTimestamp - timestamp
		if offset <= maxBackwardMs {
			// 小幅回拨(常见于 NTP 微调):等待真实时间追平,不浪费时钟序列
			timestamp = s.waitForNextMillis(s.lastTimestamp)
			s.sequence = 0
			if timestamp > s.recoverUntil {
				s.sequenceID = 0
			}
			s.lastTimestamp = timestamp
		} else if s.sequenceID < maxSequenceID {
			// 大幅回拨:消耗一档时钟序列,保证四元组唯一
			s.sequenceID++
			s.sequence = 0
			// 恢复边界单调抬高:取回拨前的时刻与已有边界的较大值
			// 连续回拨时边界不能后退,否则时钟序列会被过早清零
			if s.lastTimestamp > s.recoverUntil {
				s.recoverUntil = s.lastTimestamp
			}
			s.lastTimestamp = timestamp
		} else {
			// 8 档时钟序列全部用尽,退化为阻塞等待真实时间追上
			timestamp = s.waitForNextMillis(max(s.lastTimestamp, s.recoverUntil))
			s.lastTimestamp = timestamp
			s.sequence = 0
			s.sequenceID = 0
		}
	}

	// 组装:时间戳 | 时钟序列 | 机器码 | 序列号
	id := (timestamp << timestampShift) |
		(s.sequenceID << sequenceIDShift) |
		(s.workerID << workerIDShift) |
		s.sequence

	return id
}
