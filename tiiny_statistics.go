package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"time"
)

const tiinyStatisticsHost = "api.tiiny"
const tiinyStatisticsPath = "/api/v1/statistics/"

var errUsageFormat = errors.New("Tiiny 사용량 응답의 형식을 확인할 수 없습니다.")

type TiinyUsageDay struct {
	Date   string             `json:"date"`
	Models map[string]float64 `json:"models"`
}

type TiinyAgentUsage struct {
	Name        string             `json:"name"`
	TotalTokens float64            `json:"totalTokens"`
	Models      map[string]float64 `json:"models"`
}

type TiinyUsageStatistics struct {
	Days        []TiinyUsageDay   `json:"days"`
	Agents      []TiinyAgentUsage `json:"agents"`
	WeeklyError string            `json:"weeklyError"`
	AgentsError string            `json:"agentsError"`
}

func (s *TiinyService) UsageStatistics(ctx context.Context, startDate string) (TiinyUsageStatistics, error) {
	start, err := time.Parse(time.DateOnly, startDate)
	if err != nil || start.Year() < 1 || start.Weekday() != time.Monday {
		return TiinyUsageStatistics{}, errors.New("통계 시작일은 월요일이어야 합니다.")
	}
	session, ctx, done, err := s.sessionOperation(ctx, 10*time.Second)
	if err != nil {
		return TiinyUsageStatistics{}, err
	}
	defer done()

	query := "?" + url.Values{"start_date": {startDate}}.Encode()
	headers := http.Header{"Accept": {"application/json"}, "X-Device-Id": {session.deviceID}}
	var usage TiinyUsageStatistics
	var requests sync.WaitGroup
	requests.Go(func() {
		raw, err := session.client.jsonWithHeaders(ctx, http.MethodGet, tiinyStatisticsPath+"week_usage"+query, tiinyStatisticsHost, nil, headers)
		if err == nil {
			usage.Days, err = decodeWeeklyUsage(raw, start)
		}
		usage.WeeklyError = statisticsError(err)
	})
	requests.Go(func() {
		raw, err := session.client.jsonWithHeaders(ctx, http.MethodGet, tiinyStatisticsPath+"app_week_usage"+query, tiinyStatisticsHost, nil, headers)
		if err == nil {
			usage.Agents, err = decodeAgentUsage(raw)
		}
		usage.AgentsError = statisticsError(err)
	})
	requests.Wait()
	return usage, nil
}

func statisticsError(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, errTiinyNotFound):
		return "이 Tiiny 장치에서 이 사용량 통계를 제공하지 않습니다."
	case errors.Is(err, context.DeadlineExceeded):
		return "Tiiny 사용량 조회 시간이 초과됐습니다."
	default:
		return err.Error()
	}
}

func decodeWeeklyUsage(raw json.RawMessage, start time.Time) ([]TiinyUsageDay, error) {
	var weekly map[string]map[string]struct {
		TotalTokens json.Number `json:"total_tokens"`
	}
	if json.Unmarshal(raw, &weekly) != nil || weekly == nil {
		return nil, errUsageFormat
	}
	days := make([]TiinyUsageDay, 0, 7)
	for offset := range 7 {
		date := start.AddDate(0, 0, offset).Format(time.DateOnly)
		models := make(map[string]float64, len(weekly[date]))
		for name, model := range weekly[date] {
			tokens, err := usageTokens(model.TotalTokens)
			if err != nil {
				return nil, err
			}
			models[name] = tokens
		}
		days = append(days, TiinyUsageDay{Date: date, Models: models})
		delete(weekly, date)
	}
	if len(weekly) != 0 {
		return nil, errUsageFormat
	}
	return days, nil
}

func decodeAgentUsage(raw json.RawMessage) ([]TiinyAgentUsage, error) {
	var response map[string]struct {
		TotalTokens json.Number            `json:"total_tokens"`
		Models      map[string]json.Number `json:"models"`
	}
	if json.Unmarshal(raw, &response) != nil || response == nil {
		return nil, errUsageFormat
	}
	agents := make([]TiinyAgentUsage, 0, len(response))
	for name, row := range response {
		total, err := usageTokens(row.TotalTokens)
		if err != nil || row.Models == nil {
			return nil, errUsageFormat
		}
		models := make(map[string]float64, len(row.Models))
		for model, value := range row.Models {
			tokens, err := usageTokens(value)
			if err != nil {
				return nil, err
			}
			models[model] = tokens
		}
		agents = append(agents, TiinyAgentUsage{Name: name, TotalTokens: total, Models: models})
	}
	sort.Slice(agents, func(i, j int) bool {
		if agents[i].TotalTokens == agents[j].TotalTokens {
			return agents[i].Name < agents[j].Name
		}
		return agents[i].TotalTokens > agents[j].TotalTokens
	})
	return agents, nil
}

func usageTokens(raw json.Number) (float64, error) {
	value, err := raw.Float64()
	if err != nil || !(0 <= value && value <= 1<<53-1) {
		return 0, errUsageFormat
	}
	return value, nil
}
