package model

import (
	"errors"
	"time"
)

var ErrShortCodeTaken = errors.New("short code already exists")

type UrlMap struct {
	Id        int64     `json:"id" gorm:"primaryKey;type:bigint;autoIncrement:false"`
	LongUrl   string    `json:"long_url"`
	ShortUrl  string    `json:"short_url" gorm:"type:varchar(32) CHARACTER SET ascii COLLATE ascii_bin;uniqueIndex:uq_url_maps_short_url"`
	IsCustom  bool      `json:"is_custom"`
	ExpiredAt time.Time `json:"expired_at" gorm:"column:expired_at"`
}

type CreateUrlRequest struct {
	LongUrl   string    `json:"long_url"`
	CustomUrl string    `json:"custom_url"`
	ExpiredAt time.Time `json:"expired_at"`
}

type CreateUrlResponse struct {
	ShortUrl  string    `json:"short_url"`
	ExpiredAt time.Time `json:"expired_at"`
}

type FindUrlRequest struct {
	ShortUrl string `json:"short_url"`
}

type FindUrlResponse struct {
	LongUrl   string    `json:"long_url"`
	ExpiredAt time.Time `json:"expired_at"`
}

type GetShortUrlResponse struct {
	ShortUrl  string    `json:"short_url"`
	ExpiredAt time.Time `json:"expired_at"`
}
