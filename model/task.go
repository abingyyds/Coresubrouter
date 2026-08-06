package model

import (
	"encoding/json"
	"strings"

	"github.com/abingyyds/Coresubrouter/dto"
)

// TaskStatus is the provider-neutral lifecycle used by asynchronous media APIs.
type TaskStatus string

const (
	TaskStatusNotStart   = "NOT_START"
	TaskStatusSubmitted  = "SUBMITTED"
	TaskStatusQueued     = "QUEUED"
	TaskStatusInProgress = "IN_PROGRESS"
	TaskStatusFailure    = "FAILURE"
	TaskStatusSuccess    = "SUCCESS"
	TaskStatusUnknown    = "UNKNOWN"
)

func (status TaskStatus) ToVideoStatus() string {
	switch status {
	case TaskStatusQueued, TaskStatusSubmitted:
		return dto.VideoStatusQueued
	case TaskStatusInProgress:
		return dto.VideoStatusInProgress
	case TaskStatusSuccess:
		return dto.VideoStatusCompleted
	case TaskStatusFailure:
		return dto.VideoStatusFailed
	default:
		return dto.VideoStatusUnknown
	}
}

// Task contains only the provider-facing fields required by channel adaptors.
// Persistence, billing, ownership, and settlement fields stay in the private app.
type Task struct {
	CreatedAt   int64           `json:"created_at"`
	UpdatedAt   int64           `json:"updated_at"`
	TaskID      string          `json:"task_id"`
	Status      TaskStatus      `json:"status"`
	FailReason  string          `json:"fail_reason,omitempty"`
	Progress    string          `json:"progress,omitempty"`
	FinishTime  int64           `json:"finish_time,omitempty"`
	Properties  TaskProperties  `json:"properties"`
	PrivateData TaskPrivateData `json:"-"`
	Data        json.RawMessage `json:"data,omitempty"`
}

type TaskProperties struct {
	UpstreamModelName string `json:"upstream_model_name,omitempty"`
	OriginModelName   string `json:"origin_model_name,omitempty"`
}

// Properties is kept as a compatibility alias for existing adaptors.
type Properties = TaskProperties

type TaskPrivateData struct {
	UpstreamTaskID string `json:"upstream_task_id,omitempty"`
	ResultURL      string `json:"result_url,omitempty"`
}

func (task *Task) GetUpstreamTaskID() string {
	if task.PrivateData.UpstreamTaskID != "" {
		return task.PrivateData.UpstreamTaskID
	}
	return task.TaskID
}

func (task *Task) GetResultURL() string {
	if task.PrivateData.ResultURL != "" {
		return task.PrivateData.ResultURL
	}
	return task.FailReason
}

func (task *Task) ToOpenAIVideo() *dto.OpenAIVideo {
	video := dto.NewOpenAIVideo()
	video.ID = task.TaskID
	video.Status = task.Status.ToVideoStatus()
	video.Model = task.Properties.OriginModelName
	video.SetProgressStr(task.Progress)
	video.CreatedAt = task.CreatedAt
	video.CompletedAt = task.UpdatedAt
	video.SetMetadata("url", task.GetResultURL())
	return video
}

// MarketGroupProviderSlug is an integration hook used by stream timeout
// heuristics. The private application may replace this mapping; the core
// library treats a non-empty group as an already-normalized provider slug.
func MarketGroupProviderSlug(group string) (string, bool) {
	group = strings.TrimSpace(strings.ToLower(group))
	return group, group != ""
}
