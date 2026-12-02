package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
)

const tiinyAccountPath = "/api/v1/account/"

type TiinyAccount struct {
	Username      string `json:"username"`
	Email         string `json:"email"`
	Uninitialized bool   `json:"uninitialized"`
	avatarID      json.RawMessage
	region        string
}

func (c tiinyClient) account(ctx context.Context) (TiinyAccount, error) {
	raw, err := c.json(ctx, http.MethodPost, "/api/v1/connect", tiinyAuthHost, struct{}{})
	if err != nil {
		return TiinyAccount{}, err
	}
	data := payloadObject(raw)
	user := asObject(data["user_info"])
	var uninitialized bool
	for _, field := range []string{"status", "data_state"} {
		switch strings.ToLower(firstText(data, field)) {
		case "uninitialized", "not_initialized", "not_init", "not_activated", "not_activate", "unactivated":
			uninitialized = true
		}
	}
	for _, field := range []string{"is_initialized", "is_activated"} {
		if string(data[field]) == "false" {
			uninitialized = true
		}
	}
	if user == nil && !uninitialized {
		return TiinyAccount{}, errors.New("장치 계정 상태를 확인할 수 없습니다.")
	}
	return TiinyAccount{
		Username: firstText(user, "user_name"), Email: firstText(user, "email", "mail"),
		Uninitialized: uninitialized, avatarID: user["avatar_id"], region: firstText(user, "region"),
	}, nil
}

func (c tiinyClient) accountCommand(ctx context.Context, action string, payload any) (tiinyObject, error) {
	raw, err := c.readJSON(ctx, http.MethodPost, tiinyAccountPath+action, tiinyAuthHost, payload)
	if err != nil {
		return nil, err
	}
	data := payloadObject(raw)
	for _, envelope := range []tiinyObject{asObject(raw), data} {
		code := firstNumber(envelope, "error_code")
		if action == "check_mail_sign_up_status" {
			availability := firstNumber(envelope, "error_code", "code")
			if availability != nil && *availability == 190016 {
				continue // Tiiny reports an address that is not registered yet.
			}
		}
		if failedReply(envelope) || code != nil && *code != 0 && *code != 200 {
			return nil, errors.New("Tiiny가 계정 요청을 처리하지 못했습니다. 입력과 계정 상태를 확인하세요.")
		}
	}
	return data, nil
}

func (s *TiinyService) Account(ctx context.Context) (TiinyAccount, error) {
	client, ctx, done, err := s.operation(ctx, 10*time.Second)
	if err != nil {
		return TiinyAccount{}, err
	}
	defer done()
	return client.account(ctx)
}

func (s *TiinyService) accountSetupClient(ctx context.Context, address string) (tiinyClient, TiinyAccount, error) {
	address, err := deviceAddress(address)
	if err != nil {
		return tiinyClient{}, TiinyAccount{}, err
	}
	if _, err := s.readDevice(ctx, address); err != nil {
		return tiinyClient{}, TiinyAccount{}, err
	}
	client := tiinyClient{base: url.URL{Scheme: "http", Host: net.JoinHostPort(address, "80")}, http: s.http}
	account, err := client.account(ctx)
	return client, account, err
}

func (s *TiinyService) AccountSetup(ctx context.Context, address string) (TiinyAccount, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, account, err := s.accountSetupClient(ctx, address)
	return account, err
}

func (s *TiinyService) ChangeUsername(ctx context.Context, username string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return errors.New("사용자 이름을 입력하세요.")
	}
	s.connection.Lock()
	defer s.connection.Unlock()
	client, ctx, done, err := s.operation(ctx, 15*time.Second)
	if err != nil {
		return err
	}
	defer done()
	account, err := client.account(ctx)
	if err != nil {
		return err
	}
	if len(account.avatarID) == 0 || string(account.avatarID) == "null" {
		return errors.New("장치 계정 상태를 확인할 수 없습니다.")
	}
	_, err = client.accountCommand(ctx, "set_local_account_info", map[string]any{
		"user_name": username, "avatar_id": account.avatarID, "region": account.region,
	})
	return err
}

func (s *TiinyService) ChangePassword(ctx context.Context, current, password string) error {
	if current == "" || password == "" {
		return errors.New("현재 비밀번호와 새 비밀번호를 입력하세요.")
	}
	s.connection.Lock()
	defer s.connection.Unlock()
	client, ctx, done, err := s.operation(ctx, 20*time.Second)
	if err != nil {
		return err
	}
	defer done()
	data, err := client.accountCommand(ctx, "check_main_password", map[string]string{"password": current})
	if err != nil {
		return err
	}
	token := firstText(data, "auth_token")
	if token == "" {
		return errors.New("현재 비밀번호를 확인할 수 없습니다.")
	}
	if err := client.setVerifiedPassword(ctx, token, password); err != nil {
		return err
	}
	s.closeSession()
	return nil
}

func validAccountEmail(value string) bool {
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value && !strings.ContainsAny(value, "\r\n")
}

func (s *TiinyService) SendAccountCode(ctx context.Context, address, action, email, password string) error {
	s.connection.Lock()
	defer s.connection.Unlock()
	if action == "initialize" || action == "recover" {
		ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		client, account, err := s.accountSetupClient(ctx, address)
		if err != nil {
			return err
		}
		if action == "initialize" {
			if !account.Uninitialized {
				return errors.New("초기 설정이 필요한 장치를 선택하세요.")
			}
			return client.sendAccountCode(ctx, "bind_email", email, true)
		}
		if err := account.checkRecoveryEmail(email); err != nil {
			return err
		}
		return client.sendAccountCode(ctx, "forget", email, false)
	}
	client, ctx, done, err := s.operation(ctx, 25*time.Second)
	if err != nil {
		return err
	}
	defer done()
	account, err := client.account(ctx)
	if err != nil {
		return err
	}
	switch action {
	case "bind":
		if account.Email != "" {
			return errors.New("장치에 이미 복구 이메일이 연결되어 있습니다.")
		}
		return client.sendAccountCode(ctx, "bind_email", email, true)
	case "update":
		if !validAccountEmail(email) {
			return errors.New("올바른 이메일 주소를 입력하세요.")
		}
		if account.Email == "" || strings.EqualFold(account.Email, email) {
			return errors.New("현재 복구 이메일과 다른 주소를 입력하세요.")
		}
		if password == "" {
			return errors.New("현재 비밀번호를 입력하세요.")
		}
		login, err := client.accountCommand(ctx, "auth", map[string]string{"password": password})
		if err != nil {
			return err
		}
		if firstText(login, "auth_key", "api_key", "auth_token", "token") == "" {
			return errors.New("현재 비밀번호를 확인할 수 없습니다.")
		}
		return client.sendAccountCode(ctx, "change_mail", email, false)
	case "unbind":
		return client.sendAccountCode(ctx, "device_unbind", account.Email, false)
	default:
		return errors.New("지원하는 이메일 작업을 선택하세요.")
	}
}

func (c tiinyClient) sendAccountCode(ctx context.Context, method, email string, checkAvailable bool) error {
	if !validAccountEmail(email) {
		return errors.New("올바른 이메일 주소를 입력하세요.")
	}
	if checkAvailable {
		if _, err := c.accountCommand(ctx, "check_mail_sign_up_status", map[string]string{"mail": email}); err != nil {
			return err
		}
	}
	_, err := c.accountCommand(ctx, "send_mail_code", map[string]string{"mail": email, "method": method})
	if errors.Is(err, errTiinyNotFound) && method == "forget" {
		_, err = c.accountCommand(ctx, "recovery/send_mail_code", map[string]string{"mail": email})
	}
	return err
}

func (c tiinyClient) verifyAccountCode(ctx context.Context, method, email, code string) error {
	if !validAccountEmail(email) {
		return errors.New("올바른 이메일 주소를 입력하세요.")
	}
	if strings.TrimSpace(code) == "" {
		return errors.New("이메일 인증 코드를 입력하세요.")
	}
	field := "mail"
	if method == "device_unbind" {
		field = "email"
	}
	_, err := c.accountCommand(ctx, "check_mail_code", map[string]string{
		"method": method, field: email, "code": strings.TrimSpace(code),
	})
	return err
}

func (s *TiinyService) ChangeAccountEmail(ctx context.Context, action, email, code string) error {
	s.connection.Lock()
	defer s.connection.Unlock()
	client, ctx, done, err := s.operation(ctx, 20*time.Second)
	if err != nil {
		return err
	}
	defer done()
	account, err := client.account(ctx)
	if err != nil {
		return err
	}
	switch action {
	case "bind":
		if account.Email != "" {
			return errors.New("장치에 이미 복구 이메일이 연결되어 있습니다.")
		}
		if err := client.verifyAccountCode(ctx, "bind_email", email, code); err != nil {
			return err
		}
		_, err = client.accountCommand(ctx, "bind_email", map[string]string{"mail": email, "code": strings.TrimSpace(code)})
	case "update":
		if account.Email == "" || strings.EqualFold(account.Email, email) {
			return errors.New("현재 복구 이메일과 다른 주소를 입력하세요.")
		}
		if err := client.verifyAccountCode(ctx, "change_mail", email, code); err != nil {
			return err
		}
		_, err = client.accountCommand(ctx, "change_mail", map[string]string{"mail": email, "code": strings.TrimSpace(code)})
	case "unbind":
		err = client.verifyAccountCode(ctx, "device_unbind", account.Email, code)
	default:
		return errors.New("지원하는 이메일 작업을 선택하세요.")
	}
	return err
}

func (s *TiinyService) InitializeAccount(ctx context.Context, address, username, password, email, code string) error {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return errors.New("사용자 이름과 장치 비밀번호를 입력하세요.")
	}
	s.connection.Lock()
	defer s.connection.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client, account, err := s.accountSetupClient(ctx, address)
	if err != nil {
		return err
	}
	if !account.Uninitialized {
		return errors.New("초기 설정이 필요한 장치를 선택하세요.")
	}
	avatar := 0
	if email != "" {
		if err := client.verifyAccountCode(ctx, "signup", email, code); err != nil {
			return err
		}
		if _, err := client.accountCommand(ctx, "bind_email", map[string]string{"mail": email, "code": strings.TrimSpace(code)}); err != nil {
			return err
		}
		avatar = 1
	}
	setup, err := client.accountCommand(ctx, "set_main_password", map[string]string{"password": password})
	if err != nil {
		return err
	}
	client.key = firstText(setup, "auth_key", "api_key")
	_, err = client.accountCommand(ctx, "set_local_account_info", map[string]any{"user_name": username, "region": "", "avatar_id": avatar})
	return err
}

func (account TiinyAccount) checkRecoveryEmail(email string) error {
	if account.Uninitialized || account.Email == "" {
		return errors.New("복구 이메일이 연결된 장치를 선택하세요.")
	}
	if !validAccountEmail(email) || !strings.Contains(account.Email, "*") && !strings.EqualFold(account.Email, email) {
		return errors.New("장치에 연결된 복구 이메일을 입력하세요.")
	}
	return nil
}

func (s *TiinyService) RecoverPassword(ctx context.Context, address, email, code, password string) error {
	if strings.TrimSpace(code) == "" || password == "" {
		return errors.New("이메일 인증 코드와 새 비밀번호를 입력하세요.")
	}
	s.connection.Lock()
	defer s.connection.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	client, account, err := s.accountSetupClient(ctx, address)
	if err != nil {
		return err
	}
	if err := account.checkRecoveryEmail(email); err != nil {
		return err
	}
	data, err := client.accountCommand(ctx, "recovery/unlock_with_mail_code", map[string]string{"mail": email, "code": strings.TrimSpace(code)})
	if err != nil {
		return err
	}
	token := firstText(data, "recovery_token")
	if token == "" {
		return errors.New("이메일 인증 결과를 확인할 수 없습니다.")
	}
	return client.setVerifiedPassword(ctx, token, password)
}

func (c tiinyClient) setVerifiedPassword(ctx context.Context, token, password string) error {
	input := map[string]string{"auth_token": token, "password": password}
	_, err := c.accountCommand(ctx, "change_password", input)
	if errors.Is(err, errTiinyNotFound) {
		_, err = c.accountCommand(ctx, "reset_password", input)
	}
	return err
}
