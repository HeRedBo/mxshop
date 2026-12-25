package search

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/elastic/go-elasticsearch/v8"

	"github.com/HeRedBo/mxshop/pkg/config"
)

const defaultIndex = "mxshop_goods"

// Client 封装 Elasticsearch 客户端与商品索引名。
type Client struct {
	es    *elasticsearch.Client
	index string
}

// New 初始化 Elasticsearch 客户端并 Ping 验证连通性。
func New(cfg config.Es) (*Client, error) {
	addr := fmt.Sprintf("http://%s:%d", cfg.Host, cfg.Port)
	es, err := elasticsearch.NewClient(elasticsearch.Config{
		Addresses: []string{addr},
		Username:  cfg.User,
		Password:  cfg.Password,
	})
	if err != nil {
		return nil, fmt.Errorf("new elasticsearch client: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res, err := es.Ping(es.Ping.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("ping elasticsearch: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return nil, fmt.Errorf("ping elasticsearch: status=%d body=%s", res.StatusCode, string(body))
	}

	index := cfg.Index
	if index == "" {
		index = defaultIndex
	}
	return &Client{es: es, index: index}, nil
}

// Index 返回当前使用的索引名。
func (c *Client) Index() string {
	return c.index
}
