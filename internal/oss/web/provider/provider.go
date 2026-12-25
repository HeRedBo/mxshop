package provider

import (
	"net/http"
	"sync"
)

// Credentials 描述某个对象存储服务商的上传与回调配置。
type Credentials struct {
	AccessKeyID     string
	AccessKeySecret string
	Host            string
	UploadDir       string
	CallbackURL     string
	ExpireSeconds   int64
}

// CallbackRequest 封装回调验签所需的请求信息。
type CallbackRequest struct {
	Headers  http.Header
	Body     []byte
	URLPath  string // 解码前的 r.URL.Path 原样
	RawQuery string
	HTTPGet  func(url string) ([]byte, error) // 可注入，便于测试；为空时使用带超时的默认实现
}

// Signer 是对象存储服务商的插件接口。
type Signer interface {
	Name() string
	PolicyToken(cred Credentials) (map[string]any, error)
	VerifyCallback(req *CallbackRequest) error
}

var (
	registryMu sync.RWMutex
	registry   = make(map[string]Signer)
)

// Register 注册一个服务商实现，同名实现会被覆盖。
func Register(s Signer) {
	if s == nil {
		return
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[s.Name()] = s
}

// Get 按名称获取已注册的服务商实现。
func Get(name string) (Signer, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	s, ok := registry[name]
	return s, ok
}
