package app

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// Option 定义 App 的配置选项。
type Option func(*options)

type options struct {
	env         string
	servers     []Server
	stopTimeout time.Duration
	preStop     []func(context.Context) error
	postStop    []func(context.Context) error
	logFields   []zap.Field
}

// WithEnv 设置运行环境（如 dev、prod）。
func WithEnv(env string) Option {
	return func(o *options) {
		o.env = env
	}
}

// WithServer 注册需要托管的 Server（可多次调用）。
func WithServer(servers ...Server) Option {
	return func(o *options) {
		o.servers = append(o.servers, servers...)
	}
}

// WithStopTimeout 设置退出阶段单个步骤的超时时间，默认 10s。
func WithStopTimeout(d time.Duration) Option {
	return func(o *options) {
		o.stopTimeout = d
	}
}

// WithPreStop 追加退出前执行的 hook（在停止 Server 之前按注册顺序执行）。
func WithPreStop(fns ...func(context.Context) error) Option {
	return func(o *options) {
		o.preStop = append(o.preStop, fns...)
	}
}

// WithPostStop 追加退出后执行的 hook（在停止 Server 之后按注册顺序执行）。
func WithPostStop(fns ...func(context.Context) error) Option {
	return func(o *options) {
		o.postStop = append(o.postStop, fns...)
	}
}

// WithLogFields 追加启动日志字段。
func WithLogFields(fs ...zap.Field) Option {
	return func(o *options) {
		o.logFields = append(o.logFields, fs...)
	}
}
