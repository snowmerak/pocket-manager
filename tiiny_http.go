package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	tiinyAuthHost   = "auth.api.tiiny.local"
	tiinyModelsHost = "p8800.api.tiiny"
	modelsPath      = "/api/v1/models/"
	maxTiinyJSON    = 24 << 20
)

var (
	errTiinyNotFound    = errors.New("장치에서 요청한 모델 또는 API를 찾을 수 없습니다 (HTTP 404).")
	deviceHostnameLabel = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
)

type tiinyClient struct {
	base url.URL
	key  string
	http *http.Client
}

type tiinyMultipart struct {
	body          io.Reader
	contentType   string
	contentLength int64
}

func newTiinyHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = (&net.Dialer{Timeout: 4 * time.Second}).DialContext
	// The device API uses local HTTP. Never forward local credentials through
	// environment proxies or follow a redirect to another origin.
	return &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func deviceAddress(value string) (string, error) {
	value = strings.TrimSpace(value)
	if address, ok := deviceIP(value); ok {
		return address, nil
	}
	if isDeviceHostname(value) {
		return strings.ToLower(value), nil
	}
	return "", errors.New("장치의 IP 주소 또는 호스트 이름을 입력하세요.")
}

func isDeviceHostname(value string) bool {
	name := strings.TrimSuffix(value, ".")
	if len(name) > 253 || !strings.ContainsAny(name, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if !deviceHostnameLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func deviceIP(value string) (string, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(strings.Trim(strings.TrimSpace(value), "[]")))
	if err != nil {
		return "", false
	}
	addr = addr.Unmap()
	if addr.IsUnspecified() || addr.IsMulticast() || addr.String() == "255.255.255.255" {
		return "", false
	}
	return addr.String(), true
}

func (c tiinyClient) request(ctx context.Context, method, path, host string, payload any) (*http.Response, error) {
	return c.requestWithHeaders(ctx, method, path, host, payload, nil)
}

func (c tiinyClient) requestWithHeaders(ctx context.Context, method, path, host string, payload any, headers http.Header) (*http.Response, error) {
	relative, err := url.Parse(path)
	if err != nil {
		return nil, errors.New("Tiiny 요청 주소를 만들 수 없습니다.")
	}
	var body io.Reader
	var contentType string
	var contentLength int64
	switch value := payload.(type) {
	case nil:
	case tiinyMultipart:
		body = value.body
		contentType = value.contentType
		contentLength = value.contentLength
	default:
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, errors.New("Tiiny 요청을 구성할 수 없습니다.")
		}
		body = bytes.NewReader(data)
		contentType = "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base.ResolveReference(relative).String(), body)
	if err != nil {
		return nil, errors.New("Tiiny 요청을 구성할 수 없습니다.")
	}
	if host != "" {
		req.Host = host
	}
	for name, values := range headers {
		req.Header[name] = values
	}
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if contentLength > 0 {
		req.ContentLength = contentLength
	}
	response, err := c.http.Do(req)
	if err != nil {
		var dnsError *net.DNSError
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case isTimeout(err):
			return nil, errors.New("Tiiny 응답 시간이 초과됐습니다.")
		case errors.As(err, &dnsError) && dnsError.IsNotFound:
			return nil, errors.New("장치 이름을 찾을 수 없습니다. 이름과 DNS 설정을 확인하세요.")
		default:
			return nil, errors.New("Tiiny에 연결할 수 없습니다. 주소와 USB-C 또는 네트워크 연결을 확인하세요.")
		}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		response.Body.Close()
		switch response.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return nil, errors.New("Tiiny 인증에 실패했습니다. API 키 또는 로그인 정보를 확인하세요.")
		case http.StatusNotFound:
			return nil, errTiinyNotFound
		case http.StatusTooManyRequests:
			return nil, errors.New("Tiiny가 사용 중입니다. 잠시 뒤 다시 시도하세요 (HTTP 429).")
		default:
			return nil, fmt.Errorf("Tiiny가 요청을 처리하지 못했습니다 (HTTP %d).", response.StatusCode)
		}
	}
	return response, nil
}

func isTimeout(err error) bool {
	var networkError net.Error
	return errors.As(err, &networkError) && networkError.Timeout()
}

type tiinyObject = map[string]json.RawMessage

func (c tiinyClient) json(ctx context.Context, method, path, host string, payload any) (json.RawMessage, error) {
	return c.jsonWithHeaders(ctx, method, path, host, payload, nil)
}

func (c tiinyClient) jsonWithHeaders(ctx context.Context, method, path, host string, payload any, headers http.Header) (json.RawMessage, error) {
	content, err := c.readJSONWithHeaders(ctx, method, path, host, payload, headers)
	if err != nil {
		return nil, err
	}
	if failedReply(asObject(content)) {
		return nil, errors.New("Tiiny가 요청 실패를 보고했습니다.")
	}
	return content, nil
}

func (c tiinyClient) readJSON(ctx context.Context, method, path, host string, payload any) (json.RawMessage, error) {
	return c.readJSONWithHeaders(ctx, method, path, host, payload, nil)
}

func (c tiinyClient) readJSONWithHeaders(ctx context.Context, method, path, host string, payload any, headers http.Header) (json.RawMessage, error) {
	response, err := c.requestWithHeaders(ctx, method, path, host, payload, headers)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, maxTiinyJSON+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("Tiiny 응답을 읽을 수 없습니다.")
	}
	content = bytes.TrimSpace(content)
	if len(content) > maxTiinyJSON || len(content) > 0 && !json.Valid(content) {
		return nil, errors.New("Tiiny의 JSON 응답 형식을 확인할 수 없습니다.")
	}
	return content, nil
}

func failedReply(root tiinyObject) bool {
	if string(root["success"]) == "false" {
		return true
	}
	failure := string(root["error"])
	if failure != "" && failure != "null" && failure != "false" && failure != `""` {
		return true
	}
	var code int
	return json.Unmarshal(root["code"], &code) == nil && (code < 0 || code >= 400)
}

func asObject(raw json.RawMessage) tiinyObject {
	var object tiinyObject
	_ = json.Unmarshal(raw, &object)
	return object
}

func asText(value json.RawMessage) string {
	var text string
	_ = json.Unmarshal(value, &text)
	return strings.TrimSpace(text)
}

func firstText(object tiinyObject, keys ...string) string {
	for _, key := range keys {
		if s := asText(object[key]); s != "" {
			return s
		}
	}
	return ""
}

func payloadObject(raw json.RawMessage) tiinyObject {
	root := asObject(raw)
	for _, key := range []string{"data", "result"} {
		if inner := asObject(root[key]); inner != nil {
			return inner
		}
	}
	return root
}

func objectList(raw json.RawMessage, keys ...string) ([]tiinyObject, error) {
	var rows []tiinyObject
	if len(raw) > 0 && raw[0] == '[' && json.Unmarshal(raw, &rows) == nil {
		return rows, nil
	}
	root := asObject(raw)
	for _, key := range keys {
		nested := bytes.TrimSpace(root[key])
		if len(nested) > 0 && nested[0] == '[' && json.Unmarshal(nested, &rows) == nil {
			return rows, nil
		}
	}
	for _, wrapper := range []string{"data", "result"} {
		if _, exists := root[wrapper]; exists && asObject(root[wrapper]) != nil {
			return objectList(root[wrapper], keys...)
		}
	}
	return nil, errors.New("Tiiny 목록 응답의 형식을 확인할 수 없습니다.")
}
