package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Denberg28/Battery-Pack/internal/storage"
)

func TestAPIEndpointsAndSecurity(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}

	var shutdownCalled atomic.Bool
	srv := New(Config{
		Version: "test-1.0",
		Store:   store,
		OnShutdown: func() {
			shutdownCalled.Store(true)
		},
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Health check
	resp, err := http.Get(ts.URL + "/api/health")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/health failed: status=%v err=%v", resp, err)
	}
	_ = resp.Body.Close()

	// Cross-origin POST must be blocked (CSRF protection)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/projects", bytes.NewBufferString(`{}`))
	req.Header.Set("Origin", "https://malicious.example")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("cross-origin POST error: %v", err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin POST, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// Create project via loopback origin
	payload := `{"name":"API Test 10S3P","spec":{"chemistry":"li-ion","cellFormat":"18650","series":10,"parallel":3,"cellCapacityMah":3000,"cellMaxDischargeA":10,"targetLoadA":20,"peakLoadA":28}}`
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/projects", bytes.NewBufferString(payload))
	req.Header.Set("Origin", "http://127.0.0.1:8080")
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/projects failed: status=%d err=%v", resp.StatusCode, err)
	}
	var created struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
		Evaluation struct {
			TotalCells int `json:"totalCells"`
		} `json:"evaluation"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	_ = resp.Body.Close()
	if created.Evaluation.TotalCells != 30 {
		t.Fatalf("expected 30 total cells, got %d", created.Evaluation.TotalCells)
	}

	// Export -> Import round trip
	expResp, err := http.Get(ts.URL + "/api/export/" + created.Project.ID)
	if err != nil || expResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/export failed: %v", err)
	}
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(expResp.Body)
	_ = expResp.Body.Close()

	impResp, err := http.Post(ts.URL+"/api/import", "application/json", &buf)
	if err != nil || impResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/import failed: status=%v err=%v", impResp.StatusCode, err)
	}
	_ = impResp.Body.Close()

	// Explicit shutdown endpoint triggers callback
	shutResp, err := http.Post(ts.URL+"/api/shutdown", "application/json", nil)
	if err != nil || shutResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/shutdown failed: %v", err)
	}
	_ = shutResp.Body.Close()

	deadline := time.Now().Add(500 * time.Millisecond)
	for !shutdownCalled.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !shutdownCalled.Load() {
		t.Fatalf("expected OnShutdown to be triggered")
	}
}

func TestSSELifecycleAutoExitAndReloadGrace(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}

	shutdownCh := make(chan struct{}, 1)
	srv := New(Config{
		Version:       "test-sse",
		Store:         store,
		AutoExit:      true,
		ShutdownGrace: 120 * time.Millisecond,
		OnShutdown: func() {
			select {
			case shutdownCh <- struct{}{}:
			default:
			}
		},
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Connect client 1 then disconnect (simulating page reload) and reconnect inside grace window
	ctx1, cancel1 := context.WithCancel(context.Background())
	req1, _ := http.NewRequestWithContext(ctx1, http.MethodGet, ts.URL+"/api/lifecycle/stream", nil)
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatalf("SSE connect 1: %v", err)
	}
	cancel1()
	_ = resp1.Body.Close()

	// Reconnect within 40ms (< 120ms grace) -> must NOT shut down
	time.Sleep(40 * time.Millisecond)
	ctx2, cancel2 := context.WithCancel(context.Background())
	req2, _ := http.NewRequestWithContext(ctx2, http.MethodGet, ts.URL+"/api/lifecycle/stream", nil)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("SSE connect 2: %v", err)
	}

	time.Sleep(160 * time.Millisecond)
	select {
	case <-shutdownCh:
		t.Fatalf("server shut down despite active reconnected client")
	default:
	}

	// Now close final window -> must shut down after grace period
	cancel2()
	_ = resp2.Body.Close()

	select {
	case <-shutdownCh:
		// Success
	case <-time.After(600 * time.Millisecond):
		t.Fatalf("expected auto-exit after final SSE client disconnected")
	}
}
