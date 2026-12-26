package app

import (
	"context"
	"fmt"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"go.uber.org/zap"
)

// Server 定义可被 App 托管的服务生命周期接口。
type Server interface {
	Name() string
	Addr() string
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// App 负责统一启动、监听信号并确定性退出多个 Server。
type App struct {
	name        string
	env         string
	servers     []Server
	stopTimeout time.Duration
	preStop     []func(context.Context) error
	postStop    []func(context.Context) error
	logFields   []zap.Field
}

// New 创建 App，默认退出超时为 10s。
func New(name string, opts ...Option) *App {
	o := options{stopTimeout: 10 * time.Second}
	for _, opt := range opts {
		opt(&o)
	}
	return &App{
		name:        name,
		env:         o.env,
		servers:     o.servers,
		stopTimeout: o.stopTimeout,
		preStop:     o.preStop,
		postStop:    o.postStop,
		logFields:   o.logFields,
	}
}

// Run 启动所有 Server 并阻塞运行，直到收到退出信号或某个 Server 返回错误。
// 退出阶段按 PreStop → Server.Stop（按注册顺序）→ PostStop → 等待 Start 结束 执行；
// 退出阶段的 hook/stop 错误仅记录日志，只有运行期 Server 错误会作为返回值返回。
func (a *App) Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, len(a.servers))
	var wg sync.WaitGroup

	addrs := make([]string, 0, len(a.servers))
	for _, s := range a.servers {
		s := s
		addrs = append(addrs, s.Addr())
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.Start(ctx); err != nil {
				errCh <- fmt.Errorf("%s server: %w", s.Name(), err)
			}
		}()
	}

	zap.L().Info(a.name+" started", append([]zap.Field{zap.String("env", a.env)}, append(a.logFields, zap.String("listen", strings.Join(addrs, ",")))...)...)

	var firstErr error
	select {
	case err := <-errCh:
		firstErr = err
		zap.L().Error("server failed", zap.Error(err))
	case <-ctx.Done():
		zap.L().Info("收到退出信号")
	}
	stop()

	for _, fn := range a.preStop {
		if fn == nil {
			continue
		}
		hctx, cancel := context.WithTimeout(context.Background(), a.stopTimeout)
		err := fn(hctx)
		cancel()
		if err != nil {
			zap.L().Error("pre-stop hook failed", zap.Error(err))
		}
	}

	for _, s := range a.servers {
		sctx, cancel := context.WithTimeout(context.Background(), a.stopTimeout)
		err := s.Stop(sctx)
		cancel()
		if err != nil {
			zap.L().Error("stop server failed", zap.String("server", s.Name()), zap.Error(err))
		}
	}

	for _, fn := range a.postStop {
		if fn == nil {
			continue
		}
		hctx, cancel := context.WithTimeout(context.Background(), a.stopTimeout)
		err := fn(hctx)
		cancel()
		if err != nil {
			zap.L().Error("post-stop hook failed", zap.Error(err))
		}
	}

	wg.Wait()
	zap.L().Info(a.name + " 已退出")
	return firstErr
}
