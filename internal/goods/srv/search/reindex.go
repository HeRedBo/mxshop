package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/HeRedBo/mxshop/internal/goods/srv/model"
)

type bulkItem struct {
	Index struct {
		ID     string `json:"_id"`
		Status int    `json:"status"`
		Error  *struct {
			Type   string `json:"type"`
			Reason string `json:"reason"`
		} `json:"error"`
	} `json:"index"`
}

// ReindexAll 将 MySQL 中未软删的商品全量批量导入 ES，返回成功与失败条数。
func (c *Client) ReindexAll(ctx context.Context, db *gorm.DB) (indexed, failed int, err error) {
	var batch []model.Goods
	if err := db.Model(&model.Goods{}).FindInBatches(&batch, 500, func(tx *gorm.DB, batchNum int) error {
		var buf bytes.Buffer
		for _, g := range batch {
			meta, mErr := json.Marshal(map[string]any{
				"index": map[string]any{
					"_index": c.index,
					"_id":    strconv.Itoa(int(g.ID)),
				},
			})
			if mErr != nil {
				return fmt.Errorf("marshal bulk meta for goods %d: %w", g.ID, mErr)
			}
			doc, mErr := json.Marshal(DocFromModel(g))
			if mErr != nil {
				return fmt.Errorf("marshal bulk doc for goods %d: %w", g.ID, mErr)
			}
			buf.Write(meta)
			buf.WriteByte('\n')
			buf.Write(doc)
			buf.WriteByte('\n')
		}

		res, bErr := c.es.Bulk(bytes.NewReader(buf.Bytes()),
			c.es.Bulk.WithContext(ctx),
			c.es.Bulk.WithRefresh("true"),
		)
		if bErr != nil {
			return fmt.Errorf("bulk index batch %d: %w", batchNum, bErr)
		}
		defer res.Body.Close()
		if res.IsError() || res.StatusCode < 200 || res.StatusCode >= 300 {
			respBody, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
			return fmt.Errorf("bulk index batch %d: status=%d body=%s", batchNum, res.StatusCode, string(respBody))
		}

		var bulkResp struct {
			Errors bool       `json:"errors"`
			Items  []bulkItem `json:"items"`
		}
		if dErr := json.NewDecoder(res.Body).Decode(&bulkResp); dErr != nil {
			return fmt.Errorf("decode bulk response batch %d: %w", batchNum, dErr)
		}
		_ = bulkResp.Errors

		for _, item := range bulkResp.Items {
			result := item.Index
			if result.Status >= 200 && result.Status < 300 {
				indexed++
				continue
			}
			failed++
			if result.Error != nil {
				zap.L().Warn("ES 批量导入商品失败",
					zap.String("id", result.ID),
					zap.Int("status", result.Status),
					zap.String("type", result.Error.Type),
					zap.String("reason", result.Error.Reason),
				)
			} else {
				zap.L().Warn("ES 批量导入商品失败",
					zap.String("id", result.ID),
					zap.Int("status", result.Status),
				)
			}
		}
		return nil
	}).Error; err != nil {
		return indexed, failed, err
	}
	return indexed, failed, nil
}
