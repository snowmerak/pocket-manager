package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

type TiinyDecisionQuestion struct {
	Type         string   `json:"type"`
	Instructions string   `json:"instructions"`
	Criteria     []string `json:"criteria"`
}

type TiinyDecisionRequest struct {
	Model     string                           `json:"model"`
	State     string                           `json:"state"`
	Questions map[string]TiinyDecisionQuestion `json:"questions"`
}

type TiinyDecisionAnswer struct {
	Type          string             `json:"type"`
	Choice        string             `json:"choice,omitempty"`
	Score         *float64           `json:"score,omitempty"`
	Noul          *float64           `json:"noul,omitempty"`
	Legend        map[string]string  `json:"legend,omitempty"`
	Probabilities map[string]float64 `json:"probabilities,omitempty"`
	Confidence    *float64           `json:"confidence,omitempty"`
}

type TiinyDecisionResult struct {
	Answers map[string]TiinyDecisionAnswer `json:"answers"`
}

func (s *TiinyService) Decide(ctx context.Context, request TiinyDecisionRequest) (TiinyDecisionResult, error) {
	var result TiinyDecisionResult
	if strings.TrimSpace(request.Model) == "" || strings.TrimSpace(request.State) == "" || len(request.Questions) == 0 {
		return result, errors.New("모델, 판단할 내용, 질문을 입력하세요.")
	}
	type question struct {
		Type         string `json:"type"`
		Instructions string `json:"instructions"`
		Criteria     any    `json:"criteria,omitempty"`
	}
	questions := make(map[string]question, len(request.Questions))
	for id, input := range request.Questions {
		instructions := strings.TrimSpace(input.Instructions)
		if strings.TrimSpace(id) == "" || instructions == "" {
			return result, errors.New("모든 질문에 판단 기준을 입력하세요.")
		}
		entry := question{Type: input.Type, Instructions: instructions}
		switch input.Type {
		case "choice", "score":
			options := make(map[string]*string, len(input.Criteria))
			labels := make([]string, 0, len(input.Criteria))
			for _, label := range input.Criteria {
				label = strings.TrimSpace(label)
				if _, exists := options[label]; label == "" || exists {
					return result, errors.New("선택지와 점수 단계는 서로 다른 내용으로 입력하세요.")
				}
				options[label] = nil
				labels = append(labels, label)
			}
			if len(labels) < 2 || input.Type == "score" && len(labels) > 10 {
				return result, errors.New("선택지는 2개 이상, 점수 단계는 2~10개를 입력하세요.")
			}
			if input.Type == "choice" {
				entry.Criteria = options
			} else {
				entry.Criteria = labels
			}
		case "noul":
		default:
			return result, errors.New("지원하는 질문 유형을 선택하세요.")
		}
		questions[id] = entry
	}
	client, ctx, done, err := s.operation(ctx, 4*time.Minute+10*time.Second)
	if err != nil {
		return result, err
	}
	defer done()
	payload := map[string]any{"model": request.Model, "state": request.State, "questions": questions}
	raw, err := client.json(ctx, http.MethodPost, "/v1/systemone", "", payload)
	if err != nil {
		return result, err
	}
	if json.Unmarshal(raw, &result) != nil || len(result.Answers) == 0 {
		return result, errors.New("Tiiny 판단 결과를 읽을 수 없습니다.")
	}
	return result, nil
}

type TiinyEmbedding struct {
	Index     int       `json:"index"`
	Embedding []float64 `json:"embedding"`
}

type TiinyEmbeddingResult struct {
	Data        []TiinyEmbedding `json:"data"`
	TotalTokens int              `json:"totalTokens"`
}

func (s *TiinyService) Embed(ctx context.Context, model string, input []string) (TiinyEmbeddingResult, error) {
	var result TiinyEmbeddingResult
	if strings.TrimSpace(model) == "" || len(input) == 0 {
		return result, errors.New("모델과 임베딩할 텍스트를 입력하세요.")
	}
	for _, item := range input {
		if strings.TrimSpace(item) == "" {
			return result, errors.New("임베딩할 텍스트를 입력하세요.")
		}
	}
	client, ctx, done, err := s.operation(ctx, 2*time.Minute)
	if err != nil {
		return result, err
	}
	defer done()
	payload := map[string]any{"model": model, "input": input, "encoding_format": "float"}
	raw, err := client.json(ctx, http.MethodPost, "/v1/embeddings", "", payload)
	if err != nil {
		return result, err
	}
	var response struct {
		Data  []TiinyEmbedding `json:"data"`
		Usage struct {
			TotalTokens int `json:"total_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(raw, &response) != nil || len(response.Data) != len(input) {
		return result, errors.New("Tiiny 임베딩 결과를 읽을 수 없습니다.")
	}
	vectors := make([]TiinyEmbedding, len(response.Data))
	for _, item := range response.Data {
		if len(item.Embedding) == 0 {
			return result, errors.New("Tiiny가 빈 임베딩을 반환했습니다.")
		}
		if item.Index < 0 || item.Index >= len(vectors) || vectors[item.Index].Embedding != nil {
			return result, errors.New("Tiiny 임베딩의 입력 순서를 확인할 수 없습니다.")
		}
		vectors[item.Index] = item
	}
	return TiinyEmbeddingResult{Data: vectors, TotalTokens: response.Usage.TotalTokens}, nil
}

const maxAudioUploadBytes = 12 << 20
const maxGeneratedAudioBytes = 24 << 20

type TiinySpeechOptions struct {
	Speakers  []string `json:"speakers"`
	Languages []string `json:"languages"`
}

func (s *TiinyService) SpeechOptions(ctx context.Context, model string) (TiinySpeechOptions, error) {
	var options TiinySpeechOptions
	if strings.TrimSpace(model) == "" {
		return options, errors.New("로드된 TTS 모델을 선택하세요.")
	}
	client, ctx, done, err := s.operation(ctx, 12*time.Second)
	if err != nil {
		return options, err
	}
	defer done()
	raw, err := client.json(ctx, http.MethodGet, "/v1/capabilities?model="+url.QueryEscape(model), "", nil)
	if err != nil {
		return options, err
	}
	fields := payloadObject(raw)
	if fields == nil {
		return options, errors.New("Tiiny TTS 모델의 음성 옵션을 읽을 수 없습니다.")
	}
	_ = json.Unmarshal(fields["supported_speakers"], &options.Speakers)
	_ = json.Unmarshal(fields["supported_languages"], &options.Languages)
	return options, nil
}

type TiinySpeechRequest struct {
	Model    string `json:"model"`
	Text     string `json:"text"`
	Voice    string `json:"voice"`
	Language string `json:"language"`
	Instruct string `json:"instruct"`
}

func (s *TiinyService) SynthesizeSpeech(ctx context.Context, request TiinySpeechRequest) (string, error) {
	model, text := strings.TrimSpace(request.Model), strings.TrimSpace(request.Text)
	if model == "" || text == "" {
		return "", errors.New("로드된 TTS 모델을 선택하고 읽을 문장을 입력하세요.")
	}
	payload := map[string]string{"model": model, "input": text}
	for name, input := range map[string]string{"voice": request.Voice, "language": request.Language, "instruct": request.Instruct} {
		if value := strings.TrimSpace(input); value != "" {
			payload[name] = value
		}
	}
	return s.generateSpeechWAV(ctx, speechMediaPath, payload)
}

type TiinyVoiceCloneRequest struct {
	Model         string `json:"model"`
	Text          string `json:"text"`
	Language      string `json:"language"`
	Reference     string `json:"reference"`
	ReferenceText string `json:"referenceText"`
}

func (s *TiinyService) CloneVoice(ctx context.Context, request TiinyVoiceCloneRequest) (string, error) {
	text := strings.TrimSpace(request.Text)
	referenceText := strings.TrimSpace(request.ReferenceText)
	if strings.TrimSpace(request.Model) == "" || text == "" || referenceText == "" {
		return "", errors.New("모델, 생성할 문장, 참조 음성의 대본을 입력하세요.")
	}
	audio, err := decodeAudioUpload(request.Reference)
	if err != nil {
		return "", err
	}
	if !isWAV(audio) {
		return "", errors.New("참조 음성을 WAV 파일로 선택하세요.")
	}
	payload := map[string]string{
		"model": request.Model, "input": text, "ref_text": referenceText,
		"ref_audio": base64.StdEncoding.EncodeToString(audio),
	}
	if language := strings.TrimSpace(request.Language); language != "" {
		payload["language"] = language
	}
	return s.generateSpeechWAV(ctx, audioMediaPath, payload)
}

func (s *TiinyService) generateSpeechWAV(ctx context.Context, mediaPath string, payload map[string]string) (string, error) {
	session, ctx, done, err := s.sessionOperation(ctx, 4*time.Minute)
	if err != nil {
		return "", err
	}
	defer done()
	payload["response_format"] = "wav"
	response, err := session.client.request(ctx, http.MethodPost, "/v1/audio/speech", "", payload)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	wav, err := io.ReadAll(io.LimitReader(response.Body, maxGeneratedAudioBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("생성된 음성을 읽을 수 없습니다.")
	}
	if len(wav) > maxGeneratedAudioBytes || !isWAV(wav) {
		return "", errors.New("Tiiny가 재생할 수 있는 24MB 이하의 WAV 음성을 반환하지 않았습니다.")
	}
	return s.cacheGeneratedMedia(session, mediaPath, wav)
}

type TiinyASRRequest struct {
	Model    string `json:"model"`
	Filename string `json:"filename"`
	Audio    string `json:"audio"`
}

func (s *TiinyService) Transcribe(ctx context.Context, request TiinyASRRequest) (string, error) {
	if strings.TrimSpace(request.Model) == "" {
		return "", errors.New("로드된 모델을 선택하세요.")
	}
	audio, err := decodeAudioUpload(request.Audio)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(request.Filename))
	switch ext {
	case ".wav", ".flac", ".mp3", ".m4a", ".mp4", ".ogg", ".webm", ".mpeg", ".mpga":
	default:
		return "", errors.New("지원하는 오디오 파일을 선택하세요.")
	}
	if ext == ".wav" && !isWAV(audio) {
		return "", errors.New("WAV 파일 형식을 확인하세요.")
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	err = form.WriteField("model", request.Model)
	if err == nil {
		err = form.WriteField("response_format", "json")
	}
	if err == nil {
		var file io.Writer
		file, err = form.CreateFormFile("file", "audio"+ext)
		if err == nil {
			_, err = file.Write(audio)
		}
	}
	if err != nil || form.Close() != nil {
		return "", errors.New("음성 인식 요청을 구성할 수 없습니다.")
	}
	client, ctx, done, err := s.operation(ctx, 4*time.Minute)
	if err != nil {
		return "", err
	}
	defer done()
	raw, err := client.json(ctx, http.MethodPost, "/v1/audio/transcriptions", "", tiinyMultipart{body: &body, contentType: form.FormDataContentType()})
	if err != nil {
		return "", err
	}
	var result struct {
		Text *string `json:"text"`
	}
	if json.Unmarshal(raw, &result) != nil || result.Text == nil {
		return "", errors.New("Tiiny 음성 인식 결과를 읽을 수 없습니다.")
	}
	return *result.Text, nil
}

func decodeAudioUpload(dataURL string) ([]byte, error) {
	header, data, ok := strings.Cut(dataURL, ",")
	if !ok || !strings.HasPrefix(header, "data:") || !strings.HasSuffix(header, ";base64") {
		return nil, errors.New("오디오 파일을 선택하세요.")
	}
	if len(data) > base64.StdEncoding.EncodedLen(maxAudioUploadBytes) {
		return nil, errors.New("12MB 이하의 오디오 파일을 선택하세요.")
	}
	audio, err := base64.StdEncoding.DecodeString(data)
	if err != nil || len(audio) == 0 || len(audio) > maxAudioUploadBytes {
		return nil, errors.New("12MB 이하의 유효한 오디오 파일을 선택하세요.")
	}
	return audio, nil
}

func isWAV(data []byte) bool {
	return len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE"
}
