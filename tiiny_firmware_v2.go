package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"
)

const tiinyFirmwareV2Path = "/upgrade/api/v2/"

type firmwareV2Device struct {
	Current string
	Actions []string
	Active  string
	Reboot  bool
	Pending struct {
		Job      string `json:"job_id"`
		Purpose  string `json:"purpose"`
		Requests *int   `json:"reboot_requests"`
	}
}

type firmwareV2Job struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	State    string   `json:"state"`
	From     string   `json:"from_version"`
	Target   string   `json:"target_version"`
	Percent  *float64 `json:"percent"`
	Progress struct {
		Percent *float64 `json:"percent"`
	} `json:"progress"`
}

func (c tiinyClient) firmwareDevice(ctx context.Context) (firmwareV2Device, bool, error) {
	var device firmwareV2Device
	raw, err := c.json(ctx, http.MethodGet, tiinyDeviceUpgradePath, "", nil)
	if errors.Is(err, errTiinyNotFound) {
		return device, false, nil
	}
	if err != nil {
		return device, false, err
	}
	data := payloadObject(raw)
	device.Current = firstText(asObject(data["versions"]), "current")
	device.Active = firstText(asObject(data["activity"]), "status")
	device.Reboot = string(data["reboot_pending"]) == "true"
	_ = json.Unmarshal(data["allowed_actions"], &device.Actions)
	_ = json.Unmarshal(data["pending_activation"], &device.Pending)
	return device, device.Current != "" && firstText(data, "server_instance") != "", nil
}

func (c tiinyClient) firmwareV2Versions(ctx context.Context, current string) ([]string, error) {
	raw, err := c.json(ctx, http.MethodGet, tiinyFirmwareV2Path+"versions", "", nil)
	if err != nil {
		return nil, err
	}
	data := payloadObject(raw)
	latest := firstText(data, "latest")
	if firstText(data, "current_version") != current || latest == "" {
		return nil, errors.New("펌웨어 버전 응답을 확인할 수 없습니다.")
	}
	if latest == current {
		return []string{}, nil
	}
	var versions []string
	if json.Unmarshal(asObject(data["version_selection"])["target_versions"], &versions) != nil || !slices.Contains(versions, latest) {
		return nil, errors.New("설치 가능한 펌웨어 버전을 다시 확인하세요.")
	}
	return []string{latest}, nil
}

func (c tiinyClient) firmwareV2Job(ctx context.Context) (firmwareV2Job, bool, error) {
	var job firmwareV2Job
	raw, err := c.json(ctx, http.MethodGet, tiinyFirmwareV2Path+"jobs/current", "", nil)
	if err != nil {
		return job, false, err
	}
	if data := asObject(raw)["data"]; string(data) != "null" {
		if json.Unmarshal(data, &job) != nil || job.ID == "" {
			return job, false, errors.New("펌웨어 상태 응답을 확인할 수 없습니다.")
		}
		return job, true, nil
	}
	raw, err = c.json(ctx, http.MethodGet, tiinyFirmwareV2Path+"jobs", "", nil)
	if err != nil {
		return job, false, err
	}
	var items []firmwareV2Job
	if json.Unmarshal(payloadObject(raw)["items"], &items) != nil {
		return job, false, errors.New("펌웨어 상태 응답을 확인할 수 없습니다.")
	}
	if len(items) > 0 {
		job = items[0]
	}
	return job, false, nil
}

func (c tiinyClient) firmwareV2Status(ctx context.Context, device firmwareV2Device) (TiinyFirmwareStatus, error) {
	job, active, err := c.firmwareV2Job(ctx)
	if err != nil {
		return TiinyFirmwareStatus{}, err
	}
	status := TiinyFirmwareStatus{Supported: true, CurrentVersion: device.Current, State: "IDLE"}
	switch {
	case active && job.Type == "install" && job.State == "AWAITING_REBOOT":
		status.State = "AWAITING_REBOOT"
		status.RestartReady = device.Reboot && device.Pending.Job == job.ID && device.Pending.Purpose == "upgrade" &&
			device.Pending.Requests != nil && *device.Pending.Requests == 0 && slices.Contains(device.Actions, "reboot")
	case job.Type == "download" && job.State == "SUCCEEDED" && job.From == device.Current &&
		job.Target != device.Current && device.Active == "idle" && slices.Contains(device.Actions, "install"):
		status.State = "PREPARED"
	case job.Type == "install" && job.State == "SUCCEEDED" && job.Target == device.Current:
		status.State = "SUCCESS"
	case active && (job.State == "PENDING" || job.State == "RUNNING") && job.Type == "download":
		status.State = "DOWNLOADING"
	case active && (job.State == "PENDING" || job.State == "RUNNING") && job.Type == "install":
		status.State = "INSTALLING"
	case active:
		status.State = job.State
		if status.State == "" {
			status.State = "BUSY"
		}
	case device.Active != "idle":
		status.State = "BUSY"
	case job.State == "FAILED" && job.From == device.Current:
		status.State = "FAILED"
	}
	if active || status.State == "PREPARED" {
		status.TargetVersion = job.Target
		status.Progress = job.Progress.Percent
		if status.Progress == nil {
			status.Progress = job.Percent
		}
	}
	return status, nil
}

func (c tiinyClient) startFirmwareV2(ctx context.Context, device firmwareV2Device, action, version string) error {
	status, err := c.firmwareV2Status(ctx, device)
	if err != nil {
		return err
	}
	if action == "install" && (status.State != "PREPARED" || version == "" || status.TargetVersion != version) {
		return errors.New("설치 준비된 펌웨어 버전을 다시 확인하세요.")
	}
	if action == "download" {
		if status.State == "PREPARED" && status.TargetVersion == version {
			return nil
		}
		if status.State != "IDLE" && status.State != "SUCCESS" && status.State != "FAILED" {
			return errors.New("장치에서 이미 펌웨어 업데이트 작업을 처리하고 있습니다.")
		}
	}
	if !slices.Contains(device.Actions, action) {
		return errors.New("현재 장치에서 이 펌웨어 작업을 실행할 수 없습니다.")
	}
	versions, err := c.firmwareV2Versions(ctx, device.Current)
	if err != nil {
		return err
	}
	if !slices.Contains(versions, version) {
		return errors.New("설치 가능한 펌웨어 버전을 다시 확인하세요.")
	}
	raw, err := c.json(ctx, http.MethodPost, tiinyFirmwareV2Path+"jobs", "", map[string]string{
		"type": action, "target_version": version, "path": "direct", "os_package": "auto",
	})
	if err != nil {
		return err
	}
	if firstText(payloadObject(raw), "job_id") == "" {
		return errors.New("펌웨어 작업 접수를 확인할 수 없습니다. 장치 상태를 새로고침하세요.")
	}
	return nil
}

func (s *TiinyService) RestartFirmware(ctx context.Context, version string) error {
	s.connection.Lock()
	defer s.connection.Unlock()
	client, ctx, done, err := s.operation(ctx, 15*time.Second)
	if err != nil {
		return err
	}
	defer done()
	device, v2, err := client.firmwareDevice(ctx)
	if err != nil {
		return err
	}
	if !v2 {
		return errors.New("현재 장치에서 이 펌웨어 작업을 실행할 수 없습니다.")
	}
	status, err := client.firmwareV2Status(ctx, device)
	if err != nil {
		return err
	}
	if !status.RestartReady || version == "" || status.TargetVersion != version {
		return errors.New("재시작이 필요한 펌웨어 작업을 다시 확인하세요.")
	}
	_, err = client.json(ctx, http.MethodPost, tiinyFirmwareV2Path+"device/reboot", "", nil)
	return err
}
