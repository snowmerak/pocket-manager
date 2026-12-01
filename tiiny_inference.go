package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const chatDeltaEvent = "tiiny:chat-delta"

type TiinyMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type TiinyChatDelta struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type TiinyChatResult struct {
	Text    string `json:"text"`
	Stopped bool   `json:"stopped"`
}

type tiinyChat struct {
	id   string
	stop context.CancelFunc
}

func (s *TiinyService) Chat(ctx context.Context, id, model string, messages []TiinyMessage) (TiinyChatResult, error) {
	if id == "" || len(id) > 128 || strings.TrimSpace(model) == "" ||
		len(messages) == 0 || len(messages) > 200 || messages[len(messages)-1].Role != "user" {
		return TiinyChatResult{}, errors.New("로드된 모델을 선택하고 메시지를 입력하세요.")
	}
	size := 0
	for _, message := range messages {
		size += len(message.Content)
		if message.Role != "user" && message.Role != "assistant" || size > 1<<20 {
			return TiinyChatResult{}, errors.New("대화가 너무 길거나 메시지 형식이 올바르지 않습니다.")
		}
	}
	client, ctx, done, err := s.operation(ctx, 10*time.Minute)
	if err != nil {
		return TiinyChatResult{}, err
	}
	defer done()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	s.mu.Lock()
	if s.activeChat != nil {
		s.mu.Unlock()
		return TiinyChatResult{}, errors.New("이미 응답을 받고 있습니다.")
	}
	s.activeChat = &tiinyChat{id: id, stop: stop}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.activeChat = nil
		s.mu.Unlock()
	}()

	reply, err := client.request(ctx, http.MethodPost, "/v1/chat/completions", "", map[string]any{
		"model": model, "messages": messages, "stream": true,
	})
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return TiinyChatResult{Stopped: true}, nil
		}
		return TiinyChatResult{}, err
	}
	defer reply.Body.Close()

	var text strings.Builder
	appendText := func(delta string) {
		text.WriteString(delta)
		if s.emitChat != nil {
			s.emitChat(TiinyChatDelta{ID: id, Text: delta})
		}
	}
	err = consumeChat(reply.Body, reply.Header.Get("Content-Type"), appendText)
	result := TiinyChatResult{Text: text.String(), Stopped: errors.Is(ctx.Err(), context.Canceled)}
	if result.Stopped {
		return result, nil
	}
	return result, err
}

func (s *TiinyService) StopChat(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeChat != nil && s.activeChat.id == id {
		s.activeChat.stop()
	}
}

type chatReply struct {
	Choices []struct {
		Delta        TiinyMessage `json:"delta"`
		Message      TiinyMessage `json:"message"`
		FinishReason string       `json:"finish_reason"`
	} `json:"choices"`
}

func consumeChat(body io.Reader, contentType string, appendText func(string)) error {
	stream := strings.Contains(strings.ToLower(contentType), "text/event-stream")
	finished := false
	remaining := 2 << 20
	consume := func(data string) error {
		if data == "[DONE]" {
			finished = true
			return nil
		}
		var reply chatReply
		raw := json.RawMessage(data)
		if json.Unmarshal(raw, &reply) != nil || failedReply(asObject(raw)) {
			return errors.New("Tiiny 추론 응답을 처리할 수 없습니다.")
		}
		if len(reply.Choices) == 0 {
			return nil
		}
		choice := reply.Choices[0]
		text := choice.Delta.Content
		if text == "" {
			text = choice.Message.Content
		}
		if len(text) > remaining {
			return errors.New("추론 응답이 최대 길이를 초과했습니다.")
		}
		if text != "" {
			remaining -= len(text)
			appendText(text)
		}
		finished = finished || choice.FinishReason != "" || !stream
		return nil
	}
	if !stream {
		raw, err := io.ReadAll(io.LimitReader(body, 4<<20))
		if err != nil {
			return errors.New("Tiiny 추론 응답을 읽을 수 없습니다.")
		}
		if err := consume(string(raw)); err != nil {
			return err
		}
	} else {
		if err := readSSE(body, func(kind, data string) (bool, error) {
			if kind == "error" {
				return false, errors.New("Tiiny가 추론 실패를 보고했습니다.")
			}
			err := consume(data)
			return data == "[DONE]", err
		}); err != nil {
			return err
		}
	}
	if !finished {
		return errors.New("추론 응답이 완료되기 전에 연결이 끊겼습니다.")
	}
	return nil
}

func readSSE(body io.Reader, handle func(kind, data string) (bool, error)) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 8192), 2<<20)
	var data strings.Builder
	var kind string
	flush := func() (bool, error) {
		if data.Len() == 0 {
			kind = ""
			return false, nil
		}
		finish, err := handle(kind, strings.TrimSpace(data.String()))
		data.Reset()
		kind = ""
		return finish, err
	}
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
			if finish, err := flush(); finish || err != nil {
				return err
			}
		case strings.HasPrefix(line, "event:"):
			kind = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			if data.Len()+len(line) > 2<<20 {
				return errors.New("Tiiny 이벤트가 최대 길이를 초과했습니다.")
			}
			data.WriteString(strings.TrimPrefix(line[5:], " "))
			data.WriteByte('\n')
		}
	}
	if scanner.Err() != nil {
		return errors.New("Tiiny 이벤트 스트림을 끝까지 읽을 수 없습니다.")
	}
	_, err := flush()
	return err
}

func readImportResponse(body io.Reader, contentType string) error {
	if strings.Contains(strings.ToLower(contentType), "text/event-stream") {
		return readSSE(body, func(kind, data string) (bool, error) {
			return data == "[DONE]", importEventError(kind, []byte(data))
		})
	}
	decoder := json.NewDecoder(io.LimitReader(body, maxTiinyJSON))
	for {
		var data json.RawMessage
		if err := decoder.Decode(&data); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return errors.New("모델 가져오기 응답 형식을 확인할 수 없습니다.")
		}
		if err := importEventError("", data); err != nil {
			return err
		}
	}
}

func importEventError(kind string, data json.RawMessage) error {
	object := asObject(data)
	switch {
	case kind == "error", failedReply(object):
		return errors.New("Tiiny가 모델 가져오기에 실패했습니다.")
	}
	switch strings.ToLower(firstText(object, "status", "state")) {
	case "error", "failed":
		return errors.New("Tiiny가 모델 가져오기에 실패했습니다.")
	}
	return nil
}

type TiinyOCRBox struct {
	Bounds []float64 `json:"bounds"`
	Label  string    `json:"label"`
	Score  *float64  `json:"score"`
}

type TiinyOCRResult struct {
	Text   string        `json:"text"`
	Boxes  []TiinyOCRBox `json:"boxes"`
	Width  int           `json:"width"`
	Height int           `json:"height"`
}

func (s *TiinyService) OCR(ctx context.Context, model, image string, layout bool) (TiinyOCRResult, error) {
	if strings.TrimSpace(model) == "" {
		return TiinyOCRResult{}, errors.New("로드된 OCR 모델을 선택하세요.")
	}
	prefix, content, ok := strings.Cut(image, ",")
	if !ok || !strings.HasSuffix(prefix, ";base64") ||
		!strings.Contains("|data:image/png;base64|data:image/jpeg;base64|data:image/webp;base64|", "|"+prefix+"|") ||
		content == "" || len(content) > base64.StdEncoding.EncodedLen(12<<20) {
		return TiinyOCRResult{}, errors.New("12MB 이하의 PNG, JPEG 또는 WebP 이미지를 선택하세요.")
	}
	client, ctx, done, err := s.operation(ctx, 2*time.Minute)
	if err != nil {
		return TiinyOCRResult{}, err
	}
	defer done()
	path := "/v1/ocr"
	input := image
	if layout {
		path += "/layout"
		input = content
	}
	// Text OCR treats the leading slash in bare JPEG Base64 as a local path.
	raw, err := client.json(ctx, http.MethodPost, path+"?model="+url.QueryEscape(model), "", map[string]string{
		"input": input, "response_format": "json",
	})
	if err != nil {
		return TiinyOCRResult{}, err
	}
	return parseOCR(raw, layout)
}

func parseOCR(raw json.RawMessage, layout bool) (TiinyOCRResult, error) {
	rows, err := objectList(raw, "data", "result")
	if err != nil || len(rows) == 0 {
		return TiinyOCRResult{}, errors.New("Tiiny OCR 결과를 확인할 수 없습니다.")
	}
	page := rows[0]
	result := TiinyOCRResult{Text: firstText(page, "text"), Boxes: []TiinyOCRBox{}}
	var shape []int
	if json.Unmarshal(page["input_img_shape"], &shape) == nil && len(shape) >= 2 {
		result.Height, result.Width = shape[0], shape[1]
	}
	key := "lines"
	if layout {
		key = "boxes"
	}
	var boxes []tiinyObject
	_ = json.Unmarshal(page[key], &boxes)
	for _, box := range boxes {
		var bounds []float64
		for _, key := range []string{"box", "coordinate"} {
			if json.Unmarshal(box[key], &bounds) == nil && len(bounds) == 4 {
				break
			}
		}
		if len(bounds) != 4 || bounds[0] >= bounds[2] || bounds[1] >= bounds[3] {
			continue
		}
		result.Boxes = append(result.Boxes, TiinyOCRBox{
			Bounds: bounds, Label: firstText(box, "text", "label", "type"),
			Score: firstNumber(box, "score", "confidence"),
		})
	}
	return result, nil
}
