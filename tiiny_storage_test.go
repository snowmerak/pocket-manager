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

func TestStoragePreservesReportedAvailableSpace(t *testing.T) {
	result, err := decodeStorage([]byte(`{"data":{
		"total_bytes":1000, "used_bytes":470, "remaining_bytes":430,
		"details":[{"name":"LLM","size_bytes":450},{"name":"System","size_bytes":20},{"name":"invalid","size_bytes":-1}]
	}}`))
	if err != nil || result.TotalBytes != 1000 || result.UsedBytes != 470 || result.AvailableBytes == nil || *result.AvailableBytes != 430 {
		t.Fatalf("unexpected storage summary: %+v, %v", result, err)
	}
	if len(result.Categories) != 2 || result.Categories[0] != (TiinyStorageCategory{Name: "LLM", Bytes: 450}) {
		t.Fatalf("unexpected storage categories: %+v", result.Categories)
	}
}

func TestModelStorageReportsInstalledAndUniqueBytes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != modelsPath+"storage" || r.Host != tiinyModelsHost {
			t.Errorf("unexpected storage request: %s %s %s", r.Method, r.Host, r.URL)
		}
		fmt.Fprint(w, `{"data":{"models":[
			{"model_id":"demo/a","size_bytes":900,"unique_size":700},
			{"model_id":"demo/b","size_bytes":120},
			{"model_id":"demo/invalid","size_bytes":-1}
		]}}`)
	}))
	defer server.Close()
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service := &TiinyService{session: &tiinySession{
		ctx: ctx, close: cancel, client: tiinyClient{base: *base, http: server.Client()},
	}}
	result, err := service.ModelStorage(ctx)
	if err != nil || len(result) != 2 {
		t.Fatalf("unexpected model storage list: %+v, %v", result, err)
	}
	if result[0].ModelID != "demo/a" || result[0].Bytes != 900 || result[0].UniqueBytes == nil ||
		*result[0].UniqueBytes != 700 || result[1].UniqueBytes != nil {
		t.Fatalf("unexpected model storage sizes: %+v", result)
	}
}

func TestDeleteDownloadedModelUsesInstalledIDAndChecksLoadedState(t *testing.T) {
	const installed = `{"data":[{"model_id":"demo/canonical","fullname":"demo/alias","status":"downloaded"}]}`
	for _, test := range []struct {
		name, downloaded, running string
		wantDelete                bool
	}{
		{"installed", installed, `{"running":[],"pending":[]}`, true},
		{"loaded as canonical", installed, `{"running":["demo/canonical"]}`, false},
		{"loading as alias", installed, `{"pending":["demo/alias"]}`, false},
		{"still downloading", `{"data":[{"model_id":"demo/alias","status":"downloading"}]}`, `[]`, false},
		{"missing", `[]`, `[]`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var deleted atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == modelsPath && r.URL.Query().Get("including_downloading") == "false":
					fmt.Fprint(w, test.downloaded)
				case r.Method == http.MethodGet && r.URL.Path == modelsPath+"running":
					fmt.Fprint(w, test.running)
				case r.Method == http.MethodDelete && r.URL.EscapedPath() == modelsPath+"demo%2Fcanonical":
					if r.Host != tiinyModelsHost || deleted.Swap(true) {
						t.Errorf("unexpected delete request: %s %s", r.Host, r.URL)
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
			err = client.deleteDownloadedModel(context.Background(), "demo/alias")
			if (err == nil) != test.wantDelete || deleted.Load() != test.wantDelete {
				t.Fatalf("delete error %v, sent DELETE %t, wanted %t", err, deleted.Load(), test.wantDelete)
			}
		})
	}
}
