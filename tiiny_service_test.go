package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestRevealAPIKeyRequiresPasswordLoginWithAPIKey(t *testing.T) {
	const password = "fixture-password"
	const credential = "fixture-credential"
	for _, test := range []struct {
		name, loginField string
		wantKey          bool
	}{
		{name: "password login", loginField: "auth_key", wantKey: true},
		{name: "API key alias", loginField: "api_key", wantKey: true},
		{name: "session token", loginField: "auth_token"},
		{name: "API key login"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/device.json":
					fmt.Fprint(w, `{"device_id":"fixture","device_name":"Test Tiiny","service":{"version":"0.1.60"}}`)
				case r.Method == http.MethodPost && r.URL.Path == "/api/v1/account/auth":
					var login map[string]string
					if r.Host != tiinyAuthHost || r.Header.Get("Authorization") != "" || test.loginField == "" ||
						json.NewDecoder(r.Body).Decode(&login) != nil || login["password"] != password {
						t.Error("unexpected password login request")
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					fmt.Fprintf(w, `{"code":0,"data":{%q:%q}}`, test.loginField, credential)
				case r.Method == http.MethodGet && r.URL.Path == modelsPath:
					if r.Header.Get("Authorization") != "Bearer "+credential {
						t.Error("model validation did not use the current credential")
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					fmt.Fprint(w, `[]`)
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			client := newTiinyHTTPClient()
			transport := client.Transport.(*http.Transport)
			transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
			}
			defer transport.CloseIdleConnections()
			service := &TiinyService{http: client}
			defer service.Disconnect()
			input := TiinyConnection{Address: "127.0.0.1"}
			if test.loginField != "" {
				input.Password = password
			} else {
				input.APIKey = credential
			}
			device, err := service.Connect(t.Context(), input)
			if err != nil {
				t.Fatal(err)
			}
			if device.APIKeyAvailable != test.wantKey {
				t.Errorf("API key availability = %v, want %v", device.APIKeyAvailable, test.wantKey)
			}
			before := calls.Load()
			key, err := service.RevealAPIKey()
			if test.wantKey && (err != nil || key != credential) {
				t.Error("expected the API key from the password login response")
			}
			if !test.wantKey && (err == nil || key != "") {
				t.Error("a session without a supported password login exposed a credential")
			}
			if calls.Load() != before {
				t.Error("viewing the API key made a request to the device")
			}
			service.Disconnect()
			if key, err := service.RevealAPIKey(); err == nil || key != "" {
				t.Error("a disconnected session exposed a credential")
			}
		})
	}
}
