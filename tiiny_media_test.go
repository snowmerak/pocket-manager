package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestGeneratedPNGDownloadBelongsToSession(t *testing.T) {
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/image/generate" {
			t.Errorf("Unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes.Bytes())
	}))
	defer server.Close()
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service := &TiinyService{session: &tiinySession{client: tiinyClient{base: *base, http: server.Client()}, ctx: ctx, close: cancel}}
	path, err := service.GenerateImage(ctx, TiinyImageRequest{Model: "test/image", Prompt: "A boat"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, path+"?download=1", nil)
	reply := httptest.NewRecorder()
	handler := service.mediaAssets(http.NotFoundHandler())
	handler.ServeHTTP(reply, request)
	if reply.Code != http.StatusOK || !bytes.Equal(reply.Body.Bytes(), pngBytes.Bytes()) ||
		!strings.Contains(reply.Header().Get("Content-Disposition"), "tiiny-image.png") {
		t.Fatalf("PNG download failed: %d, %s", reply.Code, reply.Header().Get("Content-Disposition"))
	}
	service.Disconnect()
	expired := httptest.NewRecorder()
	handler.ServeHTTP(expired, request)
	if expired.Code != http.StatusNotFound {
		t.Fatal("Generated PNG is still accessible after disconnect")
	}
}

func TestSpeechOptionsAndIndependentWAVResults(t *testing.T) {
	const model = "example/speech"
	const wav = "RIFF\x04\x00\x00\x00WAVE"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/capabilities":
			if r.URL.Query().Get("model") != model {
				t.Errorf("wrong TTS model in options request: %s", r.URL)
			}
			_, _ = io.WriteString(w, `{"supported_speakers":["F1"],"supported_languages":["ko","en"]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/audio/speech":
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload["response_format"] != "wav" {
				t.Errorf("invalid TTS request: %v, %v", payload, err)
			}
			switch payload["input"] {
			case "With options":
				if payload["model"] != model || payload["voice"] != "F1" || payload["language"] != "ko" || payload["instruct"] != "Calm" || len(payload) != 6 {
					t.Errorf("unexpected TTS options: %+v", payload)
				}
			case "Default":
				if payload["model"] != model || len(payload) != 3 {
					t.Errorf("default synthesis included extra fields: %+v", payload)
				}
			case "Clone":
				if payload["ref_text"] != "Reference" || payload["ref_audio"] != base64.StdEncoding.EncodeToString([]byte(wav)) {
					t.Errorf("voice cloning request lost its reference: %+v", payload)
				}
			default:
				t.Errorf("unexpected input: %q", payload["input"])
			}
			_, _ = io.WriteString(w, wav)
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
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service := &TiinyService{session: &tiinySession{client: tiinyClient{base: *base, http: server.Client()}, ctx: ctx, close: cancel}}
	options, err := service.SpeechOptions(ctx, model)
	if err != nil || strings.Join(options.Speakers, ",") != "F1" || strings.Join(options.Languages, ",") != "ko,en" {
		t.Fatalf("invalid speech options: %+v, %v", options, err)
	}
	clone, err := service.CloneVoice(ctx, TiinyVoiceCloneRequest{
		Model: "example/clone", Text: "Clone", ReferenceText: "Reference",
		Reference: "data:audio/wav;base64," + base64.StdEncoding.EncodeToString([]byte(wav)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SynthesizeSpeech(ctx, TiinySpeechRequest{
		Model: model, Text: " With options ", Voice: "F1", Language: "ko", Instruct: "Calm",
	}); err != nil {
		t.Fatal(err)
	}
	speech, err := service.SynthesizeSpeech(ctx, TiinySpeechRequest{Model: model, Text: "Default"})
	if err != nil {
		t.Fatal(err)
	}
	handler := service.mediaAssets(http.NotFoundHandler())
	for _, sample := range []struct{ path, filename string }{{clone, "tiiny-voice.wav"}, {speech, "tiiny-speech.wav"}} {
		request := httptest.NewRequest(http.MethodGet, sample.path+"?download=1", nil)
		reply := httptest.NewRecorder()
		handler.ServeHTTP(reply, request)
		if reply.Code != http.StatusOK || reply.Body.String() != wav || reply.Header().Get("Content-Type") != "audio/wav" ||
			!strings.Contains(reply.Header().Get("Content-Disposition"), sample.filename) {
			t.Errorf("%s is not downloadable: %d, %v", sample.filename, reply.Code, reply.Header())
		}
	}
}

func TestSubmitVideoReturnsQueuedJob(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/videos" {
			t.Errorf("Unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var request TiinyVideoRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Width != 832 ||
			request.Height != 480 || request.Seconds != 1 || request.Steps != 4 {
			t.Errorf("Unexpected generation settings: %+v (%v)", request, err)
		}
		_, _ = io.WriteString(w, `{"id":"video_1","status":"queued","progress":0}`)
	}))
	defer server.Close()
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service := &TiinyService{session: &tiinySession{client: tiinyClient{base: *base, http: server.Client()}, ctx: ctx, close: cancel}}
	job, err := service.SubmitVideo(ctx, TiinyVideoRequest{Model: "test/video", Prompt: "A boat", Width: 832, Height: 480, Seconds: 1, Steps: 4})
	if err != nil || job.ID != "video_1" || job.Status != "queued" {
		t.Fatalf("Submission did not return its queued job: %+v, %v", job, err)
	}
}

func TestVideoJobRetainsTerminalError(t *testing.T) {
	body := []byte(`{"id":"video_1","status":"failed","seconds":"1","frames":25,"progress":0,
		"error":{"code":"GENERATION_TIMEOUT","message":"video generation exceeded the gateway time limit"}}`)
	job, err := decodeVideoJob(asObject(body))
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "failed" || job.ErrorCode != "GENERATION_TIMEOUT" || !strings.Contains(job.ErrorMessage, "time limit") ||
		job.Seconds == nil || *job.Seconds != 1 || job.Progress == nil || *job.Progress != 0 {
		t.Fatalf("Unexpected job: %+v", job)
	}
}

func TestCancelVideoPreservesCompletedJob(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/videos/video_1" {
			t.Errorf("Unexpected request: %s %s", r.Method, r.URL.Path)
		}
		io.WriteString(w, `{"id":"video_1","status":"completed"}`)
	}))
	defer server.Close()
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service := &TiinyService{session: &tiinySession{client: tiinyClient{base: *base, http: server.Client()}, ctx: ctx, close: cancel}}
	if err := service.CancelVideo(ctx, "video_1"); err == nil {
		t.Fatal("A completed job should not be canceled")
	}
}

func TestVideoMediaPreservesRangeAndKeepsKeyOnBackend(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/videos/video_1/content" || r.Header.Get("Range") != "bytes=0-3" ||
			r.Header.Get("Authorization") != "Bearer device-test-key" {
			t.Error("Upstream did not receive the media path, Range and authorization")
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Range", "bytes 0-3/40")
		w.Header().Set("Content-Disposition", "attachment")
		w.WriteHeader(http.StatusPartialContent)
		io.WriteString(w, "mp4!")
	}))
	defer server.Close()
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service := &TiinyService{session: &tiinySession{client: tiinyClient{base: *base, key: "device-test-key", http: server.Client()}, ctx: ctx, close: cancel}}
	for _, query := range []string{"", "?download=1"} {
		request := httptest.NewRequest(http.MethodGet, "/generated-video/video_1"+query, nil)
		request.Header.Set("Range", "bytes=0-3")
		reply := httptest.NewRecorder()
		service.mediaAssets(http.NotFoundHandler()).ServeHTTP(reply, request)
		if reply.Code != http.StatusPartialContent || reply.Header().Get("Content-Range") != "bytes 0-3/40" || reply.Body.String() != "mp4!" {
			t.Fatalf("Unexpected relay result: %d %s", reply.Code, reply.Body.String())
		}
		if reply.Header().Get("Authorization") != "" {
			t.Fatal("Relay leaked the device key to the webview")
		}
		if disposition := reply.Header().Get("Content-Disposition"); (query == "" && disposition != "") || (query != "" && !strings.Contains(disposition, "video_1.mp4")) {
			t.Fatalf("Unexpected content disposition for %q: %q", query, disposition)
		}
	}
}
