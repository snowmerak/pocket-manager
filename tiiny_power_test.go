package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
)

func TestDevicePower(t *testing.T) {
	for _, test := range []struct {
		name       string
		action     string
		allowed    string
		legacy     bool
		path       string
		postStatus int
		wantError  bool
	}{
		{"restart", "restart", `["reboot","shutdown"]`, false, "/upgrade/api/v2/device/reboot", 202, false},
		{"shutdown", "shutdown", `["shutdown"]`, false, "/upgrade/api/v2/device/shutdown", 202, false},
		{"legacy restart", "restart", "", true, "/api/v1/sys/reboot/", 200, false},
		{"legacy shutdown", "shutdown", "", true, "/api/v1/sys/shutdown/", 200, false},
		{"blocked by device", "restart", `["shutdown"]`, false, "", 0, true},
		{"unavailable while busy", "shutdown", `["shutdown"]`, false, "/upgrade/api/v2/device/shutdown", 503, true},
		{"no legacy retry after action fails", "restart", `["reboot"]`, false, "/upgrade/api/v2/device/reboot", 404, true},
		{"invalid action", "sleep", "", false, "", 0, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer local-test" {
					t.Error("power request is missing authentication")
				}
				if r.Method == http.MethodGet && r.URL.Path == tiinyDeviceUpgradePath {
					if test.legacy {
						http.NotFound(w, r)
						return
					}
					fmt.Fprintf(w, `{"data":{"allowed_actions":%s}}`, test.allowed)
					return
				}
				if r.Method != http.MethodPost || r.URL.Path != test.path {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
					return
				}
				requests.Add(1)
				if r.ContentLength != 0 || test.legacy && r.Host != tiinyModelsHost {
					t.Errorf("unexpected power request body or host: %d %s", r.ContentLength, r.Host)
				}
				w.WriteHeader(test.postStatus)
			}))
			defer server.Close()
			base, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			service := &TiinyService{session: &tiinySession{
				client: tiinyClient{base: *base, http: server.Client(), key: "local-test"},
				ctx:    ctx,
				close:  cancel,
			}}
			if err := service.ChangePower(context.Background(), test.action); (err != nil) != test.wantError {
				t.Fatalf("power error = %v, want error = %t", err, test.wantError)
			}
			if disconnected := service.session == nil && ctx.Err() != nil; disconnected == test.wantError {
				t.Errorf("disconnected = %t, want error = %t", disconnected, test.wantError)
			}
			if !test.wantError && service.ChangePower(context.Background(), test.action) == nil {
				t.Error("an accepted power action should close the session before another request")
			}
			var expected int32
			if test.path != "" {
				expected = 1
			}
			if count := requests.Load(); count != expected {
				t.Errorf("power POSTs = %d, want %d", count, expected)
			}
		})
	}
}
