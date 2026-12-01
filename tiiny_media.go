package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const videoJobsPath = "/v1/videos"
const videoMediaPath = "/generated-video/"
const imageMediaPath = "/generated-image/"
const audioMediaPath = "/generated-audio/"
const speechMediaPath = "/generated-speech/"

type generatedMedia struct {
	id   string
	data []byte
}

type TiinyMediaSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type TiinyMediaOptions struct {
	Sizes        []TiinyMediaSize `json:"sizes"`
	StepOptions  []int            `json:"stepOptions"`
	DefaultSteps int              `json:"defaultSteps"`
	Family       string           `json:"family"`
}

func (s *TiinyService) MediaOptions(ctx context.Context, model, kind string) (TiinyMediaOptions, error) {
	if strings.TrimSpace(model) == "" {
		return TiinyMediaOptions{}, errors.New("로드된 모델을 선택하세요.")
	}
	client, ctx, done, err := s.operation(ctx, 12*time.Second)
	if err != nil {
		return TiinyMediaOptions{}, err
	}
	defer done()
	path := "/v1/image/resolutions"
	switch kind {
	case "image":
	case "video":
		path = "/v1/video/info"
	default:
		return TiinyMediaOptions{}, errors.New("알 수 없는 생성 유형입니다.")
	}
	raw, err := client.json(ctx, http.MethodGet, path+"?model="+url.QueryEscape(model), "", nil)
	if err != nil {
		return TiinyMediaOptions{}, err
	}
	return decodeMediaOptions(payloadObject(raw)), nil
}

func decodeMediaOptions(data tiinyObject) TiinyMediaOptions {
	options := TiinyMediaOptions{Sizes: []TiinyMediaSize{}, StepOptions: []int{}, Family: firstText(data, "family")}
	var sizes []TiinyMediaSize
	for _, field := range []string{"resolutions", "canvases"} {
		_ = json.Unmarshal(data[field], &sizes)
		if len(sizes) != 0 {
			break
		}
	}
	for _, size := range sizes {
		if size.Width > 0 && size.Height > 0 {
			options.Sizes = append(options.Sizes, size)
		}
	}
	sort.SliceStable(options.Sizes, func(i, j int) bool {
		a, b := options.Sizes[i], options.Sizes[j]
		return int64(a.Width)*int64(a.Height) < int64(b.Width)*int64(b.Height)
	})
	var steps []int
	_ = json.Unmarshal(data["step_options"], &steps)
	for _, step := range steps {
		if step > 0 {
			options.StepOptions = append(options.StepOptions, step)
		}
	}
	sort.Ints(options.StepOptions)
	_ = json.Unmarshal(data["default_steps"], &options.DefaultSteps)
	return options
}

type TiinyImageRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
	Steps  int    `json:"steps,omitempty"`
}

func (s *TiinyService) GenerateImage(ctx context.Context, request TiinyImageRequest) (string, error) {
	request.Prompt = strings.TrimSpace(request.Prompt)
	if err := validateMediaRequest(request.Model, request.Prompt, request.Width, request.Height, request.Steps); err != nil {
		return "", err
	}
	session, ctx, done, err := s.sessionOperation(ctx, 5*time.Minute)
	if err != nil {
		return "", err
	}
	defer done()
	response, err := session.client.request(ctx, http.MethodPost, "/v1/image/generate", "", request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	const maxImageBytes = 16 << 20
	content, err := io.ReadAll(io.LimitReader(response.Body, maxImageBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("생성된 이미지를 읽을 수 없습니다.")
	}
	if len(content) > maxImageBytes {
		return "", errors.New("생성된 이미지가 16MB를 초과했습니다.")
	}
	if http.DetectContentType(content) != "image/png" {
		return "", errors.New("Tiiny가 PNG 이미지를 반환하지 않았습니다.")
	}
	return s.cacheGeneratedMedia(session, imageMediaPath, content)
}

func (s *TiinyService) cacheGeneratedMedia(session *tiinySession, path string, content []byte) (string, error) {
	media := &generatedMedia{id: rand.Text(), data: content}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != session {
		return "", context.Canceled
	}
	if session.generated == nil {
		session.generated = make(map[string]*generatedMedia)
	}
	session.generated[path] = media
	return path + media.id, nil
}

type TiinyVideoRequest struct {
	Model   string  `json:"model"`
	Prompt  string  `json:"prompt"`
	Width   int     `json:"width,omitempty"`
	Height  int     `json:"height,omitempty"`
	Seconds float64 `json:"seconds,omitempty"`
	Steps   int     `json:"steps,omitempty"`
}

type TiinyVideoJob struct {
	ID           string   `json:"id"`
	Model        string   `json:"model"`
	Status       string   `json:"status"`
	Progress     *float64 `json:"progress"`
	CreatedAt    int64    `json:"createdAt"`
	Size         string   `json:"size"`
	Seconds      *float64 `json:"seconds"`
	Frames       int      `json:"frames"`
	FPS          int      `json:"fps"`
	ErrorCode    string   `json:"errorCode"`
	ErrorMessage string   `json:"errorMessage"`
}

func (s *TiinyService) SubmitVideo(ctx context.Context, request TiinyVideoRequest) (TiinyVideoJob, error) {
	request.Prompt = strings.TrimSpace(request.Prompt)
	if err := validateMediaRequest(request.Model, request.Prompt, request.Width, request.Height, request.Steps); err != nil {
		return TiinyVideoJob{}, err
	}
	if request.Seconds < 0 || math.IsNaN(request.Seconds) || math.IsInf(request.Seconds, 0) {
		return TiinyVideoJob{}, errors.New("영상 길이에 양수를 입력하세요.")
	}
	client, ctx, done, err := s.operation(ctx, 20*time.Second)
	if err != nil {
		return TiinyVideoJob{}, err
	}
	defer done()
	raw, err := client.readJSON(ctx, http.MethodPost, videoJobsPath, "", request)
	if err != nil {
		return TiinyVideoJob{}, err
	}
	return decodeVideoJob(payloadObject(raw))
}

func (s *TiinyService) VideoJobs(ctx context.Context) ([]TiinyVideoJob, error) {
	client, ctx, done, err := s.operation(ctx, 10*time.Second)
	if err != nil {
		return nil, err
	}
	defer done()
	raw, err := client.json(ctx, http.MethodGet, videoJobsPath, "", nil)
	if err != nil {
		return nil, err
	}
	rows, err := objectList(raw, "data", "videos")
	if err != nil {
		return nil, err
	}
	jobs := make([]TiinyVideoJob, 0, len(rows))
	for _, row := range rows {
		job, err := decodeVideoJob(row)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	sort.SliceStable(jobs, func(i, j int) bool { return jobs[i].CreatedAt > jobs[j].CreatedAt })
	return jobs, nil
}

func decodeVideoJob(row tiinyObject) (TiinyVideoJob, error) {
	job := TiinyVideoJob{ID: firstText(row, "id"), Model: firstText(row, "model"), Status: firstText(row, "status"), Size: firstText(row, "size")}
	if !validVideoID(job.ID) || job.Status == "" {
		return job, errors.New("Tiiny 영상 작업 응답을 확인할 수 없습니다.")
	}
	_ = json.Unmarshal(row["created_at"], &job.CreatedAt)
	_ = json.Unmarshal(row["frames"], &job.Frames)
	_ = json.Unmarshal(row["fps"], &job.FPS)
	job.Seconds = firstNumber(row, "seconds")
	if progress := firstNumber(row, "progress"); progress != nil {
		job.Progress = validPercent(*progress)
	}
	failure := asObject(row["error"])
	job.ErrorCode = firstText(failure, "code")
	message := []rune(firstText(failure, "message"))
	if len(message) > 500 {
		message = message[:500]
	}
	job.ErrorMessage = string(message)
	return job, nil
}

func (s *TiinyService) CancelVideo(ctx context.Context, id string) error {
	if !validVideoID(id) {
		return errors.New("올바른 영상 작업 ID가 필요합니다.")
	}
	client, ctx, done, err := s.operation(ctx, 15*time.Second)
	if err != nil {
		return err
	}
	defer done()
	path := videoJobsPath + "/" + id
	raw, err := client.readJSON(ctx, http.MethodGet, path, "", nil)
	if err != nil {
		return err
	}
	job, err := decodeVideoJob(payloadObject(raw))
	if err != nil {
		return err
	}
	if job.Status != "queued" && job.Status != "in_progress" {
		return errors.New("이미 생성이 종료된 영상 작업입니다.")
	}
	_, err = client.json(ctx, http.MethodDelete, path, "", nil)
	return err
}

func validVideoID(id string) bool {
	return id != "" && len(id) <= 128 && strings.IndexFunc(id, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-')
	}) < 0
}

func validateMediaRequest(model, prompt string, width, height, steps int) error {
	if strings.TrimSpace(model) == "" || prompt == "" {
		return errors.New("로드된 모델을 선택하고 프롬프트를 입력하세요.")
	}
	if (width == 0) != (height == 0) || width < 0 || height < 0 {
		return errors.New("해상도는 가로와 세로를 함께 지정하세요.")
	}
	if steps < 0 {
		return errors.New("스텝에 양수를 입력하세요.")
	}
	return nil
}

func (s *TiinyService) mediaAssets(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, ok := strings.CutPrefix(r.URL.Path, imageMediaPath); ok {
			s.serveGeneratedMedia(w, r, imageMediaPath, id, "tiiny-image.png", "image/png")
			return
		}
		if id, ok := strings.CutPrefix(r.URL.Path, audioMediaPath); ok {
			s.serveGeneratedMedia(w, r, audioMediaPath, id, "tiiny-voice.wav", "audio/wav")
			return
		}
		if id, ok := strings.CutPrefix(r.URL.Path, speechMediaPath); ok {
			s.serveGeneratedMedia(w, r, speechMediaPath, id, "tiiny-speech.wav", "audio/wav")
			return
		}
		id, ok := strings.CutPrefix(r.URL.Path, videoMediaPath)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		if !validVideoID(id) || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			http.NotFound(w, r)
			return
		}
		client, ctx, done, err := s.operation(r.Context(), 3*time.Minute)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		defer done()
		headers := http.Header{}
		if rangeHeader := r.Header.Get("Range"); rangeHeader != "" {
			headers.Set("Range", rangeHeader)
		}
		response, err := client.requestWithHeaders(ctx, http.MethodGet, videoJobsPath+"/"+id+"/content", "", nil, headers)
		if err != nil {
			if errors.Is(err, errTiinyNotFound) {
				http.NotFound(w, r)
				return
			}
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer response.Body.Close()
		contentType, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
		if contentType != "video/mp4" {
			http.Error(w, "Tiiny가 MP4를 반환하지 않았습니다.", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		for _, header := range []string{"Content-Length", "Content-Range", "Accept-Ranges"} {
			if value := response.Header.Get(header); value != "" {
				w.Header().Set(header, value)
			}
		}
		if r.URL.Query().Get("download") == "1" {
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", id+".mp4"))
		}
		w.WriteHeader(response.StatusCode)
		if r.Method == http.MethodGet {
			_, _ = io.Copy(w, response.Body)
		}
	})
}

func (s *TiinyService) serveGeneratedMedia(w http.ResponseWriter, r *http.Request, path, id, filename, contentType string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	var media *generatedMedia
	if s.session != nil {
		media = s.session.generated[path]
	}
	s.mu.Unlock()
	if media == nil || media.id != id {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	}
	http.ServeContent(w, r, filename, time.Time{}, bytes.NewReader(media.data))
}
