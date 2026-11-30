package job

import (
	"context"
	"fmt"
	"new_url/internal/global"
	"new_url/internal/model"
	"time"
)

// preHeatTimeout 预热整体超时,防止启动时被 MySQL/Redis 拖死
const preHeatTimeout = 60 * time.Second

type cache interface {
	PreHeatData(ctx context.Context, data []model.UrlMap) error // 将指定数据进行预热
}

type db interface {
	GetMostCountUrls() []model.UrlMap // 从数据库里面拿取需要预热的数据
}

type Job struct {
	Cache cache
	Db    db
}

func NewJob(cache cache, db db) *Job {
	return &Job{
		Cache: cache,
		Db:    db,
	}
}

// PreHeat 在程序启动的时候做缓存预热
//
// 流程:从 MySQL 取访问量最高的短链 -> 写入 Redis(已存在则只续期 TTL)
// 预热失败只记日志,不 panic:预热是加速手段,不是服务可用性的前提。
// 缓存没热起来,请求照样能走"缓存未命中 -> 查 MySQL"这条兜底链路。
func (j *Job) PreHeat(ctx context.Context) error {
	start := time.Now()

	if j.Cache == nil || j.Db == nil {
		global.Log.Warn("[preheat] cache 或 db 未注入,跳过预热")
		return fmt.Errorf("cache 或 db 未注入,跳过预热")
	}

	data := j.Db.GetMostCountUrls()
	if len(data) == 0 {
		global.Log.Info("[preheat] 没有可预热的数据,跳过")
		return fmt.Errorf("没有可预热的数据,跳过")
	}

	if err := j.Cache.PreHeatData(ctx, data); err != nil {
		global.Log.Errorf("[preheat] 预热失败: %v", err)
		return err
	}

	global.Log.Infof("[preheat] 预热完成: %d 条,耗时 %s", len(data), time.Since(start))
	return nil
}
