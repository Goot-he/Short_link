package service

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"new_url/internal/global"
	"new_url/internal/model"
	"new_url/pkg/base62"
	errormsg "new_url/pkg/errrormsg"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

var customCode = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

type Repositories interface {
	CreateUrl(url model.UrlMap) (*model.CreateUrlResponse, error)
	FindShortUrl(shortUrl string) (*model.FindUrlResponse, error)   // 用于重定向
	FindLongUrl(longUrl string) (*model.GetShortUrlResponse, error) // 用于长链接已经存在的情况
	UpsertUrlCount(shortUrl string) error
}

type Cache interface {
	CreatUrl(ctx context.Context, req model.CreateUrlRequest) error
	FindShortUrl(ctx context.Context, req model.FindUrlRequest) (*model.FindUrlResponse, error)

	SaveToBloomFilter(shortUrl string)
	FindBloomFilter(shortUrl string) bool
}

type ShortCodeGenerator interface {
	CreateShortCode(snowFlakeID int64) string
}

type UrlService struct {
	repositories       Repositories
	cache              Cache
	shortCodeGenerator ShortCodeGenerator
}

func NewUrlService(repo Repositories, cache Cache) *UrlService {
	return &UrlService{
		repositories:       repo,
		cache:              cache,
		shortCodeGenerator: base62.NewShortCodeGenerator(),
	}
}

func (s *UrlService) CreateUrl(ctx context.Context, req model.CreateUrlRequest) (
	*model.CreateUrlResponse, int) {
	var mapping model.UrlMap
	now := time.Now().UTC()
	if req.ExpiredAt.IsZero() {
		req.ExpiredAt = now.Add(24 * time.Hour)
	}
	req.ExpiredAt = req.ExpiredAt.UTC().Truncate(time.Millisecond)
	target, err := url.Parse(req.LongUrl)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" ||
		strings.ContainsAny(req.LongUrl, " \t\r\n") || len(req.LongUrl) > 65535 ||
		(req.CustomUrl != "" && !customCode.MatchString(req.CustomUrl)) || !req.ExpiredAt.After(now) || req.ExpiredAt.Unix() >= 1<<31-1 {
		return nil, errormsg.INVALID_REQUEST
	}

	mapping.LongUrl = req.LongUrl
	mapping.ShortUrl = req.CustomUrl
	mapping.ExpiredAt = req.ExpiredAt

	existing, err := s.repositories.FindLongUrl(req.LongUrl)
	if err == nil {
		return &model.CreateUrlResponse{ShortUrl: existing.ShortUrl, ExpiredAt: existing.ExpiredAt}, errormsg.ERROR_LONGURL_AVAILABLE
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		global.Log.Error(err)
		return nil, errormsg.ERROR
	}
	mapping.IsCustom = req.CustomUrl != ""
	for attempt := 0; attempt < 6; attempt++ {
		mapping.Id = global.SF.GenerateID()
		if !mapping.IsCustom {
			mapping.ShortUrl = s.shortCodeGenerator.CreateShortCode(mapping.Id)
		}
		created, err := s.repositories.CreateUrl(mapping)
		if errors.Is(err, model.ErrShortCodeTaken) {
			if mapping.IsCustom {
				return nil, errormsg.ERROR_SHORTURL_AVAILABLE
			}
			continue
		}
		if err != nil {
			global.Log.Error(err)
			return nil, errormsg.ERROR
		}
		req.CustomUrl = mapping.ShortUrl
		s.cache.SaveToBloomFilter(mapping.ShortUrl)
		if err := s.cache.CreatUrl(ctx, req); err != nil {
			global.Log.Warn(err)
		}
		return created, errormsg.SUCCESS
	}
	return nil, errormsg.ERROR_GENERATE_SHORTURL_FAIL
}

func (s *UrlService) FindShortUrl(ctx context.Context, req model.FindUrlRequest) (
	*model.FindUrlResponse, error) {
	if s.cache.FindBloomFilter(req.ShortUrl) {
		cached, err := s.cache.FindShortUrl(ctx, req)
		if err == nil && cached != nil && cached.LongUrl != "" {
			if err := s.repositories.UpsertUrlCount(req.ShortUrl); err != nil {
				global.Log.Error(err)
			}
			return cached, nil
		}
		if err != nil && !errors.Is(err, redis.Nil) {
			global.Log.Warn(err)
		}
	}
	found, err := s.repositories.FindShortUrl(req.ShortUrl)
	if err != nil {
		return nil, err
	}
	s.cache.SaveToBloomFilter(req.ShortUrl)
	if err := s.cache.CreatUrl(ctx, model.CreateUrlRequest{CustomUrl: req.ShortUrl, LongUrl: found.LongUrl, ExpiredAt: found.ExpiredAt}); err != nil {
		global.Log.Warn(err)
	}
	return found, nil
}
