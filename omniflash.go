// Package omniflash is a Go SDK for the Gemini Omni Flash API
// (https://omniflash.net/) — generate short videos (with synchronized audio)
// and images using Google's Gemini Omni Flash family of models.
//
// Sign in at https://omniflash.net/ to issue a sk-... API key.
package omniflash

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const DefaultBaseURL = "https://omniflash.net/api/v1"

// TaskStatus values returned by the Omni Flash API.
type TaskStatus int

const (
	TaskStatusQueued  TaskStatus = 1
	TaskStatusRunning TaskStatus = 2
	TaskStatusSuccess TaskStatus = 3
	TaskStatusFailed  TaskStatus = 4
)

// Task represents the state of a generation job.
type Task struct {
	TaskID     string         `json:"task_id"`
	TaskStatus TaskStatus     `json:"task_status"`
	ImageURL   string         `json:"image_url,omitempty"`
	VideoURL   string         `json:"video_url,omitempty"`
	AudioURL   string         `json:"audio_url,omitempty"`
	RequestID  string         `json:"request_id,omitempty"`
	TaskType   string         `json:"task_type,omitempty"`
	ModelID    string         `json:"model_id,omitempty"`
	Credits    int            `json:"credits,omitempty"`
	CreatedAt  int64          `json:"created_at,omitempty"`
	Msg        string         `json:"msg,omitempty"`
	Raw        map[string]any `json:"-"`
}

// Done reports whether the task has reached a terminal state.
func (t Task) Done() bool {
	return t.TaskStatus == TaskStatusSuccess || t.TaskStatus == TaskStatusFailed
}

// OutputURL returns video_url if present, else image_url, else audio_url.
func (t Task) OutputURL() string {
	if t.VideoURL != "" {
		return t.VideoURL
	}
	if t.ImageURL != "" {
		return t.ImageURL
	}
	return t.AudioURL
}

// CreateTaskInput is the request body for POST /tasks/create.
type CreateTaskInput struct {
	ModelID     string   `json:"model_id"`
	Prompt      string   `json:"prompt"`
	ImageURLs   []string `json:"image_urls,omitempty"`
	AspectRatio string   `json:"aspect_ratio,omitempty"`
}

// Error is the SDK error type. Code is the business code (200=ok, 0=biz fail).
type Error struct {
	Message string
	Code    int
	Status  int
}

func (e *Error) Error() string { return e.Message }

// Client talks to the Omni Flash API.
type Client struct {
	APIKey  string
	BaseURL string
	HTTP    *http.Client
}

// NewClient constructs a Client. If apiKey is empty it reads OMNIFLASH_API_KEY.
func NewClient(apiKey string) (*Client, error) {
	if apiKey == "" {
		apiKey = os.Getenv("OMNIFLASH_API_KEY")
	}
	if apiKey == "" {
		return nil, &Error{Message: "missing API key — set OMNIFLASH_API_KEY or call NewClient with a key. Get one at https://omniflash.net/"}
	}
	return &Client{
		APIKey:  apiKey,
		BaseURL: DefaultBaseURL,
		HTTP:    &http.Client{Timeout: 60 * time.Second},
	}, nil
}

// CreateTask submits a job and returns the task with task_id set (status=Queued).
func (c *Client) CreateTask(ctx context.Context, in CreateTaskInput) (*Task, error) {
	data, err := c.do(ctx, http.MethodPost, "/tasks/create", in)
	if err != nil {
		return nil, err
	}
	return &Task{
		TaskID:     stringOr(data["task_id"], ""),
		TaskStatus: TaskStatusQueued,
		RequestID:  stringOr(data["request_id"], ""),
		Credits:    intOr(data["credits"], 0),
		Raw:        data,
	}, nil
}

// GetTask fetches the current state of a task.
func (c *Client) GetTask(ctx context.Context, taskID string) (*Task, error) {
	data, err := c.do(ctx, http.MethodGet, "/tasks/"+taskID, nil)
	if err != nil {
		return nil, err
	}
	return dataToTask(data), nil
}

// RunOptions configures Run.
type RunOptions struct {
	PollInterval time.Duration
	MaxWait      time.Duration
}

// Run creates a task and polls until it reaches a terminal state.
func (c *Client) Run(ctx context.Context, in CreateTaskInput, opts RunOptions) (*Task, error) {
	if opts.PollInterval <= 0 {
		opts.PollInterval = 3 * time.Second
	}
	if opts.MaxWait <= 0 {
		opts.MaxWait = 10 * time.Minute
	}
	task, err := c.CreateTask(ctx, in)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(opts.MaxWait)
	for !task.Done() {
		if time.Now().After(deadline) {
			return task, &Error{Message: fmt.Sprintf("task %s did not finish within %s", task.TaskID, opts.MaxWait)}
		}
		select {
		case <-ctx.Done():
			return task, ctx.Err()
		case <-time.After(opts.PollInterval):
		}
		task, err = c.GetTask(ctx, task.TaskID)
		if err != nil {
			return nil, err
		}
	}
	if task.TaskStatus == TaskStatusFailed {
		msg := task.Msg
		if msg == "" {
			msg = "task failed"
		}
		return task, &Error{Message: msg, Code: int(TaskStatusFailed)}
	}
	return task, nil
}

func (c *Client) do(ctx context.Context, method, path string, body any) (map[string]any, error) {
	url := strings.TrimRight(c.BaseURL, "/") + path
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, &Error{Message: "unauthorized — check your OMNIFLASH_API_KEY (https://omniflash.net/)", Status: 401}
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	envelope := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return nil, &Error{Message: fmt.Sprintf("invalid JSON: %s", truncate(string(raw), 200)), Status: resp.StatusCode}
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &Error{Message: stringOr(envelope["msg"], fmt.Sprintf("HTTP %d", resp.StatusCode)), Status: resp.StatusCode, Code: intOr(envelope["code"], 0)}
	}
	if code, ok := envelope["code"].(float64); ok && code != 200 {
		return nil, &Error{Message: stringOr(envelope["msg"], "business error"), Code: int(code)}
	}
	if data, ok := envelope["data"].(map[string]any); ok {
		return data, nil
	}
	return envelope, nil
}

func dataToTask(p map[string]any) *Task {
	t := &Task{Raw: p}
	if v, ok := p["task_id"].(string); ok {
		t.TaskID = v
	}
	if v, ok := p["task_status"].(float64); ok {
		t.TaskStatus = TaskStatus(int(v))
	} else {
		t.TaskStatus = TaskStatusQueued
	}
	if v, ok := p["image_url"].(string); ok {
		t.ImageURL = v
	}
	if v, ok := p["video_url"].(string); ok {
		t.VideoURL = v
	}
	if v, ok := p["audio_url"].(string); ok {
		t.AudioURL = v
	}
	if v, ok := p["request_id"].(string); ok {
		t.RequestID = v
	}
	if v, ok := p["task_type"].(string); ok {
		t.TaskType = v
	}
	if v, ok := p["model_id"].(string); ok {
		t.ModelID = v
	}
	if v, ok := p["credits"].(float64); ok {
		t.Credits = int(v)
	}
	if v, ok := p["created_at"].(float64); ok {
		t.CreatedAt = int64(v)
	}
	if v, ok := p["msg"].(string); ok {
		t.Msg = v
	}
	return t
}

func stringOr(v any, fallback string) string {
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	return fallback
}

func intOr(v any, fallback int) int {
	if f, ok := v.(float64); ok {
		return int(f)
	}
	return fallback
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

var _ error = (*Error)(nil)

// ErrUnauthorized is returned when the API rejects the key.
var ErrUnauthorized = errors.New("unauthorized")
