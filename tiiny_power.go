package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"
)

const tiinyDeviceUpgradePath = "/upgrade/api/v2/device"
const tiinyLegacySystemPath = "/api/v1/sys/"

type TiinyPowerActions struct {
	Restart  bool `json:"restart"`
	Shutdown bool `json:"shutdown"`
}

func (c tiinyClient) powerActions(ctx context.Context) (actions TiinyPowerActions, legacy bool, err error) {
	raw, err := c.json(ctx, http.MethodGet, tiinyDeviceUpgradePath, "", nil)
	if errors.Is(err, errTiinyNotFound) {
		return TiinyPowerActions{Restart: true, Shutdown: true}, true, nil
	}
	if err != nil {
		return actions, false, err
	}
	var allowed []string
	if json.Unmarshal(payloadObject(raw)["allowed_actions"], &allowed) != nil {
		return actions, false, errors.New("장치의 전원 제어 상태를 확인할 수 없습니다.")
	}
	return TiinyPowerActions{
		Restart:  slices.Contains(allowed, "reboot"),
		Shutdown: slices.Contains(allowed, "shutdown"),
	}, false, nil
}

func (s *TiinyService) PowerActions(ctx context.Context) (TiinyPowerActions, error) {
	client, ctx, done, err := s.operation(ctx, 5*time.Second)
	if err != nil {
		return TiinyPowerActions{}, err
	}
	defer done()
	actions, _, err := client.powerActions(ctx)
	return actions, err
}

func (s *TiinyService) ChangePower(ctx context.Context, action string) error {
	if action != "restart" && action != "shutdown" {
		return errors.New("지원하는 전원 동작을 선택하세요.")
	}
	s.connection.Lock()
	defer s.connection.Unlock()

	client, ctx, done, err := s.operation(ctx, 10*time.Second)
	if err != nil {
		return err
	}
	defer done()
	actions, legacy, err := client.powerActions(ctx)
	if err != nil {
		return err
	}
	if action == "restart" && !actions.Restart || action == "shutdown" && !actions.Shutdown {
		return errors.New("현재 장치 상태에서는 이 전원 동작을 실행할 수 없습니다.")
	}
	command := "shutdown"
	if action == "restart" {
		command = "reboot"
	}
	path, host := tiinyDeviceUpgradePath+"/"+command, ""
	if legacy {
		path, host = tiinyLegacySystemPath+command+"/", tiinyModelsHost
	}
	if _, err := client.json(ctx, http.MethodPost, path, host, nil); err != nil {
		return err
	}
	s.closeSession()
	return nil
}
