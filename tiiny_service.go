package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type TiinyConnection struct {
	Address  string `json:"address"`
	APIKey   string `json:"apiKey"`
	Password string `json:"password"`
}

type tiinySession struct {
	client          tiinyClient
	deviceID        string
	ctx             context.Context
	close           context.CancelFunc
	generated       map[string]*generatedMedia
	apiKeyAvailable bool
}

type TiinyService struct {
	http         *http.Client
	window       application.Window
	connection   sync.Mutex
	modelChanges sync.Mutex
	mu           sync.Mutex
	session      *tiinySession
	activeChat   *tiinyChat
	emitChat     func(TiinyChatDelta)
}

func (s *TiinyService) Connect(ctx context.Context, input TiinyConnection) (TiinyDevice, error) {
	s.connection.Lock()
	defer s.connection.Unlock()

	address, err := deviceAddress(input.Address)
	if err != nil {
		return TiinyDevice{}, err
	}
	key := strings.TrimSpace(input.APIKey)
	if (key == "") == (input.Password == "") {
		return TiinyDevice{}, errors.New("API 키 또는 장치 비밀번호 중 하나를 입력하세요.")
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	device, err := s.readDevice(ctx, address)
	if err != nil {
		return TiinyDevice{}, err
	}

	client := tiinyClient{
		base: url.URL{Scheme: "http", Host: net.JoinHostPort(address, "80")},
		http: s.http,
		key:  key,
	}
	if key == "" {
		// Use the Authentication Reference endpoint for a single attempt.
		// A failed login must not trigger another password attempt.
		reply, err := client.json(ctx, http.MethodPost, "/api/v1/account/auth", tiinyAuthHost, map[string]string{"password": input.Password})
		if err != nil {
			return TiinyDevice{}, err
		}
		login := payloadObject(reply)
		client.key = firstText(login, "auth_key", "api_key")
		device.APIKeyAvailable = client.key != ""
		if client.key == "" {
			client.key = firstText(login, "auth_token", "token")
		}
		if client.key == "" {
			return TiinyDevice{}, errors.New("로그인 응답에서 인증 키를 찾을 수 없습니다. TiinyOS의 API 키로 연결하세요.")
		}
	}
	if _, err := client.listModels(ctx, "downloaded"); err != nil {
		return TiinyDevice{}, err
	}
	if device.Version == "" {
		device.Version = client.serviceVersion(ctx)
	}

	sessionContext, closeSession := context.WithCancel(context.Background())
	s.mu.Lock()
	if s.session != nil {
		s.session.close()
	}
	s.session = &tiinySession{client: client, deviceID: device.ID, ctx: sessionContext, close: closeSession, apiKeyAvailable: device.APIKeyAvailable}
	s.mu.Unlock()
	return device, nil
}

func (s *TiinyService) RevealAPIKey() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session == nil {
		return "", errors.New("먼저 Tiiny 장치를 연결하세요.")
	}
	if !s.session.apiKeyAvailable {
		return "", errors.New("API 키를 발급받은 비밀번호 로그인 세션에서 키를 볼 수 있습니다.")
	}
	return s.session.client.key, nil
}

func (s *TiinyService) Disconnect() {
	s.connection.Lock()
	defer s.connection.Unlock()
	s.closeSession()
}

func (s *TiinyService) closeSession() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != nil {
		s.session.close()
		s.session = nil
	}
}

func (s *TiinyService) operation(ctx context.Context, timeout time.Duration) (tiinyClient, context.Context, func(), error) {
	session, ctx, done, err := s.sessionOperation(ctx, timeout)
	if err != nil {
		return tiinyClient{}, nil, nil, err
	}
	return session.client, ctx, done, nil
}

func (s *TiinyService) sessionOperation(ctx context.Context, timeout time.Duration) (*tiinySession, context.Context, func(), error) {
	s.mu.Lock()
	session := s.session
	s.mu.Unlock()
	if session == nil {
		return nil, nil, nil, errors.New("먼저 Tiiny 장치를 연결하세요.")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	stop := context.AfterFunc(session.ctx, cancel)
	if session.ctx.Err() != nil {
		cancel()
	}
	return session, ctx, func() { stop(); cancel() }, nil
}
