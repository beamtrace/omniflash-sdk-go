package omniflash

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type step struct {
	body map[string]any
	code int
}

func newTestServer(t *testing.T, steps ...step) *httptest.Server {
	t.Helper()
	i := 0
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if i >= len(steps) {
			t.Fatalf("unexpected extra request: %s %s", r.Method, r.URL.Path)
		}
		s := steps[i]
		i++
		w.Header().Set("Content-Type", "application/json")
		if s.code != 0 {
			w.WriteHeader(s.code)
		}
		_ = json.NewEncoder(w).Encode(s.body)
	}))
}

func TestCreateTaskReturnsTaskID(t *testing.T) {
	srv := newTestServer(t, step{body: map[string]any{"code": 200, "msg": "ok", "data": map[string]any{"task_id": "abc", "request_id": "r", "credits": 5}}})
	defer srv.Close()
	c := &Client{APIKey: "sk-test", BaseURL: srv.URL, HTTP: srv.Client()}
	task, err := c.CreateTask(context.Background(), CreateTaskInput{ModelID: "seedance-2", Prompt: "x"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if task.TaskID != "abc" || task.TaskStatus != TaskStatusQueued || task.RequestID != "r" {
		t.Fatalf("unexpected task: %+v", task)
	}
}

func TestMissingAPIKey(t *testing.T) {
	if _, err := NewClient(""); err == nil {
		t.Fatal("expected error for missing key")
	}
}

func TestRunPollsToSuccessWithAudio(t *testing.T) {
	srv := newTestServer(t,
		step{body: map[string]any{"code": 200, "msg": "ok", "data": map[string]any{"task_id": "t1", "request_id": "r", "credits": 5}}},
		step{body: map[string]any{"code": 200, "msg": "ok", "data": map[string]any{"task_id": "t1", "task_status": 2}}},
		step{body: map[string]any{"code": 200, "msg": "ok", "data": map[string]any{
			"task_id": "t1", "task_status": 3,
			"video_url": "https://x/y.mp4",
			"audio_url": "https://x/y.mp3",
			"model_id":  "seedance-2",
		}}},
	)
	defer srv.Close()
	c := &Client{APIKey: "sk-test", BaseURL: srv.URL, HTTP: srv.Client()}
	task, err := c.Run(context.Background(), CreateTaskInput{ModelID: "seedance-2", Prompt: "x"}, RunOptions{PollInterval: time.Millisecond, MaxWait: 5 * time.Second})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if task.TaskStatus != TaskStatusSuccess || task.VideoURL != "https://x/y.mp4" || task.AudioURL != "https://x/y.mp3" {
		t.Fatalf("unexpected: %+v", task)
	}
	if task.OutputURL() != "https://x/y.mp4" {
		t.Fatalf("expected video as output, got %q", task.OutputURL())
	}
}

func TestBusinessErrorRaised(t *testing.T) {
	srv := newTestServer(t, step{body: map[string]any{"code": 0, "msg": "insufficient credits"}})
	defer srv.Close()
	c := &Client{APIKey: "sk-test", BaseURL: srv.URL, HTTP: srv.Client()}
	_, err := c.CreateTask(context.Background(), CreateTaskInput{ModelID: "seedance-2", Prompt: "x"})
	if err == nil {
		t.Fatal("expected error")
	}
	e, ok := err.(*Error)
	if !ok || e.Message != "insufficient credits" {
		t.Fatalf("unexpected error: %v", err)
	}
}
