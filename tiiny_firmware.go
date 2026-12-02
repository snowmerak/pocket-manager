package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const tiinyFirmwareHost = "upgrade.api.tiiny:5555"
const tiinyFirmwarePath = "/api/upgrade/"

type TiinyFirmwareStatus struct {
	Supported      bool     `json:"supported"`
	CurrentVersion string   `json:"currentVersion"`
	TargetVersion  string   `json:"targetVersion"`
	State          string   `json:"state"`
	Progress       *float64 `json:"progress"`
	RestartReady   bool     `json:"restartReady"`
}

func (c tiinyClient) firmwareRequest(ctx context.Context, method, endpoint string) (json.RawMessage, error) {
	c.base.Host = net.JoinHostPort(c.base.Hostname(), "5555")
	return c.json(ctx, method, tiinyFirmwarePath+endpoint, tiinyFirmwareHost, nil)
}

func (c tiinyClient) firmwareStatus(ctx context.Context) (TiinyFirmwareStatus, error) {
	raw, err := c.firmwareRequest(ctx, http.MethodGet, "status/v2")
	if err != nil {
		return TiinyFirmwareStatus{}, err
	}
	data := payloadObject(raw)
	global := asObject(data["global_status"])
	status := TiinyFirmwareStatus{
		Supported:      true,
		CurrentVersion: firstText(global, "current_version", "service_version"),
		TargetVersion:  firstText(global, "prepare_version", "target_version"),
		State:          strings.ToUpper(firstText(global, "current_status")),
		Progress:       firstNumber(global, "percent", "progress", "download_progress"),
	}
	if status.CurrentVersion == "" {
		status.CurrentVersion = firstText(data, "current_version", "service_version")
	}
	if status.TargetVersion == "" {
		status.TargetVersion = firstText(data, "prepare_version", "target_version")
	}
	if status.State == "" {
		return TiinyFirmwareStatus{}, errors.New("펌웨어 상태 응답을 확인할 수 없습니다.")
	}
	return status, nil
}

func (s *TiinyService) FirmwareStatus(ctx context.Context) (TiinyFirmwareStatus, error) {
	client, ctx, done, err := s.operation(ctx, 12*time.Second)
	if err != nil {
		return TiinyFirmwareStatus{}, err
	}
	defer done()
	device, v2, err := client.firmwareDevice(ctx)
	if err != nil {
		return TiinyFirmwareStatus{}, err
	}
	if v2 {
		return client.firmwareV2Status(ctx, device)
	}
	status, err := client.firmwareStatus(ctx)
	if err == nil || ctx.Err() != nil {
		return status, err
	}
	// The management gateway can still report a version on devices where the
	// SDK update service is unreachable. It does not establish update support.
	if device.Current == "" {
		return status, err
	}
	return TiinyFirmwareStatus{CurrentVersion: device.Current}, nil
}

func (c tiinyClient) firmwareVersions(ctx context.Context) ([]string, error) {
	raw, err := c.firmwareRequest(ctx, http.MethodPost, "check")
	if err != nil {
		return nil, err
	}
	data := payloadObject(raw)
	versions := []string{}
	if data == nil {
		return nil, errors.New("펌웨어 버전 응답을 확인할 수 없습니다.")
	}
	if string(data["need_update"]) == "false" || string(data["update_available"]) == "false" {
		return versions, nil
	}
	current := firstText(data, "current_version")
	readVersion := func(value json.RawMessage) {
		version := asText(value)
		if version == "" {
			version = firstText(asObject(value), "target_version", "version", "version_id")
		}
		if version != "" && version != current && !slices.Contains(versions, version) {
			versions = append(versions, version)
		}
	}
	known := false
	for _, key := range []string{"available_version", "target_version", "latest_version"} {
		if value, present := data[key]; present {
			readVersion(value)
			known = true
		}
	}
	for _, key := range []string{"target_versions", "available_versions"} {
		var candidates []json.RawMessage
		if json.Unmarshal(data[key], &candidates) == nil {
			for _, candidate := range candidates {
				readVersion(candidate)
			}
			known = true
		}
	}
	if !known || len(versions) == 0 && (string(data["need_update"]) == "true" || string(data["update_available"]) == "true") {
		return nil, errors.New("펌웨어 버전 응답을 확인할 수 없습니다.")
	}
	return versions, nil
}

func (s *TiinyService) CheckFirmware(ctx context.Context) ([]string, error) {
	client, ctx, done, err := s.operation(ctx, 25*time.Second)
	if err != nil {
		return nil, err
	}
	defer done()
	device, v2, err := client.firmwareDevice(ctx)
	if err != nil {
		return nil, err
	}
	if v2 {
		return client.firmwareV2Versions(ctx, device.Current)
	}
	return client.firmwareVersions(ctx)
}

func (s *TiinyService) PrepareFirmware(ctx context.Context, version string) error {
	s.connection.Lock()
	defer s.connection.Unlock()
	client, ctx, done, err := s.operation(ctx, 40*time.Second)
	if err != nil {
		return err
	}
	defer done()
	device, v2, err := client.firmwareDevice(ctx)
	if err != nil {
		return err
	}
	if v2 {
		return client.startFirmwareV2(ctx, device, "download", version)
	}
	status, err := client.firmwareStatus(ctx)
	if err != nil {
		return err
	}
	switch status.State {
	case "IDLE", "SUCCESS", "FAILED", "ERROR":
	case "PREPARED":
		if version != "" && version == status.TargetVersion {
			return nil
		}
		fallthrough
	default:
		return errors.New("장치에서 이미 펌웨어 업데이트 작업을 처리하고 있습니다.")
	}
	versions, err := client.firmwareVersions(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(versions, version) || version == status.CurrentVersion {
		return errors.New("설치 가능한 펌웨어 버전을 다시 확인하세요.")
	}
	query := url.Values{"target_version": {version}}
	_, err = client.firmwareRequest(ctx, http.MethodPost, "download_and_ota_prepare?"+query.Encode())
	return err
}

func (s *TiinyService) ApplyFirmware(ctx context.Context, version string) error {
	s.connection.Lock()
	defer s.connection.Unlock()
	client, ctx, done, err := s.operation(ctx, 20*time.Second)
	if err != nil {
		return err
	}
	defer done()
	device, v2, err := client.firmwareDevice(ctx)
	if err != nil {
		return err
	}
	if v2 {
		return client.startFirmwareV2(ctx, device, "install", version)
	}
	status, err := client.firmwareStatus(ctx)
	if err != nil {
		return err
	}
	if status.State != "PREPARED" || version == "" || status.TargetVersion != version {
		return errors.New("설치 준비된 펌웨어 버전을 다시 확인하세요.")
	}
	_, err = client.firmwareRequest(ctx, http.MethodPost, "upgrade_to?target_version=prepared")
	return err
}
