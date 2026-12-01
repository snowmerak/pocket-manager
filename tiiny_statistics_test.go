package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestUsageStatisticsReadsWeekAndKeepsPartialData(t *testing.T) {
	const start = "2026-12-28"
	for _, test := range []struct {
		name        string
		agentsReply string
		agentStatus int
	}{
		{"both reports", `{"Default":{"total_tokens":23.5,"models":{"example/model":"23.5"}},"Chat":{"total_tokens":95,"models":{"example/model":95}}}`, 200},
		{"agent report unavailable", "", 404},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.Host != tiinyStatisticsHost || r.URL.Query().Get("start_date") != start ||
					r.Header.Get("X-Device-Id") != "fixture-device" || r.Header.Get("Authorization") != "Bearer fixture-key" {
					t.Error("unexpected statistics request")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				switch r.URL.Path {
				case tiinyStatisticsPath + "week_usage":
					fmt.Fprint(w, `{"2026-12-28":{"example/model":{"total_tokens":93.5}},"2027-01-01":{"example/model":{"total_tokens":25}}}`)
				case tiinyStatisticsPath + "app_week_usage":
					w.WriteHeader(test.agentStatus)
					fmt.Fprint(w, test.agentsReply)
				default:
					t.Errorf("unexpected statistics path %q", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			base, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			service := &TiinyService{session: &tiinySession{
				ctx: ctx, close: cancel, deviceID: "fixture-device",
				client: tiinyClient{base: *base, http: server.Client(), key: "fixture-key"},
			}}

			if _, err := service.UsageStatistics(ctx, "2026-12-29"); err == nil {
				t.Error("accepted a reporting week starting on Tuesday")
			}
			result, err := service.UsageStatistics(ctx, start)
			if err != nil || result.WeeklyError != "" || len(result.Days) != 7 {
				t.Fatalf("expected a full calendar week, got %+v, %v", result, err)
			}
			if result.Days[0].Models["example/model"] != 93.5 || len(result.Days[1].Models) != 0 ||
				result.Days[4].Date != "2027-01-01" || result.Days[4].Models["example/model"] != 25 || result.Days[6].Date != "2027-01-03" {
				t.Errorf("unexpected daily totals: %+v", result.Days)
			}
			if test.agentStatus == http.StatusNotFound {
				if len(result.Agents) != 0 || result.AgentsError == "" {
					t.Errorf("expected agent report failure alongside weekly data, got %+v", result)
				}
			} else if result.AgentsError != "" || len(result.Agents) != 2 || result.Agents[0].Name != "Chat" ||
				result.Agents[1].Models["example/model"] != 23.5 {
				t.Errorf("unexpected agent report: %+v, %q", result.Agents, result.AgentsError)
			}
		})
	}
}
