package cache

import (
	"context"
	"errors"
	"new_url/internal/model"
	"time"

	"github.com/redis/go-redis/v9"
)

func NewPreHeatCache() {

}

// preHeatBatchSize 每批 pipeline 携带的命令数
// 一批 500 条,一万条就是 20 次网络往返,而不是一万次
const preHeatBatchSize = 500

// PreHeatData 把热点短链写入 Redis
//
// 对每一条数据的处理:
//   - key 已存在:只续期 TTL,不覆盖 value(用 GETEX,一条命令完成"读旧值+改 TTL")
//   - key 不存在:SET 写入 value 和 TTL
//   - 数据库里已过期:直接跳过,不进缓存
//
// TTL 一律用 url_maps.expired_at 的剩余时间,不写死 24 小时。
// 否则缓存会比数据库活得更久,用户能跳转到一个本该失效的短链。
func (c *Cache) PreHeatData(ctx context.Context, data []model.UrlMap) error {
	for start := 0; start < len(data); start += preHeatBatchSize {
		end := start + preHeatBatchSize
		if end > len(data) {
			end = len(data)
		}
		if err := c.preHeatBatch(ctx, data[start:end]); err != nil {
			return err
		}
	}
	return nil
}

// preHeatBatch 分两轮 pipeline:
// 第一轮批量 GETEX,给已存在的 key 续期;
// 第二轮只给返回 redis.Nil(不存在)的 key 补 SET。
func (c *Cache) preHeatBatch(ctx context.Context, batch []model.UrlMap) error {
	type item struct {
		url model.UrlMap
		ttl time.Duration
	}

	items := make([]item, 0, len(batch))
	pipe := c.rdb.Pipeline()
	getexCmds := make([]*redis.StringCmd, 0, len(batch))

	for _, u := range batch {
		if u.ShortUrl == "" {
			continue
		}
		ttl := time.Until(u.ExpiredAt)
		if ttl <= 0 {
			continue // 已过期,不进缓存
		}
		items = append(items, item{url: u, ttl: ttl})

		// GETEX:key 存在则只更新 TTL 并返回旧值;不存在返回 redis.Nil
		// 不覆盖 value,避免把别的请求刚写入的新值冲掉
		// go-redis 会根据 ttl 精度自动选择 PX / EX
		getexCmds = append(getexCmds, pipe.GetEx(ctx, u.ShortUrl, ttl))
	}

	if len(items) == 0 {
		return nil
	}

	// pipeline 里只要有 key 不存在,Exec 就会返回 redis.Nil,这是正常情况不是故障
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return err
	}

	missPipe := c.rdb.Pipeline()
	missCount := 0
	for i, it := range items {
		if errors.Is(getexCmds[i].Err(), redis.Nil) {
			missPipe.Set(ctx, it.url.ShortUrl, it.url.LongUrl, it.ttl)
			missCount++
		}
	}

	if missCount == 0 {
		return nil // 全部命中已有 key,只续了 TTL,不用第二轮
	}

	if _, err := missPipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return err
	}
	return nil
}
