package logger

import (
	"os"

	"github.com/sirupsen/logrus"
)

var std = logrus.New()

func init() {
	registerAdapter("std", std)
	std.SetOutput(os.Stdout)
	//设置打印位置，重定向到终端。
}
