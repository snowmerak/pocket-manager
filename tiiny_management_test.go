package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync/atomic"
	"testing"
)

func managementFixture(t *testing.T, handler http.HandlerFunc) *TiinyService {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := newTiinyHTTPClient()
	transport := client.Transport.(*http.Transport)
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	t.Cleanup(transport.CloseIdleConnections)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return &TiinyService{http: client, session: &tiinySession{
		client: tiinyClient{base: url.URL{Scheme: "http", Host: "127.0.0.1:80"}, key: "fixture", http: client},
		ctx:    ctx, close: cancel,
	}}
}

func TestInterruptTasksSelectsOnlyExplicitScope(t *testing.T) {
	var requests atomic.Int32
	service := managementFixture(t, func(w http.ResponseWriter, r *http.Request) {
		want := modelsPath + "repo%2Fmodel/interrupt"
		if requests.Add(1) == 2 {
			want = modelsPath + "interrupt_all"
		}
		if r.Method != http.MethodPost || r.URL.EscapedPath() != want || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Errorf("unexpected interrupt request: %s %s", r.Method, r.URL.EscapedPath())
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := service.InterruptTasks(t.Context(), "", false); err == nil {
		t.Fatal("an empty model unexpectedly selected the entire device")
	}
	if err := service.InterruptTasks(t.Context(), "repo/model", true); err == nil {
		t.Fatal("conflicting scopes were accepted")
	}
	if err := service.InterruptTasks(t.Context(), "repo/model", false); err != nil {
		t.Fatal(err)
	}
	if err := service.InterruptTasks(t.Context(), "", true); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 2 {
		t.Fatalf("got %d requests, want 2", requests.Load())
	}
}

func TestWifiDisconnectUsesLiveNetworkName(t *testing.T) {
	const network = " My Tiiny Wi-Fi "
	var disconnected atomic.Bool
	service := managementFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Host != tiinyWifiHost || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("Wi-Fi request did not use the session and Wi-Fi host")
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == tiinyWifiPath+"connection_status":
			fmt.Fprintf(w, `{"enabled":true,"is_connected":true,"connected_wifi_name":%q}`, network)
		case r.Method == http.MethodPost && r.URL.Path == tiinyWifiPath+"wifi_disconnect":
			var body map[string]string
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["wifi_name"] != network {
				t.Error("SSID did not match the exact value reported by the device")
			}
			disconnected.Store(true)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
	if err := service.DisconnectWifi(t.Context()); err != nil || !disconnected.Load() {
		t.Fatalf("disconnect did not reach the device: %v", err)
	}
}

func TestWifiNetworksReadsDeviceList(t *testing.T) {
	tests := []struct {
		name  string
		reply string
		want  []TiinyWifiNetwork
	}{
		{
			name:  "matches device response and preserves exact names",
			reply: `{"wifis":[{"wifi_name":"Lab","signal_strength":-42,"need_password":true},{"wifi_name":"Lab"},{"wifi_name":""},{"wifi_name":" Guest "}]}`,
			want:  []TiinyWifiNetwork{{Name: "Lab"}, {Name: " Guest "}},
		},
		{name: "empty scan", reply: `{"wifis":[]}`, want: []TiinyWifiNetwork{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			service := managementFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != tiinyWifiPath+"wifi_list" || r.Host != tiinyWifiHost {
					t.Errorf("unexpected Wi-Fi scan request: %s %s %s", r.Method, r.Host, r.URL.Path)
					http.NotFound(w, r)
					return
				}
				fmt.Fprint(w, tc.reply)
			})
			got, err := service.WifiNetworks(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || !slices.Equal(got, tc.want) {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestFirmwareInstallChecksPreparedVersion(t *testing.T) {
	var prepared atomic.Bool
	var installed atomic.Bool
	service := managementFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == tiinyDeviceUpgradePath {
			http.NotFound(w, r)
			return
		}
		if r.Host != tiinyFirmwareHost {
			t.Errorf("wrong firmware host %q", r.Host)
			http.NotFound(w, r)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == tiinyFirmwarePath+"status/v2":
			if prepared.Load() {
				fmt.Fprint(w, `{"global_status":{"current_status":"PREPARED","current_version":"0.1.60","prepare_version":"0.1.61"}}`)
			} else {
				fmt.Fprint(w, `{"global_status":{"current_status":"IDLE","current_version":"0.1.60"}}`)
			}
		case r.Method == http.MethodPost && r.URL.Path == tiinyFirmwarePath+"check":
			fmt.Fprint(w, `{"data":{"need_update":true,"target_versions":[{"version":"0.1.61"}]}}`)
		case r.Method == http.MethodPost && r.URL.Path == tiinyFirmwarePath+"download_and_ota_prepare" && r.URL.Query().Get("target_version") == "0.1.61":
			prepared.Store(true)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == tiinyFirmwarePath+"upgrade_to" && r.URL.Query().Get("target_version") == "prepared":
			installed.Store(true)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
	if err := service.ApplyFirmware(t.Context(), "0.1.61"); err == nil || installed.Load() {
		t.Fatal("installation was allowed before preparation")
	}
	if err := service.PrepareFirmware(t.Context(), "0.1.59"); err == nil || prepared.Load() {
		t.Fatal("unavailable version was prepared")
	}
	if err := service.PrepareFirmware(t.Context(), "0.1.61"); err != nil || !prepared.Load() {
		t.Fatalf("preparation failed: %v", err)
	}
	if err := service.ApplyFirmware(t.Context(), "0.1.62"); err == nil || installed.Load() {
		t.Fatal("installation accepted a mismatched version")
	}
	if err := service.ApplyFirmware(t.Context(), "0.1.61"); err != nil || !installed.Load() {
		t.Fatalf("installation failed: %v", err)
	}
}

func TestFirmwareV2DownloadsInstallsAndWaitsForExplicitRestart(t *testing.T) {
	var stage atomic.Int32
	service := managementFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + tiinyDeviceUpgradePath:
			switch stage.Load() {
			case 2:
				fmt.Fprint(w, `{"data":{"server_instance":"instance","versions":{"current":"0.1.60"},"activity":{"status":"busy"},"allowed_actions":["reboot"],"reboot_pending":true,"pending_activation":{"job_id":"install","purpose":"upgrade","reboot_requests":0}}}`)
			case 3:
				fmt.Fprint(w, `{"data":{"server_instance":"instance","versions":{"current":"0.1.61"},"activity":{"status":"idle"},"allowed_actions":["download","install"]}}`)
			default:
				fmt.Fprint(w, `{"data":{"server_instance":"instance","versions":{"current":"0.1.60"},"activity":{"status":"idle"},"allowed_actions":["download","install"]}}`)
			}
		case "GET " + tiinyFirmwareV2Path + "versions":
			fmt.Fprint(w, `{"code":0,"data":{"current_version":"0.1.60","latest":"0.1.61","version_selection":{"target_versions":["0.1.61"]}}}`)
		case "GET " + tiinyFirmwareV2Path + "jobs/current":
			if stage.Load() == 2 {
				fmt.Fprint(w, `{"code":0,"data":{"id":"install","type":"install","state":"AWAITING_REBOOT","target_version":"0.1.61"}}`)
			} else {
				fmt.Fprint(w, `{"code":0,"data":null}`)
			}
		case "GET " + tiinyFirmwareV2Path + "jobs":
			switch stage.Load() {
			case 1:
				fmt.Fprint(w, `{"data":{"items":[{"id":"download","type":"download","state":"SUCCEEDED","from_version":"0.1.60","target_version":"0.1.61"}]}}`)
			case 3:
				fmt.Fprint(w, `{"data":{"items":[{"id":"install","type":"install","state":"SUCCEEDED","target_version":"0.1.61"}]}}`)
			default:
				fmt.Fprint(w, `{"data":{"items":[]}}`)
			}
		case "POST " + tiinyFirmwareV2Path + "jobs":
			var body map[string]string
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["target_version"] != "0.1.61" ||
				body["path"] != "direct" || body["os_package"] != "auto" {
				t.Error("invalid firmware job")
				http.NotFound(w, r)
				return
			}
			action := body["type"]
			if !(action == "download" && stage.CompareAndSwap(0, 1) || action == "install" && stage.CompareAndSwap(1, 2)) {
				t.Error("firmware job skipped a stage")
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprintf(w, `{"data":{"job_id":%q}}`, action)
		case "POST " + tiinyFirmwareV2Path + "device/reboot":
			if !stage.CompareAndSwap(2, 3) {
				t.Error("reboot was requested at the wrong stage")
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, `{"data":{"action":"reboot"}}`)
		default:
			t.Errorf("unexpected firmware request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	if err := service.PrepareFirmware(t.Context(), "0.1.61"); err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyFirmware(t.Context(), "0.1.61"); err != nil {
		t.Fatal(err)
	}
	stat, err := service.FirmwareStatus(t.Context())
	if err != nil || stat.State != "AWAITING_REBOOT" || !stat.RestartReady {
		t.Fatalf("wanted pending reboot, got %+v, error %v", stat, err)
	}
	if err := service.RestartFirmware(t.Context(), "0.1.62"); err == nil || stage.Load() != 2 {
		t.Fatal("reboot accepted for a different prepared version")
	}
	if err := service.RestartFirmware(t.Context(), "0.1.61"); err != nil {
		t.Fatal(err)
	}
	stat, err = service.FirmwareStatus(t.Context())
	if err != nil || stat.State != "SUCCESS" || stat.CurrentVersion != "0.1.61" || stat.RestartReady {
		t.Fatalf("wanted installed version, got %+v, error %v", stat, err)
	}
}

func TestPasswordChangeRequiresVerificationAndEndsSession(t *testing.T) {
	var changed atomic.Bool
	service := managementFixture(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if r.Method != http.MethodPost || r.Host != tiinyAuthHost ||
			r.Header.Get("Authorization") != "Bearer fixture" || json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("unexpected account request")
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case tiinyAccountPath + "check_main_password":
			if body["password"] == "fixture-current" {
				fmt.Fprint(w, `{"data":{"auth_token":"fixture-verification"}}`)
			} else {
				fmt.Fprint(w, `{"error_code":190002}`)
			}
		case tiinyAccountPath + "change_password":
			if body["auth_token"] != "fixture-verification" || body["password"] != "fixture-new" {
				t.Error("password change omitted verification")
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			changed.Store(true)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
	if err := service.ChangePassword(t.Context(), "wrong", "fixture-new"); err == nil || changed.Load() {
		t.Fatal("password changed without verification")
	}
	if err := service.ChangePassword(t.Context(), "fixture-current", "fixture-new"); err != nil || !changed.Load() {
		t.Fatalf("password change failed: %v", err)
	}
	if _, err := service.Account(t.Context()); err == nil {
		t.Fatal("the old session remained active after changing the password")
	}
}

func TestAccountCodeAcceptsUnregisteredEmailResponse(t *testing.T) {
	var sent atomic.Bool
	const email = "test@example.test"
	service := managementFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/connect":
			fmt.Fprint(w, `{"status":"not_auth","error_code":190002,"user_info":{"user_name":"fixture","email":""}}`)
		case tiinyAccountPath + "check_mail_sign_up_status":
			fmt.Fprint(w, `{"code":190016}`)
		case tiinyAccountPath + "send_mail_code":
			var body map[string]string
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["method"] != "bind_email" || body["mail"] != email {
				t.Error("incorrect email verification request")
			}
			sent.Store(true)
			fmt.Fprint(w, `{"status":"ok"}`)
		default:
			http.NotFound(w, r)
		}
	})
	if err := service.SendAccountCode(t.Context(), "", "bind", email, ""); err != nil || !sent.Load() {
		t.Fatalf("verification email was not requested: %v", err)
	}
}
