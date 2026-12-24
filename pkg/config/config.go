package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

type Server struct {
	Host          string `mapstructure:"host"`
	Port          int    `mapstructure:"port"`
	AdvertiseAddr string `mapstructure:"advertise_addr"`
}

type MySQL struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	DB       string `mapstructure:"db"`
}

type Consul struct {
	Address string `mapstructure:"address"`
}

type UserSrv struct {
	Name string `mapstructure:"name"`
}

type Redis struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Password string `mapstructure:"password"`
}

type JWT struct {
	Key string `mapstructure:"key"`
}

type Config struct {
	Name    string  `mapstructure:"name"`
	Env     string  `mapstructure:"env"`
	Server  Server  `mapstructure:"server"`
	MySQL   MySQL   `mapstructure:"mysql"`
	Consul  Consul  `mapstructure:"consul"`
	UserSrv UserSrv `mapstructure:"user_srv"`
	Redis   Redis   `mapstructure:"redis"`
	JWT     JWT     `mapstructure:"jwt"`
}

// Load 读取 configs/<app>.yaml，支持 MXSHOP_ 前缀环境变量覆盖。
func Load(app string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(fmt.Sprintf("configs/%s.yaml", app))
	v.SetEnvPrefix("MXSHOP")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	return &cfg, nil
}
