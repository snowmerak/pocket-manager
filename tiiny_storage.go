package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type TiinyStorageCategory struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

type TiinyStorage struct {
	TotalBytes     int64                  `json:"totalBytes"`
	UsedBytes      int64                  `json:"usedBytes"`
	AvailableBytes *int64                 `json:"availableBytes"`
	Categories     []TiinyStorageCategory `json:"categories"`
}

func (c tiinyClient) storage(ctx context.Context) (TiinyStorage, error) {
	raw, err := c.json(ctx, http.MethodGet, "/api/v1/sys/storage", "", nil)
	if err != nil {
		return TiinyStorage{}, err
	}
	return decodeStorage(raw)
}

func decodeStorage(raw json.RawMessage) (TiinyStorage, error) {
	data := payloadObject(raw)
	total := storageBytes(data["total_bytes"])
	used := storageBytes(data["used_bytes"])
	available := storageBytes(data["remaining_bytes"])
	if total == nil || *total == 0 {
		return TiinyStorage{}, errors.New("장치의 전체 스토리지 용량을 읽을 수 없습니다.")
	}
	if used == nil && available != nil && *available <= *total {
		computed := *total - *available
		used = &computed
	}
	if used == nil || *used > *total {
		return TiinyStorage{}, errors.New("장치의 스토리지 사용량을 읽을 수 없습니다.")
	}
	if available != nil && *available > *total {
		available = nil
	}
	storage := TiinyStorage{
		TotalBytes: *total, UsedBytes: *used, AvailableBytes: available, Categories: []TiinyStorageCategory{},
	}
	var rows []tiinyObject
	if json.Unmarshal(data["details"], &rows) == nil {
		for _, row := range rows {
			name := firstText(row, "name")
			size := storageBytes(row["size_bytes"])
			if name != "" && size != nil {
				storage.Categories = append(storage.Categories, TiinyStorageCategory{Name: name, Bytes: *size})
			}
		}
	}
	return storage, nil
}

type TiinyModelStorage struct {
	ModelID     string `json:"modelId"`
	Bytes       int64  `json:"bytes"`
	UniqueBytes *int64 `json:"uniqueBytes"`
}

func (s *TiinyService) ModelStorage(ctx context.Context) ([]TiinyModelStorage, error) {
	client, ctx, done, err := s.operation(ctx, 12*time.Second)
	if err != nil {
		return nil, err
	}
	defer done()
	raw, err := client.json(ctx, http.MethodGet, modelsPath+"storage", tiinyModelsHost, nil)
	if err != nil {
		return nil, err
	}
	rows, err := objectList(raw, "models")
	if err != nil {
		return nil, err
	}
	models := make([]TiinyModelStorage, 0, len(rows))
	for _, row := range rows {
		id := firstText(row, "model_id", "id")
		if size := storageBytes(row["size_bytes"]); id != "" && size != nil {
			models = append(models, TiinyModelStorage{ModelID: id, Bytes: *size, UniqueBytes: storageBytes(row["unique_size"])})
		}
	}
	return models, nil
}

func storageBytes(raw json.RawMessage) *int64 {
	value := strings.TrimSpace(string(raw))
	if text := asText(raw); text != "" {
		value = text
	}
	bytes, err := strconv.ParseInt(value, 10, 64)
	if err != nil || bytes < 0 {
		return nil
	}
	return &bytes
}
