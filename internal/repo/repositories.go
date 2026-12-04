package repo

import (
	"errors"
	"strings"
	"time"

	"new_url/internal/global"
	"new_url/internal/model"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

type UrlRepoUser struct {
	Db *gorm.DB
}

func NewUrlRepoUser() *UrlRepoUser {
	return &UrlRepoUser{
		Db: global.DB,
	}
}

func (r *UrlRepoUser) CreateUrl(url model.UrlMap) (*model.CreateUrlResponse, error) {
	// 将数据存入数据库
	err := r.Db.Create(&url).Error
	if err != nil {
		var duplicate *mysql.MySQLError
		if errors.As(err, &duplicate) && duplicate.Number == 1062 {
			if strings.Contains(duplicate.Message, "uq_url_maps_short_url") {
				return nil, model.ErrShortCodeTaken
			}
			// Older installations can have a differently named unique index.
			var count int64
			if lookupErr := r.Db.Model(&model.UrlMap{}).Where("short_url = ?", url.ShortUrl).Count(&count).Error; lookupErr == nil && count > 0 {
				return nil, model.ErrShortCodeTaken
			}
		}
		return nil, err
	}

	return &model.CreateUrlResponse{
		ShortUrl:  url.ShortUrl,
		ExpiredAt: url.ExpiredAt,
	}, nil
}

// FindShortUrl 传入一个短链接参数 返回一个长链接
func (r *UrlRepoUser) FindShortUrl(shortUrl string) (
	*model.FindUrlResponse, error) {
	// 查找数据库
	var url model.UrlMap
	err := r.Db.Where("short_url = ? AND expired_at > CURRENT_TIMESTAMP(3)", shortUrl).First(&url).Error

	if err != nil {
		return nil, err
	}

	return &model.FindUrlResponse{
		LongUrl:   url.LongUrl,
		ExpiredAt: url.ExpiredAt,
	}, err
}

// FindLongUrl 传入一个长链接参数 根据这个长链接找对应的短链接 用在长链接已经存在的情况下
func (r *UrlRepoUser) FindLongUrl(longUrl string) (
	*model.GetShortUrlResponse, error) {
	var url model.UrlMap
	err := r.Db.Where("long_url = ? AND expired_at > CURRENT_TIMESTAMP(3)", longUrl).First(&url).Error
	if err != nil {
		return nil, err
	}

	return &model.GetShortUrlResponse{
		ShortUrl:  url.ShortUrl,
		ExpiredAt: url.ExpiredAt,
	}, nil
}

// DeleteExpiredUrls 删除所有过期的短链接
func (r *UrlRepoUser) DeleteExpiredUrls() error {
	return r.Db.Where("expired_at <= ?", time.Now()).Delete(&model.UrlMap{}).Error
}

// UpsertUrlCount 插入或者更新短链访问记录
func (r *UrlRepoUser) UpsertUrlCount(shortUrl string) error {
	return r.Db.Exec(`
		INSERT INTO count (short_url, counts, last_visited_at)
		VALUES (?, 1, NOW())
		ON DUPLICATE KEY UPDATE
			counts   = counts + 1,
			last_visited_at = NOW()
	`, shortUrl).Error
	// ON DUPLICATE KEY UPDATE 表示如果撞上了数据库的唯一索引冲突就执行更新逻辑
}

// GetMostCountUrls 返回访问量最高的 10000 条未过期短链
// 排序规则:访问次数降序,次数相同(或从未被访问)的按创建时间倒序补位
func (r *UrlRepoUser) GetMostCountUrls() []model.UrlMap {
	const preHeatLimit = 10000

	var urls []model.UrlMap

	// count 表可能为空(冷启动),用 LEFT JOIN 保证仍能按创建时间取到数据
	err := r.Db.
		Table("url_maps AS u").
		Select("u.id, u.long_url, u.short_url, u.is_custom, u.expired_at").
		Joins("LEFT JOIN `count` AS c ON c.short_url = u.short_url AND c.deleted_at IS NULL").
		Where("u.expired_at > ?", time.Now()).
		Order("COALESCE(c.counts, 0) DESC").
		Order("u.id DESC").
		Limit(preHeatLimit).
		Find(&urls).Error

	if err != nil {
		global.Log.Errorf("查询热点短链失败: %v", err)
		return nil
	}

	return urls
}
