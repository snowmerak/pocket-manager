package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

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
	tests := []struct {
		name, downloaded, loaded, downloads string
		wantDelete                          bool
	}{
		{"active", "[]", "[]", `[{"model_id":"example/chat","download_status":"downloading"}]`, true},
		{"installed under alias", `[{"model_id":"local-chat","fullname":"example/chat"}]`, "[]", "[]", false},
		{"loaded", "[]", `[{"model_id":"example/chat"}]`, "[]", false},
		{"completed", "[]", "[]", `[{"model_id":"example/chat","download_status":"completed"}]`, false},
		{"finalizing", "[]", "[]", `[{"model_id":"example/chat","download_status":"downloading","progress_percent":100}]`, false},
		{"ambiguous progress", "[]", "[]", `[{"model_id":"example/chat","status":"in_progress","progress":65}]`, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			deleted := make(chan string, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodDelete {
					deleted <- r.Host + " " + r.URL.EscapedPath()
					w.WriteHeader(http.StatusNoContent)
					return
				}
				switch {
				case r.URL.Query().Get("including_downloading") == "true":
					fmt.Fprint(w, test.downloads)
				case r.URL.Path == modelsPath+"running":
					fmt.Fprint(w, test.loaded)
				default:
					fmt.Fprint(w, test.downloaded)
				}
			}))
			defer server.Close()
			base, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			client := tiinyClient{base: *base, http: server.Client()}
			err = client.cancelDownload(context.Background(), "example/chat")
			if (err == nil) != test.wantDelete {
				t.Fatalf("Cancel result %v, want success %t", err, test.wantDelete)
			}
			select {
			case endpoint := <-deleted:
				if !test.wantDelete || endpoint != tiinyModelsHost+" "+modelsPath+"example%2Fchat" {
					t.Fatalf("Unexpected DELETE: %s", endpoint)
				}
			default:
				if test.wantDelete {
					t.Fatal("Expected one DELETE")
				}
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
}
