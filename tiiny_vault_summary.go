package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const vaultSchedulePath = "/kb/memory/schedule"
const vaultModelPath = "/kb/memory/model"

type TiinyVaultSummary struct {
	Time    string `json:"time"`
	Model   string `json:"model"`
	Enabled bool   `json:"enabled"`
}

func (s *TiinyService) VaultSummary(ctx context.Context) (TiinyVaultSummary, error) {
	client, ctx, done, err := s.operation(ctx, 12*time.Second)
	if err != nil {
		return TiinyVaultSummary{}, err
	}
	defer done()
	raw, err := client.json(ctx, http.MethodGet, vaultSchedulePath, tiinyVaultHost, nil)
	if err != nil {
		return TiinyVaultSummary{}, err
	}
	var schedule struct {
		Hour   *int `json:"nightly_start_hour"`
		Minute int  `json:"nightly_start_minute"`
	}
	if json.Unmarshal(raw, &schedule) != nil || schedule.Hour == nil || *schedule.Hour < 0 || *schedule.Hour > 23 || schedule.Minute < 0 || schedule.Minute > 59 {
		return TiinyVaultSummary{}, errors.New("Vault의 자동 요약 시간을 읽을 수 없습니다.")
	}
	raw, err = client.json(ctx, http.MethodGet, vaultModelPath, tiinyVaultHost, nil)
	if err != nil {
		return TiinyVaultSummary{}, err
	}
	model := payloadObject(raw)
	if _, ok := model["model_id"]; !ok {
		return TiinyVaultSummary{}, errors.New("Vault의 자동 요약 모델을 읽을 수 없습니다.")
	}
	id := firstText(model, "model_id")
	enabled := id != ""
	if flag := model["automatic_summary_enabled"]; len(flag) > 0 && json.Unmarshal(flag, &enabled) != nil {
		return TiinyVaultSummary{}, errors.New("Vault의 자동 요약 상태를 읽을 수 없습니다.")
	}
	return TiinyVaultSummary{Time: fmt.Sprintf("%02d:%02d", *schedule.Hour, schedule.Minute), Model: id, Enabled: enabled}, nil
}

func (s *TiinyService) SetVaultSummaryTime(ctx context.Context, value string) error {
	clock, err := time.Parse("15:04", value)
	if err != nil || clock.Format("15:04") != value {
		return errors.New("올바른 자동 요약 시간을 선택하세요.")
	}
	return s.putVaultSummary(ctx, vaultSchedulePath, map[string]int{"nightly_start_hour": clock.Hour(), "nightly_start_minute": clock.Minute()})
}

func (s *TiinyService) SetVaultSummaryModel(ctx context.Context, id string) error {
	if id != "" {
		if _, err := modelPath(id); err != nil {
			return err
		}
	}
	return s.putVaultSummary(ctx, vaultModelPath, map[string]string{"model_id": id})
}

func (s *TiinyService) putVaultSummary(ctx context.Context, path string, body any) error {
	client, ctx, done, err := s.operation(ctx, 15*time.Second)
	if err != nil {
		return err
	}
	defer done()
	_, err = client.json(ctx, http.MethodPut, path, tiinyVaultHost, body)
	return err
}
