package app

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/HeRedBo/mxshop/pkg/metrics"
)

// HTTPServer 封装 http.Server 的生命周期，并在启动时补齐基础路由。
type HTTPServer struct {
	name string
	srv  *http.Server
	env  string
}

// NewHTTPServer 创建 HTTP Server 适配器。
func NewHTTPServer(name string, srv *http.Server, env string) *HTTPServer {
	return &HTTPServer{name: name, srv: srv, env: env}
}

func (s *HTTPServer) Name() string {
	return s.name
}

func (s *HTTPServer) Addr() string {
	return s.srv.Addr
}

// Start 补齐基础路由后启动 HTTP 服务；正常关闭返回 nil。
func (s *HTTPServer) Start(ctx context.Context) error {
	if engine, ok := s.srv.Handler.(*gin.Engine); ok {
		ensureRoutes(engine, s.env)
	}
	if err := s.srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Stop 优雅关闭 HTTP 服务。
func (s *HTTPServer) Stop(ctx context.Context) error {
	return s.srv.Shutdown(ctx)
}

// ensureRoutes 为 gin.Engine 补齐 /healthz、/metrics，并在 dev 环境注册 pprof 路由。
func ensureRoutes(r *gin.Engine, env string) {
	routes := make(map[string]struct{}, len(r.Routes()))
	for _, ri := range r.Routes() {
		routes[ri.Method+" "+ri.Path] = struct{}{}
	}

	if _, ok := routes["GET /healthz"]; !ok {
		r.GET("/healthz", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		})
	}
	if _, ok := routes["GET /metrics"]; !ok {
		r.GET("/metrics", metrics.Handler())
	}
	if env == "dev" {
		hasPprof := false
		for key := range routes {
			if strings.Contains(key, " /debug/pprof") {
				hasPprof = true
				break
			}
		}
		if !hasPprof {
			registerPprof(r)
		}
	}
}
