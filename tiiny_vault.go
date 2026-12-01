package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const tiinyVaultHost = "kb.tiiny.local"
const vaultPageSize = 50
const maxVaultUpload = 200 << 20

type TiinyVaultFile struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Bytes *int64 `json:"bytes"`
	Index string `json:"index"`
}

type TiinyVaultPage struct {
	Files  []TiinyVaultFile `json:"files"`
	Offset int              `json:"offset"`
	Limit  int              `json:"limit"`
	Total  int              `json:"total"`
}

type TiinyVaultMatch struct {
	Name      string `json:"name"`
	Text      string `json:"text"`
	Timestamp string `json:"timestamp"`
}

func (s *TiinyService) VaultFiles(ctx context.Context, offset int) (TiinyVaultPage, error) {
	if offset < 0 {
		return TiinyVaultPage{}, errors.New("올바른 Vault 페이지를 선택하세요.")
	}
	client, ctx, done, err := s.operation(ctx, 8*time.Second)
	if err != nil {
		return TiinyVaultPage{}, err
	}
	defer done()
	raw, err := client.json(ctx, http.MethodGet, fmt.Sprintf("/kb/sources/files?limit=%d&offset=%d", vaultPageSize, offset), tiinyVaultHost, nil)
	if err != nil {
		return TiinyVaultPage{}, err
	}
	return decodeVaultPage(raw, offset)
}

func decodeVaultPage(raw json.RawMessage, offset int) (TiinyVaultPage, error) {
	var payload struct {
		Items []tiinyObject `json:"items"`
		Total *int          `json:"total"`
	}
	if json.Unmarshal(raw, &payload) != nil || payload.Items == nil || payload.Total == nil || *payload.Total < 0 {
		return TiinyVaultPage{}, errors.New("Vault 파일 목록의 응답 형식을 확인할 수 없습니다.")
	}
	files := make([]TiinyVaultFile, 0, len(payload.Items))
	for _, row := range payload.Items {
		id := firstText(row, "source_id", "id")
		name := firstText(row, "filename", "name")
		if !validVaultID(id) || name == "" {
			return TiinyVaultPage{}, errors.New("Vault 파일의 이름 또는 ID를 읽을 수 없습니다.")
		}
		var size *int64
		for _, key := range []string{"size_bytes", "file_size_bytes", "size"} {
			if size = storageBytes(row[key]); size != nil {
				break
			}
		}
		files = append(files, TiinyVaultFile{ID: id, Name: name, Bytes: size, Index: vaultIndexState(row)})
	}
	return TiinyVaultPage{Files: files, Offset: offset, Limit: vaultPageSize, Total: *payload.Total}, nil
}

func vaultIndexState(row tiinyObject) string {
	if string(row["ocr_pending"]) == "true" {
		return "processing"
	}
	switch state := firstText(row, "vectorize_status", "index_status", "index_state"); state {
	case "queued", "processing", "failed", "indexed", "unvectorized":
		return state
	}
	for _, key := range []string{"is_indexed", "vectorized", "finalized"} {
		switch string(row[key]) {
		case "true":
			return "indexed"
		case "false":
			return "unvectorized"
		}
	}
	return "unknown"
}

func (s *TiinyService) QueryVault(ctx context.Context, question string) ([]TiinyVaultMatch, error) {
	question = strings.TrimSpace(question)
	if question == "" || len([]rune(question)) > 2000 {
		return nil, errors.New("검색어를 1~2,000자 사이로 입력하세요.")
	}
	client, ctx, done, err := s.operation(ctx, 90*time.Second)
	if err != nil {
		return nil, err
	}
	defer done()
	return client.queryVault(ctx, question)
}

func (c tiinyClient) queryVault(ctx context.Context, question string) ([]TiinyVaultMatch, error) {
	raw, err := c.json(ctx, http.MethodPost, "/kb/retrieve", tiinyVaultHost, map[string]any{"question": question, "fast_mode": true})
	if err != nil {
		return nil, err
	}
	var payload struct {
		Results []tiinyObject `json:"results"`
	}
	if json.Unmarshal(raw, &payload) != nil || payload.Results == nil {
		return nil, errors.New("Vault 검색 결과의 응답 형식을 확인할 수 없습니다.")
	}
	matches := make([]TiinyVaultMatch, 0, len(payload.Results))
	for _, item := range payload.Results {
		text := firstText(item, "lossless_restatement", "text", "content")
		if text != "" {
			matches = append(matches, TiinyVaultMatch{
				Name: firstText(item, "filename", "source_filename"), Text: text, Timestamp: firstText(item, "timestamp"),
			})
		}
	}
	if len(payload.Results) != 0 && len(matches) == 0 {
		return nil, errors.New("Vault 검색 결과에서 본문을 읽을 수 없습니다.")
	}
	return matches, nil
}

func (s *TiinyService) IndexVaultFile(ctx context.Context, id string) error {
	return s.changeVaultFile(ctx, http.MethodPost, "/kb/finalize", id, map[string]string{"source_id": id}, 8*time.Minute)
}

func (s *TiinyService) RenameVaultFile(ctx context.Context, id, name string) error {
	name = strings.TrimSpace(name)
	if !validVaultFilename(name) {
		return errors.New("올바른 파일 이름을 입력하세요.")
	}
	return s.changeVaultFile(ctx, http.MethodPatch, "/kb/sources/"+url.PathEscape(id), id, map[string]string{"filename": name}, 15*time.Second)
}

func (s *TiinyService) DeleteVaultFile(ctx context.Context, id string) error {
	return s.changeVaultFile(ctx, http.MethodPost, "/kb/delete-memory", id, map[string]string{"source_id": id}, 45*time.Second)
}

func (s *TiinyService) changeVaultFile(ctx context.Context, method, path, id string, body any, timeout time.Duration) error {
	if !validVaultID(id) {
		return errors.New("올바른 Vault 파일을 선택하세요.")
	}
	client, ctx, done, err := s.operation(ctx, timeout)
	if err != nil {
		return err
	}
	defer done()
	_, err = client.json(ctx, method, path, tiinyVaultHost, body)
	return err
}

func (s *TiinyService) UploadVaultFile(ctx context.Context, title string) (bool, error) {
	client, ctx, done, err := s.operation(ctx, 15*time.Minute)
	if err != nil {
		return false, err
	}
	defer done()
	if s.window == nil || application.Get() == nil {
		return false, errors.New("Pocket Manager 창에서 파일을 선택하세요.")
	}
	path, err := application.Get().Dialog.OpenFile().SetTitle(title).
		AttachToWindow(s.window).CanChooseFiles(true).PromptForSingleSelection()
	if err != nil || path == "" {
		return false, vaultDialogError(err)
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := client.uploadVaultFile(ctx, path); err != nil {
		return false, err
	}
	return true, nil
}

func (c tiinyClient) uploadVaultFile(ctx context.Context, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return errors.New("선택한 파일을 열 수 없습니다.")
	}
	defer file.Close()
	info, err := file.Stat()
	name := filepath.Base(path)
	if err != nil || !info.Mode().IsRegular() || !validVaultFilename(name) {
		return errors.New("올바른 파일을 선택하세요.")
	}
	if info.Size() > maxVaultUpload {
		return errors.New("Vault에 올릴 수 있는 파일 크기는 최대 200 MiB입니다.")
	}
	var envelope bytes.Buffer
	form := multipart.NewWriter(&envelope)
	if _, err := form.CreateFormFile("file", name); err != nil {
		return errors.New("Vault 업로드 요청을 구성할 수 없습니다.")
	}
	startOfTrailer := envelope.Len()
	if form.Close() != nil {
		return errors.New("Vault 업로드 요청을 구성할 수 없습니다.")
	}
	body := io.MultiReader(bytes.NewReader(envelope.Bytes()[:startOfTrailer]), io.LimitReader(file, info.Size()), bytes.NewReader(envelope.Bytes()[startOfTrailer:]))
	raw, err := c.json(ctx, http.MethodPost, "/kb/upload", tiinyVaultHost, tiinyMultipart{
		body: body, contentType: form.FormDataContentType(), contentLength: int64(envelope.Len()) + info.Size(),
	})
	if err != nil {
		return err
	}
	if !validVaultID(firstText(payloadObject(raw), "source_id")) {
		return errors.New("업로드된 Vault 파일을 확인할 수 없습니다. 파일 목록을 새로고침하세요.")
	}
	return nil
}

func (s *TiinyService) DownloadVaultFile(ctx context.Context, id, name, title string) (bool, error) {
	if !validVaultID(id) {
		return false, errors.New("올바른 Vault 파일을 선택하세요.")
	}
	client, ctx, done, err := s.operation(ctx, 15*time.Minute)
	if err != nil {
		return false, err
	}
	defer done()
	if s.window == nil || application.Get() == nil {
		return false, errors.New("Pocket Manager 창에서 저장 위치를 선택하세요.")
	}
	name = strings.TrimRight(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name), " .")
	if !validVaultFilename(name) || !filepath.IsLocal(name) {
		name = "vault-file"
	}
	path, err := application.Get().Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title: title, Filename: name, Window: s.window, CanCreateDirectories: true, AllowOtherFileTypes: true,
	}).PromptForSingleSelection()
	if err != nil || path == "" {
		return false, vaultDialogError(err)
	}
	if err := client.downloadVaultFile(ctx, id, path); err != nil {
		return false, err
	}
	return true, nil
}

func (c tiinyClient) downloadVaultFile(ctx context.Context, id, path string) error {
	resp, err := c.request(ctx, http.MethodGet, "/kb/files/"+url.PathEscape(id), tiinyVaultHost, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	file, err := os.CreateTemp(filepath.Dir(path), ".pocket-vault-*")
	if err != nil {
		return errors.New("선택한 폴더에 파일을 만들 수 없습니다.")
	}
	defer os.Remove(file.Name())
	_, copyErr := io.Copy(file, resp.Body)
	closeErr := file.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	if copyErr != nil || closeErr != nil || os.Rename(file.Name(), path) != nil {
		return errors.New("Vault 파일 저장을 완료하지 못했습니다.")
	}
	return nil
}

func vaultDialogError(err error) error {
	// The Windows file dialog cancellation sentinel is internal to Wails.
	if err == nil || err.Error() == "cancelled by user" {
		return nil
	}
	return errors.New("파일 선택 창을 열 수 없습니다.")
}

func validVaultID(id string) bool {
	return len(id) > 0 && len(id) <= 512 && id != "." && id != ".." &&
		!strings.ContainsAny(id, `/\`) && strings.IndexFunc(id, unicode.IsControl) == -1
}

func validVaultFilename(name string) bool {
	return len(name) > 0 && len(name) <= 255 && name != "." && name != ".." &&
		!strings.ContainsAny(name, `/\`) && strings.IndexFunc(name, unicode.IsControl) == -1
}
