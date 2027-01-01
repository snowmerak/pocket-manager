package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDeviceAddress(t *testing.T) {
	for _, test := range []struct{ input, want string }{
		{" Tiiny-Example ", "tiiny-example"},
		{"Tiiny-Example.Tailnet.ts.net", "tiiny-example.tailnet.ts.net"},
		{"Tiiny-Example.Tailnet.ts.net.", "tiiny-example.tailnet.ts.net."},
		{"192.168.0.10", "192.168.0.10"},
		{"[fe80::1%4]", "fe80::1%4"},
		{"https://tiiny-example", ""},
		{"tiiny-example:80", ""},
		{"tiiny-example/", ""},
		{"-tiiny-example", ""},
		{"tiiny-example..ts.net", ""},
		{strings.Repeat("a", 64) + ".ts.net", ""},
		{"192.168.0.999", ""},
		{"0.0.0.0", ""},
	} {
		address, err := deviceAddress(test.input)
		if address != test.want || (err == nil) != (test.want != "") {
			t.Errorf("deviceAddress(%q) = %q, %v; want %q", test.input, address, err, test.want)
		}
	}
}

func TestParseScanTable(t *testing.T) {
	output := "Scanning for Tiiny devices over USB-C and local network...\r\n" +
		"|#|Name|Device ID|Connection|IP Address|Status|\r\n" +
		"|1|Local | Tiiny|demo-id|USB-C|192.168.4.2,192.168.4.2,fe80::1%4,not-an-ip|Available|"
	devices, err := parseScanTable(output)
	if err != nil || len(devices) != 1 {
		t.Fatalf("Scan returned %v, %v", devices, err)
	}
	device := devices[0]
	if device.Name != "Local | Tiiny" || device.ID != "demo-id" || len(device.Addresses) != 2 || device.Addresses[1] != "fe80::1%4" {
		t.Fatalf("Unexpected device: %+v", device)
	}
}

func TestCancelDownloadRechecksState(t *testing.T) {
	const downloading = `{"data":[{"model_id":"example/chat","status":"downloading","progress":5.1}]}`
	const paused = `{"data":[{"model_id":"example/chat","status":"download_stop","progress":5.1}]}`
	const installed = `[{"model_id":"local-chat","fullname":"example/chat","status":"downloaded"}]`
	for _, test := range []struct {
		name, installed, loaded, before, after string
		pauseStatus                            int
		wantPause, wantDelete                  bool
	}{
		{"active", "[]", "[]", downloading, paused, 200, true, true},
		{"already paused", "[]", "[]", paused, paused, 0, false, true},
		{"installed under alias", installed, "[]", downloading, "", 0, false, false},
		{"loaded", "[]", installed, downloading, "", 0, false, false},
		{"completed", "[]", "[]", `[{"model_id":"example/chat","status":"downloaded"}]`, "", 0, false, false},
		{"already finishing", "[]", "[]", `[{"model_id":"example/chat","status":"downloading","progress":100}]`, "", 0, false, false},
		{"failed", "[]", "[]", `[{"model_id":"example/chat","status":"error","progress":20}]`, "", 0, false, false},
		{"ambiguous progress", "[]", "[]", `[{"model_id":"example/chat","status":"in_progress","progress":65}]`, "", 0, false, false},
		{"completed during pause", "[]", "[]", downloading, installed, 200, true, false},
		{"still active after pause", "[]", "[]", downloading, downloading, 200, true, false},
		{"pause unavailable", "[]", "[]", downloading, paused, 404, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var pausedOnce, deleted atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				const path = modelsPath + "example%2Fchat"
				switch {
				case r.Method == http.MethodPost && r.URL.EscapedPath() == path+"/pause_download":
					if r.Host != tiinyModelsHost || pausedOnce.Swap(true) || deleted.Load() {
						t.Errorf("unexpected pause request: %s %s", r.Host, r.URL)
					}
					w.WriteHeader(test.pauseStatus)
				case r.Method == http.MethodDelete && r.URL.EscapedPath() == path:
					if r.Host != tiinyModelsHost || deleted.Swap(true) || (test.wantPause && !pausedOnce.Load()) {
						t.Errorf("unexpected delete request: %s %s", r.Host, r.URL)
					}
					w.WriteHeader(http.StatusNoContent)
				case r.Method == http.MethodGet && r.URL.Path == modelsPath+"running":
					fmt.Fprint(w, test.loaded)
				case r.Method == http.MethodGet && r.URL.Query().Get("including_downloading") == "false":
					fmt.Fprint(w, test.installed)
				case r.Method == http.MethodGet && r.URL.Query().Get("including_downloading") == "true":
					if pausedOnce.Load() {
						fmt.Fprint(w, test.after)
					} else {
						fmt.Fprint(w, test.before)
					}
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			base, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			client := tiinyClient{base: *base, http: server.Client()}
			err = client.cancelDownload(context.Background(), "example/chat")
			if (err == nil) != test.wantDelete || deleted.Load() != test.wantDelete || pausedOnce.Load() != test.wantPause {
				t.Fatalf("Cancel result %v, paused %t, deleted %t, expected pause %t and delete %t",
					err, pausedOnce.Load(), deleted.Load(), test.wantPause, test.wantDelete)
			}
		})
	}
}

func TestDownloadListingStates(t *testing.T) {
	raw := `{"data":[
		{"id":"installed","status":"downloaded","download_status":"downloading"},
		{"id":"active","status":"downloading","progress":5.1},
		{"id":"pending","status":"queued"},
		{"id":"paused","status":"download_stop","progress":2.25},
		{"id":"failed","status":"error","progress":0},
		{"id":"finished","status":"downloading","progress":100}
	]}`
	models, err := decodeModels([]byte(raw), "downloads")
	if err != nil || len(models) != 5 {
		t.Fatalf("download list: %+v, %v", models, err)
	}
	labels := []string{"downloading", "queued", "paused", "failed", "finalizing"}
	for i, label := range labels {
		if models[i].DownloadState != label {
			t.Errorf("%s download state: got %q, want %q", models[i].ID, models[i].DownloadState, label)
		}
	}
	if models[0].Progress == nil || *models[0].Progress != 5.1 || models[1].Progress != nil {
		t.Errorf("unexpected progress: active %+v, queued %+v", models[0], models[1])
	}
}

func TestContinueDownloadChecksState(t *testing.T) {
	for _, test := range []struct {
		name, reported, wanted string
		wantPost               bool
	}{
		{"resume paused", "download_stop", "paused", true},
		{"retry failure", "error", "failed", true},
		{"already resumed", "downloading", "paused", false},
		{"already downloaded", "downloaded", "paused", false},
		{"retry requires a failure", "download_stop", "failed", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var posted atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == modelsPath && r.URL.Query().Get("including_downloading") == "true":
					fmt.Fprintf(w, `{"data":[{"model_id":"example/actual","fullname":"example/alias","status":%q,"progress":23.5}]}`, test.reported)
				case r.Method == http.MethodPost && r.URL.EscapedPath() == modelsPath+"example%2Factual/download":
					if r.Host != tiinyModelsHost || r.ContentLength != 0 || posted.Swap(true) {
						t.Errorf("unexpected download request: %s %s", r.Host, r.URL)
					}
					w.WriteHeader(http.StatusNoContent)
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			base, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			client := tiinyClient{base: *base, http: server.Client()}
			err = client.continueDownload(context.Background(), "example/alias", test.wanted)
			if (err == nil) != test.wantPost || posted.Load() != test.wantPost {
				t.Fatalf("resume/retry error = %v, posted = %t, want POST = %t", err, posted.Load(), test.wantPost)
			}
		})
	}
}

func TestChatStreamsDeltasAndCompletion(t *testing.T) {
	stream := "data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\" from Tiiny\"},\"finish_reason\":\"stop\"}]}\n\n" +
		"data: [DONE]\n\n"
	var text strings.Builder
	err := consumeChat(strings.NewReader(stream), "text/event-stream; charset=utf-8", func(delta string) { text.WriteString(delta) })
	if err != nil || text.String() != "Hello from Tiiny" {
		t.Fatalf("Stream returned %q, %v", text.String(), err)
	}
	if err := consumeChat(strings.NewReader(strings.Split(stream, "\n\n")[0]), "text/event-stream", func(string) {}); err == nil {
		t.Fatal("Incomplete stream reported success")
	}
}

func TestRunningModelsUseInstanceReadiness(t *testing.T) {
	raw := `{
		"running":["demo/ready","demo/starting"],
		"pending":["demo/pending"],
		"instances":{
			"running":[
				{"model_id":"demo/ready","display_name":"Ready","type":"Text Generation","status":"running","progress":100.0},
				{"model_id":"demo/starting","status":"running","progress":45.0}
			],
			"pending":[{"model_id":"demo/pending","status":"loading","progress":12.0}]
		}
	}`
	models, err := decodeRunningModels([]byte(raw))
	if err != nil || len(models) != 3 {
		t.Fatalf("Running models returned %+v, %v", models, err)
	}
	if models[0].Loading || models[0].Type != "Text Generation" || models[0].Name != "Ready" {
		t.Fatalf("Ready instance was not decoded: %+v", models[0])
	}
	for _, model := range models[1:] {
		if !model.Loading {
			t.Errorf("%q became selectable before it was ready", model.ID)
		}
	}
}

func TestDeviceStatusUsesOccupantsAndStorage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/npu/status":
			fmt.Fprint(w, `{"devices":[{"util_percent":37.5,"mem_used_mb":18,"mem_total_mb":48}],
				"cpu":{"total_percent":18.5},"memory":{"usage_percent":11.5},
				"occupants":[{"app_id":"API","activate_model":[{"model_name":"demo/chat",
					"active_request_count":3,"active_tasks":[{"task_type":"API","app_id":"API",
						"modality":"chat","started_at":1796115586.5}]}]}]}`)
		case "/api/v1/sys/storage":
			fmt.Fprint(w, `{"data":{"total_bytes":1000,"used_bytes":470,"remaining_bytes":530}}`)
		default:
			t.Errorf("Unexpected request to %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := tiinyClient{base: *base, http: server.Client()}
	status, err := client.status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, metric := range []struct {
		name   string
		actual *float64
		want   float64
	}{
		{"NPU", status.Metrics.NPU, 37.5},
		{"NPU memory", status.Metrics.NPUMemory, 37.5},
		{"CPU", status.Metrics.CPU, 18.5},
		{"RAM", status.Metrics.RAM, 11.5},
		{"disk", status.Metrics.Disk, 47.0},
	} {
		if metric.actual == nil || *metric.actual != metric.want {
			t.Errorf("%s did not decode to %v", metric.name, metric.want)
		}
	}
	if !status.TasksAvailable || status.TasksError != "" || len(status.Tasks) != 2 ||
		status.Tasks[0] != (TiinyTask{Name: "API · chat", Model: "demo/chat", Count: 1, StartedAt: "2026-12-01T08:59:46.5Z"}) ||
		status.Tasks[1] != (TiinyTask{Name: "API", Model: "demo/chat", Count: 2}) {
		t.Errorf("Unexpected task list: %+v", status)
	}
	if status.Storage == nil || status.StorageError != "" || status.Storage.AvailableBytes == nil ||
		*status.Storage.AvailableBytes != 530 || status.Storage.UsedBytes != 470 {
		t.Errorf("Unexpected storage summary: %+v", status)
	}
}
