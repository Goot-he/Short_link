package cache

import (
	"context"
	"new_url/internal/model"
	"time"
)

func NewPreHeatCache() {

}

// preHeatBatchSize 每批 pipeline 携带的命令数
// 一批 500 条,一万条就是 20 次网络往返,而不是一万次
const preHeatBatchSize = 500

// PreHeatData caches active mappings with their database expiration.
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

func (c *Cache) preHeatBatch(ctx context.Context, batch []model.UrlMap) error {
	pipe := c.rdb.Pipeline()
	for _, u := range batch {
		if u.ShortUrl != "" && u.ExpiredAt.After(time.Now()) {
			pipe.Do(ctx, "SET", u.ShortUrl, u.LongUrl, "PXAT", u.ExpiredAt.UnixMilli())
		}
	}
	_, err := pipe.Exec(ctx)
	return err
}
