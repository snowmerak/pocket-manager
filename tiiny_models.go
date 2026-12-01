package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type TiinyModel struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Type          string   `json:"type"`
	Description   string   `json:"description"`
	Size          string   `json:"size"`
	Progress      *float64 `json:"progress"`
	Downloading   bool     `json:"downloading"`
	DownloadState string   `json:"downloadState"`
	Loading       bool     `json:"loading"`
	aliases       []string
}

func modelPath(id string) (string, error) {
	if id == "" || strings.TrimSpace(id) != id || len(id) > 512 ||
		id == "." || id == ".." || strings.ContainsAny(id, "\x00\r\n") {
		return "", errors.New("올바른 모델 ID가 필요합니다.")
	}
	return modelsPath + url.PathEscape(id), nil
}

func (c tiinyClient) listModels(ctx context.Context, scope string) ([]TiinyModel, error) {
	var path, host string
	switch scope {
	case "store":
		path = modelsPath + "online_models"
	case "downloaded":
		path = modelsPath + "?including_downloading=false"
	case "loaded":
		path = modelsPath + "running"
	case "downloads":
		path, host = modelsPath+"?including_downloading=true", tiinyModelsHost
	default:
		return nil, errors.New("알 수 없는 모델 목록입니다.")
	}
	raw, err := c.json(ctx, http.MethodGet, path, host, nil)
	if err != nil {
		return nil, err
	}
	if scope == "loaded" {
		return decodeRunningModels(raw)
	}
	return decodeModels(raw, scope)
}

func decodeModels(raw json.RawMessage, scope string) ([]TiinyModel, error) {
	rows, err := objectList(raw, "data", "result", "models", "items", "online_models", "downloaded_models", "running_models")
	if err != nil {
		return nil, err
	}
	models := make([]TiinyModel, 0, len(rows))
	for _, row := range rows {
		model, err := decodeModel(row)
		if err != nil {
			return nil, err
		}
		if scope != "downloads" || model.DownloadState != "" {
			models = append(models, model)
		}
	}
	return models, nil
}

func decodeModel(row tiinyObject) (TiinyModel, error) {
	id := firstText(row, "model_id", "id", "fullname", "full_name", "repo_id")
	if id == "" {
		return TiinyModel{}, errors.New("장치 모델 목록에 식별자가 없는 항목이 있습니다.")
	}
	name := firstText(row, "display_name", "name", "model_name", "fullname")
	if name == "" {
		name = id
	}
	download := asObject(row["download_status"])
	if download == nil {
		download = asObject(row["download"])
	}
	model := TiinyModel{
		ID:            id,
		Name:          name,
		Type:          firstText(row, "model_type", "type", "task", "pipeline_tag"),
		Description:   firstText(row, "description", "desc", "model_desc"),
		Size:          firstText(row, "size_str", "size", "disk_size"),
		Progress:      modelProgress(row, download),
		DownloadState: downloadState(row, download),
	}
	if model.DownloadState == "downloading" && model.Progress != nil && *model.Progress >= 100 {
		model.DownloadState = "finalizing"
	}
	model.Downloading = model.DownloadState == "downloading" || model.DownloadState == "queued" || model.DownloadState == "finalizing"
	if model.Size == "" {
		model.Size = byteSize(row["total_size"], row["file_size"], row["size_bytes"], row["size"])
	}
	for _, field := range []string{"model_id", "id", "fullname", "full_name", "repo_id"} {
		if alias := asText(row[field]); alias != "" {
			model.aliases = append(model.aliases, alias)
		}
	}
	if model.Size == "" {
		var tags []tiinyObject
		if json.Unmarshal(row["tags"], &tags) == nil {
			for _, tag := range tags {
				if len(tags) == 1 || model.matches(firstText(tag, "model_id")) {
					model.Size = byteSize(tag["size"])
					if model.Size != "" {
						break
					}
				}
			}
		}
	}
	return model, nil
}

func decodeRunningModels(raw json.RawMessage) ([]TiinyModel, error) {
	root := payloadObject(raw)
	instances := asObject(root["instances"])
	if root["running"] == nil && root["pending"] == nil && instances == nil {
		return decodeModels(raw, "loaded")
	}
	models := []TiinyModel{}
	index := map[string]int{}

	// The gateway returns flat ID arrays as well as instance objects.
	// Keep pending IDs visible to management guards, and trust instance
	// readiness over membership in the flat running array.
	for _, group := range []struct {
		raw               json.RawMessage
		pending, detailed bool
	}{
		{root["running"], false, false},
		{root["pending"], true, false},
		{instances["pending"], true, true},
		{instances["running"], false, true},
	} {
		if group.raw == nil {
			continue
		}
		var entries []json.RawMessage
		if json.Unmarshal(group.raw, &entries) != nil {
			return nil, errors.New("로드된 모델의 실행 상태 응답을 읽을 수 없습니다.")
		}
		for _, entry := range entries {
			row := asObject(entry)
			model := TiinyModel{ID: asText(entry)}
			model.Name = model.ID
			if row != nil {
				var err error
				model, err = decodeModel(row)
				if err != nil {
					return nil, err
				}
			}
			if model.ID == "" {
				return nil, errors.New("로드된 모델 응답에 모델 ID가 없습니다.")
			}
			model.Loading = group.pending
			if row == nil {
				model.Loading = model.Loading || instances != nil
			} else if state := firstText(row, "status"); state != "" && state != "running" {
				model.Loading = true
			}
			if model.Progress != nil && *model.Progress < 100 {
				model.Loading = true
			}
			if i, exists := index[model.ID]; exists {
				if group.detailed && (models[i].Loading || !model.Loading) {
					models[i] = model
				} else if group.pending && !group.detailed {
					models[i].Loading = true
				}
				continue
			}
			index[model.ID] = len(models)
			models = append(models, model)
		}
	}
	return models, nil
}

func downloadState(row, download tiinyObject) string {
	for source, status := range []string{
		firstText(row, "status", "state"),
		firstText(row, "download_status", "download_state"),
		firstText(download, "status", "state"),
	} {
		switch strings.ToLower(status) {
		case "queued", "download_queued", "waiting":
			return "queued"
		case "downloading", "download_in_progress":
			return "downloading"
		case "in_progress":
			if source > 0 {
				return "downloading"
			}
		case "download_stop", "paused", "download_paused":
			return "paused"
		case "error", "failed", "download_failed", "download_error":
			return "failed"
		case "finalizing":
			return "finalizing"
		case "downloaded", "completed", "success", "finished", "cancelled", "canceled", "loaded", "loading", "running", "stopped":
			return ""
		}
	}
	if string(row["is_downloading"]) == "true" {
		return "downloading"
	}
	return ""
}

func modelProgress(row, download tiinyObject) *float64 {
	for _, object := range []tiinyObject{download, row} {
		if progress := firstNumber(object, "download_percent", "progress_percent", "percentage", "percent"); progress != nil {
			return validPercent(*progress)
		}
		if progress := firstNumber(object, "download_progress", "progress"); progress != nil {
			return validPercent(*progress)
		}
	}
	return nil
}

func firstNumber(object tiinyObject, keys ...string) *float64 {
	for _, key := range keys {
		raw := object[key]
		if len(raw) == 0 || string(raw) == "null" {
			continue
		}
		s := strings.TrimSpace(strings.TrimSuffix(asText(raw), "%"))
		if s == "" {
			s = string(raw)
		}
		if number, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(number) && !math.IsInf(number, 0) {
			return &number
		}
	}
	return nil
}

func validPercent(number float64) *float64 {
	if number < 0 || number > 100 {
		return nil
	}
	return &number
}

func metricPercentage(object tiinyObject, prefixes ...string) *float64 {
	for _, prefix := range prefixes {
		if number := firstNumber(object, prefix+"_usage_percent", prefix+"_usage_percentage", prefix+"_percentage",
			prefix+"_percent", prefix+"_utilization", prefix+"_usage", prefix); number != nil {
			return validPercent(*number)
		}
		for _, suffix := range []string{"", "_usage", "_info"} {
			nested := asObject(object[prefix+suffix])
			if number := firstNumber(nested, "total_percent", "usage_percent", "usage_percentage", "percentage", "percent", "utilization", "usage"); number != nil {
				return validPercent(*number)
			}
			used := firstNumber(nested, "used", "used_bytes", "used_mb")
			total := firstNumber(nested, "total", "total_bytes", "total_mb")
			if used != nil && total != nil && *total > 0 {
				return validPercent(*used / *total * 100)
			}
		}
	}
	for _, key := range []string{"usage", "system", "metrics", "resources"} {
		if nested := asObject(object[key]); nested != nil {
			if percent := metricPercentage(nested, prefixes...); percent != nil {
				return percent
			}
		}
	}
	return nil
}

func byteSize(values ...json.RawMessage) string {
	for _, value := range values {
		var size float64
		if json.Unmarshal(value, &size) == nil && size > 0 {
			switch {
			case size >= 1<<30:
				return fmt.Sprintf("%.1f GB", size/(1<<30))
			case size >= 1<<20:
				return fmt.Sprintf("%.1f MB", size/(1<<20))
			default:
				return fmt.Sprintf("%.0f B", size)
			}
		}
	}
	return ""
}

func (s *TiinyService) Models(ctx context.Context, scope string) ([]TiinyModel, error) {
	client, ctx, done, err := s.operation(ctx, 15*time.Second)
	if err != nil {
		return nil, err
	}
	defer done()
	return client.listModels(ctx, scope)
}

func (s *TiinyService) ChangeModel(ctx context.Context, id, action string) error {
	path, err := modelPath(id)
	if err != nil {
		return err
	}
	client, ctx, done, err := s.operation(ctx, 45*time.Second)
	if err != nil {
		return err
	}
	defer done()
	s.modelChanges.Lock()
	defer s.modelChanges.Unlock()
	switch action {
	case "download":
		_, err = client.json(ctx, http.MethodPost, path+"/download", "", nil)
	case "resume":
		return client.continueDownload(ctx, id, "paused")
	case "retry":
		return client.continueDownload(ctx, id, "failed")
	case "load":
		_, err = client.json(ctx, http.MethodPost, path+"/start", "", nil)
	case "unload":
		_, err = client.json(ctx, http.MethodPost, path+"/stop", "", nil)
	case "delete":
		return client.deleteDownloadedModel(ctx, id)
	default:
		return errors.New("알 수 없는 모델 작업입니다.")
	}
	return err
}

func (c tiinyClient) deleteDownloadedModel(ctx context.Context, id string) error {
	installed, err := c.listModels(ctx, "downloaded")
	if err != nil {
		return err
	}
	for _, model := range installed {
		if !model.matches(id) || model.DownloadState != "" {
			continue
		}
		loaded, err := c.listModels(ctx, "loaded")
		if err != nil {
			return err
		}
		for _, runtimeModel := range loaded {
			if runtimeModel.matches(id) || runtimeModel.matches(model.ID) || model.matches(runtimeModel.ID) {
				return errors.New("로드된 모델을 삭제하려면 먼저 언로드하세요.")
			}
		}
		path, err := modelPath(model.ID)
		if err != nil {
			return err
		}
		_, err = c.json(ctx, http.MethodDelete, path, tiinyModelsHost, nil)
		return err
	}
	return errors.New("설치된 모델을 확인할 수 없습니다. 목록을 새로고침하세요.")
}

func (c tiinyClient) continueDownload(ctx context.Context, id, state string) error {
	downloads, err := c.listModels(ctx, "downloads")
	if err != nil {
		return err
	}
	for _, model := range downloads {
		if model.DownloadState != state || !model.matches(id) {
			continue
		}
		path, err := modelPath(model.ID)
		if err != nil {
			return err
		}
		// Tiiny uses the same endpoint for a new download and a resume.
		_, err = c.json(ctx, http.MethodPost, path+"/download", tiinyModelsHost, nil)
		return err
	}
	return errors.New("다운로드 상태가 변경됐습니다. 목록을 새로고침하세요.")
}

func (s *TiinyService) CancelDownload(ctx context.Context, id string) error {
	client, ctx, done, err := s.operation(ctx, 20*time.Second)
	if err != nil {
		return err
	}
	defer done()

	s.modelChanges.Lock()
	defer s.modelChanges.Unlock()
	return client.cancelDownload(ctx, id)
}

func (c tiinyClient) cancelDownload(ctx context.Context, id string) error {
	if _, err := modelPath(id); err != nil {
		return err
	}
	model, err := c.cancellableDownload(ctx, id)
	if err != nil {
		return err
	}
	path, err := modelPath(model.ID)
	if err != nil {
		return err
	}
	if model.DownloadState != "paused" {
		if _, err := c.json(ctx, http.MethodPost, path+"/pause_download", tiinyModelsHost, nil); err != nil {
			return fmt.Errorf("Tiiny 다운로드를 일시 정지할 수 없습니다. %w", err)
		}
	}

	// DELETE is shared with model removal. Confirm that the same download
	// is paused and still partial after asking the device to stop it.
	stopped, err := c.cancellableDownload(ctx, model.ID)
	if err != nil {
		return err
	}
	if stopped.ID != model.ID || stopped.DownloadState != "paused" {
		return errors.New("장치에서 다운로드가 멈췄는지 확인할 수 없습니다. 목록을 새로고침하세요.")
	}
	_, err = c.json(ctx, http.MethodDelete, path, tiinyModelsHost, nil)
	return err
}

func (c tiinyClient) cancellableDownload(ctx context.Context, id string) (TiinyModel, error) {
	for _, scope := range []string{"downloaded", "loaded"} {
		models, err := c.listModels(ctx, scope)
		if err != nil {
			return TiinyModel{}, err
		}
		if includesModel(models, id) {
			return TiinyModel{}, errors.New("이미 저장됐거나 로드된 모델입니다. 목록을 새로고침하세요.")
		}
	}
	downloads, err := c.listModels(ctx, "downloads")
	if err != nil {
		return TiinyModel{}, err
	}
	for _, model := range downloads {
		if !model.matches(id) || (model.Progress != nil && *model.Progress >= 100) {
			continue
		}
		switch model.DownloadState {
		case "downloading", "queued", "paused":
			return model, nil
		}
	}
	return TiinyModel{}, errors.New("취소할 수 있는 다운로드를 확인할 수 없습니다. 목록을 새로고침하세요.")
}

func includesModel(models []TiinyModel, id string) bool {
	for _, model := range models {
		if model.matches(id) {
			return true
		}
	}
	return false
}

func (m TiinyModel) matches(id string) bool {
	if m.ID == id {
		return true
	}
	for _, alias := range m.aliases {
		if alias == id {
			return true
		}
	}
	return false
}

func (s *TiinyService) ImportModel(ctx context.Context, source, description string) error {
	address, err := url.Parse(strings.TrimSpace(source))
	if err != nil || address.Scheme != "https" || address.Host != "huggingface.co" ||
		address.User != nil || len(strings.Split(strings.Trim(address.Path, "/"), "/")) < 2 {
		return errors.New("https://huggingface.co/로 시작하는 모델 저장소 URL을 입력하세요.")
	}
	if len([]rune(description)) > 3000 {
		return errors.New("모델 설명은 3,000자까지 입력할 수 있습니다.")
	}
	client, ctx, done, err := s.operation(ctx, 30*time.Minute)
	if err != nil {
		return err
	}
	defer done()
	response, err := client.request(ctx, http.MethodPost, modelsPath+"import", "", map[string]string{
		"hf_url": address.String(), "model_desc": description,
	})
	if err != nil {
		return err
	}
	defer response.Body.Close()
	return readImportResponse(response.Body, response.Header.Get("Content-Type"))
}
