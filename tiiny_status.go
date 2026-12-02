package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"time"
)

type TiinyTask struct {
	Name      string `json:"name"`
	Model     string `json:"model"`
	StartedAt string `json:"startedAt"`
	Count     int    `json:"count"`
}

type TiinyMetrics struct {
	NPU       *float64 `json:"npu"`
	NPUMemory *float64 `json:"npuMemory"`
	CPU       *float64 `json:"cpu"`
	RAM       *float64 `json:"ram"`
	Disk      *float64 `json:"disk"`
}

type TiinyStatus struct {
	Metrics        TiinyMetrics  `json:"metrics"`
	Storage        *TiinyStorage `json:"storage"`
	StorageError   string        `json:"storageError"`
	Tasks          []TiinyTask   `json:"tasks"`
	TasksAvailable bool          `json:"tasksAvailable"`
	TasksError     string        `json:"tasksError"`
}

func (s *TiinyService) InterruptTasks(ctx context.Context, model string, all bool) error {
	if all && model != "" {
		return errors.New("중단할 작업 범위를 선택하세요.")
	}
	path := modelsPath + "interrupt_all"
	if !all {
		base, err := modelPath(model)
		if err != nil {
			return err
		}
		path = base + "/interrupt"
	}
	client, ctx, done, err := s.operation(ctx, 10*time.Second)
	if err != nil {
		return err
	}
	defer done()
	_, err = client.json(ctx, http.MethodPost, path, "", nil)
	return err
}

func (c tiinyClient) serviceVersion(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	raw, err := c.json(ctx, http.MethodGet, tiinyDeviceUpgradePath, "", nil)
	if err == nil {
		return firstText(asObject(payloadObject(raw)["versions"]), "current")
	}
	if !errors.Is(err, errTiinyNotFound) {
		return ""
	}
	raw, err = c.json(ctx, http.MethodGet, "/api/v1/sys/device_info", "", nil)
	if err != nil {
		return ""
	}
	return firstText(payloadObject(raw), "service_version", "version", "tiiny_os")
}

func (s *TiinyService) Status(ctx context.Context) (TiinyStatus, error) {
	client, ctx, done, err := s.operation(ctx, 8*time.Second)
	if err != nil {
		return TiinyStatus{}, err
	}
	defer done()
	return client.status(ctx)
}

func (c tiinyClient) status(ctx context.Context) (TiinyStatus, error) {
	raw, err := c.json(ctx, http.MethodGet, "/api/v1/npu/status", "", nil)
	if err != nil {
		return TiinyStatus{}, err
	}
	object := payloadObject(raw)
	if object == nil {
		return TiinyStatus{}, errors.New("장치 사용률 응답의 형식을 확인할 수 없습니다.")
	}
	status := TiinyStatus{Metrics: decodeMetrics(object), Tasks: []TiinyTask{}}
	storage, err := c.storage(ctx)
	if err != nil {
		status.StorageError = err.Error()
	} else {
		status.Storage = &storage
		status.Metrics.Disk = validPercent(float64(storage.UsedBytes) / float64(storage.TotalBytes) * 100)
	}
	if occupants, present := object["occupants"]; present {
		tasks, err := decodeOccupants(occupants)
		if err != nil {
			status.TasksError = err.Error()
		} else {
			status.TasksAvailable = true
			status.Tasks = tasks
		}
		return status, nil
	}

	// Older services can expose a separate task list. A missing route is
	// distinct from a successful, empty list.
	legacy, err := c.json(ctx, http.MethodGet, "/api/v1/tasks", "", nil)
	if errors.Is(err, errTiinyNotFound) {
		return status, nil
	}
	if err != nil {
		status.TasksError = err.Error()
		return status, nil
	}
	rows, err := objectList(legacy, "tasks", "data", "result")
	if err != nil {
		status.TasksError = err.Error()
		return status, nil
	}
	status.TasksAvailable = true
	for _, row := range rows {
		status.Tasks = append(status.Tasks, TiinyTask{
			Name:      firstText(row, "task_name", "name", "source"),
			Model:     firstText(row, "model_id", "model"),
			StartedAt: taskStartedAt(row["started_at"]),
			Count:     1,
		})
	}
	return status, nil
}

func decodeMetrics(object tiinyObject) TiinyMetrics {
	metrics := TiinyMetrics{
		NPU:       metricPercentage(object, "npu"),
		NPUMemory: metricPercentage(object, "npu_ram", "npu_memory"),
		CPU:       metricPercentage(object, "soc", "cpu"),
		RAM:       metricPercentage(object, "ram", "memory"),
		Disk:      metricPercentage(object, "disk", "storage"),
	}
	var devices []tiinyObject
	if json.Unmarshal(object["devices"], &devices) == nil && len(devices) > 0 {
		device := devices[0]
		if util := firstNumber(device, "util_percent"); util != nil {
			metrics.NPU = validPercent(*util)
		}
		if used, total := firstNumber(device, "mem_used_mb"), firstNumber(device, "mem_total_mb"); used != nil && total != nil && *total > 0 {
			metrics.NPUMemory = validPercent(*used / *total * 100)
		}
	}
	return metrics
}

func decodeOccupants(raw json.RawMessage) ([]TiinyTask, error) {
	var occupants []struct {
		App    string `json:"app_id"`
		Models []struct {
			Name  string `json:"model_name"`
			Count int    `json:"active_request_count"`
			Tasks []struct {
				App       string          `json:"app_id"`
				Type      string          `json:"task_type"`
				Modality  string          `json:"modality"`
				StartedAt json.RawMessage `json:"started_at"`
			} `json:"active_tasks"`
		} `json:"activate_model"`
	}
	if err := json.Unmarshal(raw, &occupants); err != nil {
		return nil, errors.New("장치의 실행 작업 응답 형식을 확인할 수 없습니다.")
	}
	tasks := []TiinyTask{}
	for _, occupant := range occupants {
		for _, model := range occupant.Models {
			for _, task := range model.Tasks {
				kind := task.Modality
				if kind == "" {
					kind = task.Type
				}
				name := task.App
				if name == "" {
					name = occupant.App
				}
				if name != "" && kind != "" && kind != name {
					name += " · " + kind
				} else if name == "" {
					name = kind
				}
				tasks = append(tasks, TiinyTask{
					Name: name, Model: model.Name, StartedAt: taskStartedAt(task.StartedAt), Count: 1,
				})
			}
			if remaining := model.Count - len(model.Tasks); remaining > 0 {
				tasks = append(tasks, TiinyTask{Name: occupant.App, Model: model.Name, Count: remaining})
			}
		}
	}
	return tasks, nil
}

func taskStartedAt(raw json.RawMessage) string {
	var seconds float64
	if json.Unmarshal(raw, &seconds) == nil && seconds > 0 && seconds < 253402300800 {
		whole, fraction := math.Modf(seconds)
		return time.Unix(int64(whole), int64(fraction*1e9)).UTC().Format(time.RFC3339Nano)
	}
	if value, err := time.Parse(time.RFC3339Nano, asText(raw)); err == nil {
		return value.UTC().Format(time.RFC3339Nano)
	}
	return ""
}
