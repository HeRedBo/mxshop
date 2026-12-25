package config

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
	"github.com/spf13/viper"
)

type Server struct {
	Host          string `mapstructure:"host" json:"host"`
	Port          int    `mapstructure:"port" json:"port"`
	AdvertiseAddr string `mapstructure:"advertise_addr" json:"advertise_addr"`
}

type MySQL struct {
	Host     string `mapstructure:"host" json:"host"`
	Port     int    `mapstructure:"port" json:"port"`
	User     string `mapstructure:"user" json:"user"`
	Password string `mapstructure:"password" json:"password"`
	DB       string `mapstructure:"db" json:"db"`
}

type Consul struct {
	Address string `mapstructure:"address" json:"address"`
}

type Nacos struct {
	Host      string `mapstructure:"host" json:"host"`
	Port      uint64 `mapstructure:"port" json:"port"`
	Namespace string `mapstructure:"namespace" json:"namespace"`
	Group     string `mapstructure:"group" json:"group"`
	DataID    string `mapstructure:"data_id" json:"data_id"`
	User      string `mapstructure:"user" json:"user"`
	Password  string `mapstructure:"password" json:"password"`
}

type UserSrv struct {
	Name string `mapstructure:"name" json:"name"`
}

type GoodsSrv struct {
	Name string `mapstructure:"name" json:"name"`
}

type InventorySrv struct {
	Name string `mapstructure:"name" json:"name"`
}

type OrderSrv struct {
	Name string `mapstructure:"name" json:"name"`
}

type UseropSrv struct {
	Name string `mapstructure:"name" json:"name"`
}

type OSSProvider struct {
	AccessKeyID     string `mapstructure:"access_key_id" json:"access_key_id"`
	AccessKeySecret string `mapstructure:"access_key_secret" json:"access_key_secret"`
	Host            string `mapstructure:"host" json:"host"`
	UploadDir       string `mapstructure:"upload_dir" json:"upload_dir"`
	CallbackURL     string `mapstructure:"callback_url" json:"callback_url"`
	ExpireSeconds   int64  `mapstructure:"expire_seconds" json:"expire_seconds"`
}

type OSSConfig struct {
	Provider  string                 `mapstructure:"provider" json:"provider"`
	Providers map[string]OSSProvider `mapstructure:"providers" json:"providers"`
}

type Es struct {
	Host     string `mapstructure:"host"     json:"host"`
	Port     int    `mapstructure:"port"     json:"port"`
	User     string `mapstructure:"user"     json:"user"`
	Password string `mapstructure:"password" json:"password"`
	Index    string `mapstructure:"index"    json:"index"`
}

type Redis struct {
	Host     string `mapstructure:"host" json:"host"`
	Port     int    `mapstructure:"port" json:"port"`
	Password string `mapstructure:"password" json:"password"`
	DB       int    `mapstructure:"db" json:"db"`
}

type JWT struct {
	Key string `mapstructure:"key" json:"key"`
}

type AliPay struct {
	AppID        string `mapstructure:"app_id" json:"app_id"`
	PrivateKey   string `mapstructure:"private_key" json:"private_key"`
	AliPublicKey string `mapstructure:"ali_public_key" json:"ali_public_key"`
	NotifyURL    string `mapstructure:"notify_url" json:"notify_url"`
	ReturnURL    string `mapstructure:"return_url" json:"return_url"`
}

type Tracing struct {
	Endpoint   string  `mapstructure:"endpoint" json:"endpoint"`
	SampleRate float64 `mapstructure:"sample_rate" json:"sample_rate"`
}

type Config struct {
	Name         string       `mapstructure:"name" json:"name"`
	Env          string       `mapstructure:"env" json:"env"`
	Server       Server       `mapstructure:"server" json:"server"`
	MySQL        MySQL        `mapstructure:"mysql" json:"mysql"`
	Consul       Consul       `mapstructure:"consul" json:"consul"`
	Nacos        Nacos        `mapstructure:"nacos" json:"nacos"`
	UserSrv      UserSrv      `mapstructure:"user_srv" json:"user_srv"`
	GoodsSrv     GoodsSrv     `mapstructure:"goods_srv" json:"goods_srv"`
	InventorySrv InventorySrv `mapstructure:"inventory_srv" json:"inventory_srv"`
	OrderSrv     OrderSrv     `mapstructure:"order_srv" json:"order_srv"`
	UseropSrv    UseropSrv    `mapstructure:"userop_srv" json:"userop_srv"`
	Redis        Redis        `mapstructure:"redis" json:"redis"`
	Es           Es           `mapstructure:"es" json:"es"`
	JWT          JWT          `mapstructure:"jwt" json:"jwt"`
	AliPay       AliPay       `mapstructure:"alipay" json:"alipay"`
	OSS          OSSConfig    `mapstructure:"oss" json:"oss"`
	Tracing      Tracing      `mapstructure:"tracing" json:"tracing"`
}

// Load 读取 configs/<app>.yaml 引导配置，配置了 nacos 时再从 Nacos 拉 JSON 覆盖。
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

	if cfg.Nacos.Host != "" {
		if err := loadNacos(&cfg); err != nil {
			return nil, err
		}
	}
	return &cfg, nil
}

func loadNacos(cfg *Config) error {
	clientConfig := constant.ClientConfig{
		NamespaceId:         cfg.Nacos.Namespace,
		TimeoutMs:           5000,
		NotLoadCacheAtStart: true,
		LogDir:              "tmp/nacos/log",
		CacheDir:            "tmp/nacos/cache",
		LogLevel:            "info",
	}
	if cfg.Nacos.User != "" {
		clientConfig.Username = cfg.Nacos.User
		clientConfig.Password = cfg.Nacos.Password
	}

	client, err := clients.NewConfigClient(vo.NacosClientParam{
		ClientConfig:  &clientConfig,
		ServerConfigs: []constant.ServerConfig{{IpAddr: cfg.Nacos.Host, Port: cfg.Nacos.Port}},
	})
	if err != nil {
		return fmt.Errorf("new nacos config client: %w", err)
	}

	content, err := client.GetConfig(vo.ConfigParam{
		DataId: cfg.Nacos.DataID,
		Group:  cfg.Nacos.Group,
	})
	if err != nil {
		return fmt.Errorf("get nacos config %s: %w", cfg.Nacos.DataID, err)
	}
	if content == "" {
		return fmt.Errorf("nacos config %s is empty", cfg.Nacos.DataID)
	}

	if err := json.Unmarshal([]byte(content), cfg); err != nil {
		return fmt.Errorf("unmarshal nacos config %s: %w", cfg.Nacos.DataID, err)
	}
	return nil
}
