package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
)

// SearchParams 商品搜索条件。
type SearchParams struct {
	Keywords       string
	IsHot          bool
	IsNew          bool
	PriceMin       int64
	PriceMax       int64
	Brand          int32
	CategoryIDs    []int32
	TabCategoryIDs []int32
	Pages          int32
	PagePerNums    int32
}

// Search 按条件检索商品，返回当前页商品 ID（保持 ES 顺序）与命中总数。
func (c *Client) Search(ctx context.Context, p SearchParams) (ids []int32, total int64, err error) {
	pages := p.Pages
	if pages <= 0 {
		pages = 1
	}
	pagePerNums := p.PagePerNums
	if pagePerNums <= 0 {
		pagePerNums = 10
	}
	if pagePerNums > 100 {
		pagePerNums = 100
	}
	from := int((pages - 1) * pagePerNums)
	size := int(pagePerNums)

	must := make([]any, 0, 1)
	if p.Keywords != "" {
		must = append(must, map[string]any{
			"multi_match": map[string]any{
				"query":  p.Keywords,
				"fields": []string{"name", "goods_brief"},
			},
		})
	}

	filter := make([]any, 0, 7)
	if p.IsHot {
		filter = append(filter, map[string]any{
			"term": map[string]any{"is_hot": true},
		})
	}
	if p.IsNew {
		filter = append(filter, map[string]any{
			"term": map[string]any{"is_new": true},
		})
	}
	if p.Brand > 0 {
		filter = append(filter, map[string]any{
			"term": map[string]any{"brands_id": p.Brand},
		})
	}
	if p.PriceMin > 0 {
		filter = append(filter, map[string]any{
			"range": map[string]any{"shop_price": map[string]any{"gte": p.PriceMin}},
		})
	}
	if p.PriceMax > 0 {
		filter = append(filter, map[string]any{
			"range": map[string]any{"shop_price": map[string]any{"lte": p.PriceMax}},
		})
	}
	if len(p.CategoryIDs) > 0 {
		filter = append(filter, map[string]any{
			"terms": map[string]any{"category_id": p.CategoryIDs},
		})
	}
	if len(p.TabCategoryIDs) > 0 {
		filter = append(filter, map[string]any{
			"terms": map[string]any{"category_id": p.TabCategoryIDs},
		})
	}

	var query map[string]any
	if len(must) == 0 && len(filter) == 0 {
		query = map[string]any{"match_all": map[string]any{}}
	} else {
		boolQuery := map[string]any{}
		if len(must) > 0 {
			boolQuery["must"] = must
		}
		if len(filter) > 0 {
			boolQuery["filter"] = filter
		}
		query = map[string]any{"bool": boolQuery}
	}

	reqBody := map[string]any{
		"from":             from,
		"size":             size,
		"track_total_hits": true,
		"query":            query,
		"sort": []any{
			map[string]any{"_score": map[string]any{"order": "desc"}},
			map[string]any{"id": map[string]any{"order": "asc"}},
		},
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, 0, fmt.Errorf("marshal search request: %w", err)
	}

	res, err := c.es.Search(
		c.es.Search.WithIndex(c.index),
		c.es.Search.WithBody(bytes.NewReader(body)),
		c.es.Search.WithContext(ctx),
	)
	if err != nil {
		return nil, 0, fmt.Errorf("search goods: %w", err)
	}
	defer res.Body.Close()
	if res.IsError() || res.StatusCode < 200 || res.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return nil, 0, fmt.Errorf("search goods: status=%d body=%s", res.StatusCode, string(respBody))
	}

	var parsed struct {
		Hits struct {
			Total struct {
				Value int64 `json:"value"`
			} `json:"total"`
			Hits []struct {
				Source struct {
					ID int32 `json:"id"`
				} `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if err := json.NewDecoder(res.Body).Decode(&parsed); err != nil {
		return nil, 0, fmt.Errorf("decode search response: %w", err)
	}

	ids = make([]int32, 0, len(parsed.Hits.Hits))
	for _, h := range parsed.Hits.Hits {
		ids = append(ids, h.Source.ID)
	}
	return ids, parsed.Hits.Total.Value, nil
}
