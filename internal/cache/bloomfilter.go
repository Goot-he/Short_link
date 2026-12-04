package cache

import (
	"github.com/bits-and-blooms/bloom/v3"
	"sync"
	//"new_url/internal/global"
)

var bloomMu sync.RWMutex

var BF *bloom.BloomFilter

// SaveToBloomFilter 将数据存入到布隆过滤器
func (c *Cache) SaveToBloomFilter(shortUrl string) {
	bloomMu.Lock()
	defer bloomMu.Unlock()
	c.bf.AddString(shortUrl)
}

// FindBloomFilter 查找数据是否在布隆过滤器里面
func (c *Cache) FindBloomFilter(shortUrl string) bool {
	bloomMu.RLock()
	defer bloomMu.RUnlock()
	IsFind := c.bf.TestString(shortUrl)
	return IsFind
}
