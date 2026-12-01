package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVaultFilesSearchAndManagement(t *testing.T) {
	const sourceID = "file-test#1"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != tiinyVaultHost || r.Header.Get("Authorization") != "Bearer vault-fixture" {
			t.Error("Vault host or authorization header was not forwarded")
		}
		if r.Method == http.MethodGet && r.URL.Path == "/kb/sources/files" {
			if r.URL.Query().Get("limit") != "50" || r.URL.Query().Get("offset") != "50" {
				t.Error("incorrect Vault page parameters")
			}
			fmt.Fprint(w, `{"total":52,"items":[{"source_id":"file-test#1","filename":"회의록.txt","size_bytes":120,"vectorize_status":"queued"},{"source_id":"file-2","filename":"memo.txt","is_indexed":true}]}`)
			return
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/kb/retrieve":
			if payload["question"] != "회의 일정" || payload["fast_mode"] != true {
				t.Error("incorrect Vault retrieval body")
			}
			fmt.Fprint(w, `{"success":true,"results":[{"filename":"회의록.txt","lossless_restatement":"회의는 오전 10시입니다."}]}`)
		case r.Method == http.MethodPost && (r.URL.Path == "/kb/finalize" || r.URL.Path == "/kb/delete-memory"):
			if payload["source_id"] != sourceID {
				t.Error("Vault mutation received the wrong source ID")
			}
			fmt.Fprint(w, `{"success":true,"source_id":"file-test#1"}`)
		case r.Method == http.MethodPatch && r.URL.EscapedPath() == "/kb/sources/file-test%231":
			if payload["filename"] != "새 회의록.txt" {
				t.Error("Vault rename received the wrong filename")
			}
			fmt.Fprint(w, `{"success":true}`)
		default:
			t.Errorf("unexpected Vault operation: %s %s", r.Method, r.URL.EscapedPath())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	service := vaultTestService(t, server)
	page, err := service.VaultFiles(t.Context(), 50)
	if err != nil || page.Offset != 50 || page.Limit != 50 || page.Total != 52 || len(page.Files) != 2 {
		t.Fatalf("invalid Vault page %+v, %v", page, err)
	}
	if page.Files[0].ID != sourceID || page.Files[0].Index != "queued" || page.Files[0].Bytes == nil || *page.Files[0].Bytes != 120 || page.Files[1].Index != "indexed" {
		t.Errorf("unexpected parsed Vault files: %+v", page.Files)
	}
	matches, err := service.QueryVault(t.Context(), "  회의 일정  ")
	if err != nil || len(matches) != 1 || matches[0].Text != "회의는 오전 10시입니다." || matches[0].Name != "회의록.txt" {
		t.Fatalf("unexpected retrieval result %+v, %v", matches, err)
	}
	if err := service.IndexVaultFile(t.Context(), sourceID); err != nil {
		t.Error(err)
	}
	if err := service.RenameVaultFile(t.Context(), sourceID, "새 회의록.txt"); err != nil {
		t.Error(err)
	}
	if err := service.DeleteVaultFile(t.Context(), sourceID); err != nil {
		t.Error(err)
	}
	if err := service.DeleteVaultFile(t.Context(), "../another"); err == nil {
		t.Error("accepted an invalid Vault ID")
	}
}

func TestVaultFileTransferKeepsOriginalOnFailedDownload(t *testing.T) {
	const contents = "A local Vault fixture\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/kb/upload":
			if r.ContentLength <= int64(len(contents)) {
				t.Error("missing multipart request length")
			}
			file, header, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			defer file.Close()
			data, err := io.ReadAll(file)
			if err != nil || header.Filename != "장치 메모.txt" || string(data) != contents {
				t.Error("multipart file did not preserve the name and bytes")
			}
			fmt.Fprint(w, `{"success":true,"source_id":"file-test"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/kb/files/file-test":
			fmt.Fprint(w, contents)
		case r.Method == http.MethodGet && r.URL.Path == "/kb/files/file-incomplete":
			w.Header().Set("Content-Length", "1024")
			fmt.Fprint(w, "short file")
		default:
			t.Errorf("unexpected transfer: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	service := vaultTestService(t, server)
	client := service.session.client
	directory := t.TempDir()
	source := filepath.Join(directory, "장치 메모.txt")
	if err := os.WriteFile(source, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	if err := client.uploadVaultFile(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(directory, "download.txt")
	if err := client.downloadVaultFile(t.Context(), "file-test", target); err != nil {
		t.Fatal(err)
	}
	if err := client.downloadVaultFile(t.Context(), "file-incomplete", target); err == nil {
		t.Error("saved an incomplete transferred file")
	}
	value, err := os.ReadFile(target)
	if err != nil || string(value) != contents {
		t.Fatalf("the existing file was not preserved: %v", err)
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 2 {
		t.Errorf("incomplete transfer left temporary files: %v", err)
	}
}

func TestVaultSummaryUsesDeviceClockAndModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == vaultSchedulePath:
			fmt.Fprint(w, `{"nightly_start_hour":23,"nightly_start_minute":15}`)
		case r.Method == http.MethodGet && r.URL.Path == vaultModelPath:
			fmt.Fprint(w, `{"model_id":"some/model","automatic_summary_enabled":true}`)
		case r.Method == http.MethodPut:
			raw, _ := io.ReadAll(r.Body)
			if r.URL.Path == vaultSchedulePath && !strings.Contains(string(raw), `"nightly_start_minute":30`) ||
				r.URL.Path == vaultModelPath && string(raw) != `{"model_id":""}` {
				t.Error("unexpected Vault summary update")
			}
			fmt.Fprint(w, `{"success":true}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	service := vaultTestService(t, server)
	config, err := service.VaultSummary(t.Context())
	if err != nil || config.Time != "23:15" || config.Model != "some/model" || !config.Enabled {
		t.Fatalf("unexpected Vault summary %+v, %v", config, err)
	}
	if err := service.SetVaultSummaryTime(t.Context(), "03:30"); err != nil {
		t.Error(err)
	}
	if err := service.SetVaultSummaryModel(t.Context(), ""); err != nil {
		t.Error(err)
	}
}

func vaultTestService(t *testing.T, server *httptest.Server) *TiinyService {
	t.Helper()
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	return &TiinyService{session: &tiinySession{
		ctx: ctx, close: cancel,
		client: tiinyClient{base: *base, http: server.Client(), key: "vault-fixture"},
	}}
}
