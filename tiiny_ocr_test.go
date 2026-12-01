package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestOCRImageEncoding(t *testing.T) {
	const jpeg = "data:image/jpeg;base64,/9j/2Q=="
	for _, test := range []struct {
		name  string
		path  string
		input string
	}{
		{"text", "/v1/ocr", jpeg},
		{"layout", "/v1/ocr/layout", "/9j/2Q=="},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != test.path || r.URL.Query().Get("model") != "example/ocr" {
					t.Errorf("unexpected OCR request: %s %s", r.Method, r.URL)
				}
				var payload map[string]string
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil ||
					payload["input"] != test.input || payload["response_format"] != "json" {
					t.Errorf("OCR request payload: %v, %v", payload, err)
				}
				fmt.Fprint(w, `{"data":[{"text":"POCKET 123"}]}`)
			}))
			defer server.Close()
			base, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			service := &TiinyService{session: &tiinySession{
				client: tiinyClient{base: *base, http: server.Client()},
				ctx:    ctx,
				close:  cancel,
			}}
			result, err := service.OCR(ctx, "example/ocr", jpeg, test.name == "layout")
			if err != nil || result.Text != "POCKET 123" {
				t.Fatalf("OCR text: %q, %v", result.Text, err)
			}
		})
	}
}
