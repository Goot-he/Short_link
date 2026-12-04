CREATE TABLE IF NOT EXISTS url_maps (
    id BIGINT comment"编号 雪花算法生成唯一编号" PRIMARY KEY,
    long_url TEXT comment"初始url" NOT NULL,
    short_url VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin comment"生成的短url" NOT NULL ,
    is_custom bool comment"是否是自定义的短url" DEFAULT FALSE,
    expired_at TIMESTAMP(3) comment"过期时间 时间戳存储" NOT NULL ,
    created_at timestamp comment"创建时间 时间戳存储" NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX uq_url_maps_short_url ON url_maps(short_url);
CREATE INDEX idx_expired_at ON url_maps(expired_at);

CREATE TABLE count
(
    id bigint unsigned not null auto_increment primary key,
    created_at datetime null comment "创建时间",
    deleted_at datetime null comment "删除时间",
    short_url VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin not null comment "短链接ID",
    counts bigint unsigned not null default 0 comment "计数"
) comment "短链接访问计数表";

ALTER TABLE count ADD UNIQUE INDEX idx_short_url(short_url);
ALTER TABLE count ADD last_visited_at datetime;
