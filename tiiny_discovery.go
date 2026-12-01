package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type TiinyDevice struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Addresses       []string `json:"addresses"`
	Transport       string   `json:"transport"`
	Version         string   `json:"version"`
	APIKeyAvailable bool     `json:"apiKeyAvailable"`
}

func tiinyCLI() (string, error) {
	if path, err := exec.LookPath("tiiny"); err == nil {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err == nil {
		for _, name := range []string{"tiiny", "tiiny.exe"} {
			path := filepath.Join(home, ".local", "tiiny", "bin", name)
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				return path, nil
			}
		}
	}
	return "", errors.New("Tiiny CLI를 찾을 수 없습니다. SDK를 설치하거나 IP로 직접 연결하세요.")
}

func (s *TiinyService) Scan(ctx context.Context) ([]TiinyDevice, error) {
	path, err := tiinyCLI()
	if err != nil {
		return nil, err
	}
	directory, err := os.MkdirTemp("", "pocket-manager-scan-")
	if err != nil {
		return nil, errors.New("장치 검색을 준비할 수 없습니다.")
	}
	defer os.Remove(directory)
	config := filepath.Join(directory, "config.json")
	defer os.Remove(config)

	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	// The CLI's scan command still prints a table with --json in v0.0.7.
	// Use a temporary config so the vendor CLI's saved login stays untouched.
	cmd := exec.CommandContext(ctx, path, "scan", "--config", config)
	hideCommandWindow(cmd)
	output, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("Tiiny CLI에서 장치 검색을 완료하지 못했습니다.")
	}
	return parseScanTable(string(output))
}

func parseScanTable(output string) ([]TiinyDevice, error) {
	devices := []TiinyDevice{}
	recognized := false
	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "Device ID") && strings.Contains(line, "IP Address") ||
			strings.Contains(strings.ToLower(line), "no tiiny devices") {
			recognized = true
		}
		if !strings.HasPrefix(line, "|") || !strings.HasSuffix(line, "|") {
			continue
		}
		fields := strings.Split(strings.Trim(line, "|"), "|")
		if len(fields) < 6 {
			continue
		}
		if _, err := strconv.Atoi(strings.TrimSpace(fields[0])); err != nil {
			continue
		}
		// Columns after the name are read from the right so device names may
		// contain the delimiter.
		end := len(fields)
		addresses := []string{}
		seen := map[string]bool{}
		for value := range strings.SplitSeq(fields[end-2], ",") {
			address, err := deviceAddress(value)
			if err == nil && !seen[address] {
				addresses = append(addresses, address)
				seen[address] = true
			}
		}
		if len(addresses) > 0 {
			devices = append(devices, TiinyDevice{
				Name:      strings.TrimSpace(strings.Join(fields[1:end-4], "|")),
				ID:        strings.TrimSpace(fields[end-4]),
				Transport: strings.TrimSpace(fields[end-3]),
				Addresses: addresses,
			})
		}
	}
	if !recognized && len(devices) == 0 {
		return nil, errors.New("현재 Tiiny CLI의 검색 결과 형식을 읽을 수 없습니다. IP로 직접 연결하세요.")
	}
	return devices, nil
}

func (s *TiinyService) readDevice(ctx context.Context, address string) (TiinyDevice, error) {
	metadata := tiinyClient{base: url.URL{Scheme: "http", Host: net.JoinHostPort(address, "39218")}, http: s.http}
	raw, err := metadata.json(ctx, http.MethodGet, "/device.json", "", nil)
	if err != nil {
		return TiinyDevice{}, fmt.Errorf("장치 검색 주소를 확인할 수 없습니다. %w", err)
	}
	object := asObject(raw)
	device := TiinyDevice{
		ID:        firstText(object, "device_id"),
		Name:      firstText(object, "device_name", "hostname"),
		Addresses: []string{address},
		Version:   firstText(asObject(object["service"]), "version", "service_version"),
	}
	if device.ID == "" || device.Name == "" {
		return TiinyDevice{}, errors.New("입력한 IP에서 Tiiny 장치를 확인할 수 없습니다.")
	}
	return device, nil
}
