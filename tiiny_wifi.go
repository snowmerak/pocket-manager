package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

const tiinyWifiHost = "wifi.api.tiiny"
const tiinyWifiPath = "/api/v1/sys/wifi/"

type TiinyWifiStatus struct {
	Enabled   bool   `json:"enabled"`
	Connected bool   `json:"connected"`
	Name      string `json:"name"`
	Address   string `json:"address"`
}

type TiinyWifiNetwork struct {
	Name string `json:"name"`
}

func (c tiinyClient) wifiStatus(ctx context.Context) (TiinyWifiStatus, error) {
	raw, err := c.json(ctx, http.MethodGet, tiinyWifiPath+"connection_status", tiinyWifiHost, nil)
	if err != nil {
		return TiinyWifiStatus{}, err
	}
	data := payloadObject(raw)
	var enabled *bool
	if json.Unmarshal(data["enabled"], &enabled) != nil || enabled == nil {
		return TiinyWifiStatus{}, errors.New("Wi-Fi 상태 응답을 확인할 수 없습니다.")
	}
	var name string
	_ = json.Unmarshal(data["connected_wifi_name"], &name)
	return TiinyWifiStatus{
		Enabled: *enabled, Connected: string(data["is_connected"]) == "true",
		Name: name, Address: firstText(data, "ipv4_address", "ip_address"),
	}, nil
}

func (s *TiinyService) WifiStatus(ctx context.Context) (TiinyWifiStatus, error) {
	client, ctx, done, err := s.operation(ctx, 8*time.Second)
	if err != nil {
		return TiinyWifiStatus{}, err
	}
	defer done()
	return client.wifiStatus(ctx)
}

func (s *TiinyService) WifiNetworks(ctx context.Context) ([]TiinyWifiNetwork, error) {
	client, ctx, done, err := s.operation(ctx, 20*time.Second)
	if err != nil {
		return nil, err
	}
	defer done()
	raw, err := client.json(ctx, http.MethodGet, tiinyWifiPath+"wifi_list", tiinyWifiHost, nil)
	if err != nil {
		return nil, err
	}
	rows, err := objectList(raw, "wifis", "wifi_list", "networks", "data", "result", "list", "items")
	if err != nil {
		return nil, err
	}
	networks := make([]TiinyWifiNetwork, 0, len(rows))
	seen := make(map[string]bool)
	for _, row := range rows {
		var name string
		if json.Unmarshal(row["wifi_name"], &name) != nil || name == "" || seen[name] {
			continue
		}
		seen[name] = true
		networks = append(networks, TiinyWifiNetwork{Name: name})
	}
	return networks, nil
}

func (s *TiinyService) SetWifiEnabled(ctx context.Context, enabled bool) error {
	return s.wifiCommand(ctx, "connection_switch", map[string]bool{"enabled": enabled})
}

func (s *TiinyService) ConnectWifi(ctx context.Context, name, password string) error {
	if name == "" {
		return errors.New("Wi-Fi 네트워크를 선택하세요.")
	}
	return s.wifiCommand(ctx, "wifi_connect", map[string]string{"wifi_name": name, "password": password})
}

func (s *TiinyService) DisconnectWifi(ctx context.Context) error {
	s.connection.Lock()
	defer s.connection.Unlock()
	client, ctx, done, err := s.operation(ctx, 20*time.Second)
	if err != nil {
		return err
	}
	defer done()
	status, err := client.wifiStatus(ctx)
	if err != nil || !status.Connected {
		return err
	}
	if status.Name == "" {
		return errors.New("현재 연결된 Wi-Fi 네트워크를 확인할 수 없습니다.")
	}
	_, err = client.json(ctx, http.MethodPost, tiinyWifiPath+"wifi_disconnect", tiinyWifiHost, map[string]string{"wifi_name": status.Name})
	return err
}

func (s *TiinyService) wifiCommand(ctx context.Context, action string, payload any) error {
	s.connection.Lock()
	defer s.connection.Unlock()
	client, ctx, done, err := s.operation(ctx, 30*time.Second)
	if err != nil {
		return err
	}
	defer done()
	_, err = client.json(ctx, http.MethodPost, tiinyWifiPath+action, tiinyWifiHost, payload)
	return err
}
