package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"github.com/HeRedBo/mxshop/internal/goods/srv/model"
)

// Doc 商品在 Elasticsearch 中的文档结构（价格为分，保持 int64 原值）。
type Doc struct {
	ID          int32  `json:"id"`
	CategoryID  int32  `json:"category_id"`
	BrandsID    int32  `json:"brands_id"`
	OnSale      bool   `json:"on_sale"`
	ShipFree    bool   `json:"ship_free"`
	IsNew       bool   `json:"is_new"`
	IsHot       bool   `json:"is_hot"`
	Name        string `json:"name"`
	ClickNum    int32  `json:"click_num"`
	SoldNum     int32  `json:"sold_num"`
	FavNum      int32  `json:"fav_num"`
	MarketPrice int64  `json:"market_price"`
	GoodsBrief  string `json:"goods_brief"`
	ShopPrice   int64  `json:"shop_price"`
}

// DocFromModel 将数据库商品模型转换为 ES 文档。
func DocFromModel(g model.Goods) Doc {
	return Doc{
		ID:          g.ID,
		CategoryID:  g.CategoryID,
		BrandsID:    g.BrandsID,
		OnSale:      g.OnSale,
		ShipFree:    g.ShipFree,
		IsNew:       g.IsNew,
		IsHot:       g.IsHot,
		Name:        g.Name,
		ClickNum:    g.ClickNum,
		SoldNum:     g.SoldNum,
		FavNum:      g.FavNum,
		MarketPrice: g.MarketPrice,
		GoodsBrief:  g.GoodsBrief,
		ShopPrice:   g.ShopPrice,
	}
}

func indexMapping(analyzer, searchAnalyzer string) string {
	return fmt.Sprintf(`{
  "settings": {
    "number_of_shards": 1,
    "number_of_replicas": 0
  },
  "mappings": {
    "properties": {
      "id": {"type": "integer"},
      "category_id": {"type": "integer"},
      "brands_id": {"type": "integer"},
      "on_sale": {"type": "boolean"},
      "ship_free": {"type": "boolean"},
      "is_new": {"type": "boolean"},
      "is_hot": {"type": "boolean"},
      "name": {"type": "text", "analyzer": %q, "search_analyzer": %q},
      "click_num": {"type": "integer"},
      "sold_num": {"type": "integer"},
      "fav_num": {"type": "integer"},
      "market_price": {"type": "long"},
      "goods_brief": {"type": "text", "analyzer": %q, "search_analyzer": %q},
      "shop_price": {"type": "long"}
    }
  }
}`, analyzer, searchAnalyzer, analyzer, searchAnalyzer)
}

// detectAnalyzer 通过 _cat/plugins 探测是否安装 IK 分词器，返回选用的 analyzer/search_analyzer。
func (c *Client) detectAnalyzer(ctx context.Context) (analyzer, searchAnalyzer string) {
	analyzer, searchAnalyzer = "standard", "standard"
	res, err := c.es.Cat.Plugins(c.es.Cat.Plugins.WithFormat("json"), c.es.Cat.Plugins.WithContext(ctx))
	if err != nil {
		zap.L().Warn("查询 Elasticsearch 插件失败，使用默认分词器", zap.Error(err))
		return analyzer, searchAnalyzer
	}
	defer res.Body.Close()
	if res.IsError() {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		zap.L().Warn("查询 Elasticsearch 插件失败，使用默认分词器",
			zap.Int("status", res.StatusCode),
			zap.String("body", string(body)),
		)
		return analyzer, searchAnalyzer
	}

	var plugins []struct {
		Component string `json:"component"`
	}
	if err := json.NewDecoder(res.Body).Decode(&plugins); err != nil {
		zap.L().Warn("解析 Elasticsearch 插件列表失败，使用默认分词器", zap.Error(err))
		return analyzer, searchAnalyzer
	}
	for _, p := range plugins {
		if strings.HasPrefix(p.Component, "analysis-ik") {
			return "ik_max_word", "ik_smart"
		}
	}
	return analyzer, searchAnalyzer
}

// EnsureIndex 确保商品索引存在，不存在时按 mapping 创建。
func (c *Client) EnsureIndex(ctx context.Context) error {
	res, err := c.es.Indices.Exists([]string{c.index}, c.es.Indices.Exists.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("check index %s exists: %w", c.index, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		zap.L().Info("索引已存在", zap.String("index", c.index))
		return nil
	case http.StatusNotFound:
		analyzer, searchAnalyzer := c.detectAnalyzer(ctx)
		body := indexMapping(analyzer, searchAnalyzer)
		createRes, err := c.es.Indices.Create(c.index,
			c.es.Indices.Create.WithContext(ctx),
			c.es.Indices.Create.WithBody(strings.NewReader(body)),
		)
		if err != nil {
			return fmt.Errorf("create index %s: %w", c.index, err)
		}
		defer createRes.Body.Close()
		if createRes.IsError() || createRes.StatusCode < 200 || createRes.StatusCode >= 300 {
			respBody, _ := io.ReadAll(io.LimitReader(createRes.Body, 4096))
			return fmt.Errorf("create index %s: status=%d body=%s", c.index, createRes.StatusCode, string(respBody))
		}
		zap.L().Info("索引创建成功",
			zap.String("index", c.index),
			zap.String("analyzer", analyzer),
			zap.String("search_analyzer", searchAnalyzer),
		)
		return nil
	default:
		body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return fmt.Errorf("check index %s exists: status=%d body=%s", c.index, res.StatusCode, string(body))
	}
}

// IndexDoc 写入或全量覆盖单个商品文档。
func (c *Client) IndexDoc(ctx context.Context, doc Doc) error {
	b, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("marshal goods doc %d: %w", doc.ID, err)
	}
	res, err := c.es.Index(c.index, bytes.NewReader(b),
		c.es.Index.WithDocumentID(strconv.Itoa(int(doc.ID))),
		c.es.Index.WithContext(ctx),
	)
	if err != nil {
		return fmt.Errorf("index doc %d: %w", doc.ID, err)
	}
	defer res.Body.Close()
	if res.IsError() || res.StatusCode < 200 || res.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return fmt.Errorf("index doc %d: status=%d body=%s", doc.ID, res.StatusCode, string(respBody))
	}
	return nil
}

// DeleteDoc 删除单个商品文档，文档不存在（404）视为成功。
func (c *Client) DeleteDoc(ctx context.Context, id int32) error {
	res, err := c.es.Delete(c.index, strconv.Itoa(int(id)), c.es.Delete.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("delete doc %d: %w", id, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil
	}
	if res.IsError() || res.StatusCode < 200 || res.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return fmt.Errorf("delete doc %d: status=%d body=%s", id, res.StatusCode, string(respBody))
	}
	return nil
}
