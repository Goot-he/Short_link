package global

import (
	"new_url/config"
	"new_url/database/Db"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	//"new_url/internal/cache"
	"new_url/pkg/snowflake"
)

var (
	err error
	DB  *gorm.DB
	Rdb *redis.Client
	SF  *snowflake.SnowflakeIDGenerator
	Log = logrus.New()
)

// InitGlobalObject 初始化全局对象
func InitGlobalObject() error {
	DB = Db.NewDB()
	Rdb = Db.NewRedis()
	SF, err = snowflake.NewSnowflakeIDGenerator(config.GlobalCfg.SnowFlake.MachineID)
	return err
}
