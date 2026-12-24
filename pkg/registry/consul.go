package registry

import (
	"fmt"
	"net"
	"strconv"

	"github.com/hashicorp/consul/api"
)

type Service struct {
	Name    string
	ID      string
	Address string
	Port    int
	Tags    []string
}

// Register 向 Consul 注册服务并返回客户端。
func Register(consulAddr string, svc Service) (*api.Client, error) {
	cfg := api.DefaultConfig()
	cfg.Address = consulAddr

	client, err := api.NewClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("new consul client: %w", err)
	}

	registration := &api.AgentServiceRegistration{
		Name:    svc.Name,
		ID:      svc.ID,
		Address: svc.Address,
		Port:    svc.Port,
		Tags:    svc.Tags,
		Check: &api.AgentServiceCheck{
			GRPC:                           fmt.Sprintf("%s:%d", svc.Address, svc.Port),
			Timeout:                        "5s",
			Interval:                       "5s",
			DeregisterCriticalServiceAfter: "30s",
		},
	}
	if err := client.Agent().ServiceRegister(registration); err != nil {
		return nil, fmt.Errorf("register service: %w", err)
	}
	return client, nil
}

func Deregister(client *api.Client, serviceID string) error {
	return client.Agent().ServiceDeregister(serviceID)
}

// Discover 从 Consul 取一个健康节点，返回 "host:port"。
func Discover(consulAddr, serviceName string) (string, error) {
	cfg := api.DefaultConfig()
	cfg.Address = consulAddr

	client, err := api.NewClient(cfg)
	if err != nil {
		return "", fmt.Errorf("new consul client: %w", err)
	}

	entries, _, err := client.Health().Service(serviceName, "", true, nil)
	if err != nil {
		return "", fmt.Errorf("query healthy service %s: %w", serviceName, err)
	}
	for _, entry := range entries {
		if entry.Service == nil {
			continue
		}
		host := entry.Service.Address
		if host == "" && entry.Node != nil {
			host = entry.Node.Address
		}
		return net.JoinHostPort(host, strconv.Itoa(entry.Service.Port)), nil
	}
	return "", fmt.Errorf("no healthy instance for service %s", serviceName)
}
