package app

import (
	"context"
	"errors"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

// GRPCServer 封装 gRPC Server 的生命周期、健康检查与反射服务。
type GRPCServer struct {
	name   string
	srv    *grpc.Server
	lis    net.Listener
	health *health.Server
}

// NewGRPCServer 创建 gRPC Server 适配器，注册健康检查与反射服务。
func NewGRPCServer(name string, srv *grpc.Server, lis net.Listener) *GRPCServer {
	hs := health.NewServer()
	grpc_health_v1.RegisterHealthServer(srv, hs)
	hs.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING)
	reflection.Register(srv)
	return &GRPCServer{
		name:   name,
		srv:    srv,
		lis:    lis,
		health: hs,
	}
}

func (s *GRPCServer) Name() string {
	return s.name
}

func (s *GRPCServer) Addr() string {
	return s.lis.Addr().String()
}

// Start 启动 gRPC 服务；正常停止返回 nil。
func (s *GRPCServer) Start(ctx context.Context) error {
	if err := s.srv.Serve(s.lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return err
	}
	return nil
}

// Stop 先将健康检查置为 NOT_SERVING，再优雅停止；超时后强制停止。
func (s *GRPCServer) Stop(ctx context.Context) error {
	s.health.SetServingStatus("", grpc_health_v1.HealthCheckResponse_NOT_SERVING)
	done := make(chan struct{})
	go func() {
		s.srv.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		s.srv.Stop()
		return ctx.Err()
	}
}
