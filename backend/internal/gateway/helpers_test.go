package gateway

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/rotation"
)

const testUpstreamHost = "http://upstream.test"

func testUpstreamOptions() UpstreamOptions {
	return UpstreamOptions{
		BaseURL:      testUpstreamHost,
		AnthropicURL: testUpstreamHost + "/anthropic/v1/messages",
		ModelsURL:    testUpstreamHost + "/models/v1",
	}
}

type burnRecord struct {
	ip     string
	reason domain.BurnReason
}

type scriptedEngine struct {
	mu             sync.Mutex
	leases         []rotation.Lease
	pos            int
	waits          int
	burns          []burnRecord
	waitErr        error
	burnErr        error
	streamLog      []string
	streamOpen     int
	streamStarts   int
	streamFinishes int
}

func newScriptedEngine(leases ...rotation.Lease) *scriptedEngine {
	return &scriptedEngine{leases: leases}
}

func (e *scriptedEngine) WaitForLease(_ context.Context, _ time.Duration) (rotation.Lease, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.waits++
	if e.waitErr != nil {
		return rotation.Lease{}, e.waitErr
	}
	if len(e.leases) == 0 {
		return rotation.Lease{}, rotation.ErrNoLease
	}
	pos := e.pos
	if pos >= len(e.leases) {
		pos = len(e.leases) - 1
	}
	return e.leases[pos], nil
}

func (e *scriptedEngine) BurnAndRotateAsync(_ context.Context, ip string, reason domain.BurnReason) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.burnErr != nil {
		return e.burnErr
	}
	e.burns = append(e.burns, burnRecord{ip: ip, reason: reason})
	e.streamLog = append(e.streamLog, "burn")
	if e.pos < len(e.leases)-1 {
		e.pos++
	}
	return nil
}

func (e *scriptedEngine) StreamStarted() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.streamOpen++
	e.streamStarts++
	e.streamLog = append(e.streamLog, "start")
}

func (e *scriptedEngine) StreamFinished() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.streamOpen--
	e.streamFinishes++
	e.streamLog = append(e.streamLog, "finish")
}

func (e *scriptedEngine) streamSnapshot() (starts, finishes, open int, log []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	log = make([]string, len(e.streamLog))
	copy(log, e.streamLog)
	return e.streamStarts, e.streamFinishes, e.streamOpen, log
}

func (e *scriptedEngine) burnsSnapshot() []burnRecord {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]burnRecord, len(e.burns))
	copy(out, e.burns)
	return out
}

func (e *scriptedEngine) waitCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.waits
}

func leaseForServer(t *testing.T, ip string, srv *httptest.Server) rotation.Lease {
	t.Helper()
	addr := srv.Listener.Addr().String()
	return rotation.Lease{
		IP: ip,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, addr)
		},
	}
}

type recordedRequest struct {
	Method string
	Path   string
	Body   string
	Header http.Header
}

type upstreamRecorder struct {
	mu   sync.Mutex
	reqs []recordedRequest
}

func (u *upstreamRecorder) add(req recordedRequest) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.reqs = append(u.reqs, req)
	return len(u.reqs)
}

func (u *upstreamRecorder) requests() []recordedRequest {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make([]recordedRequest, len(u.reqs))
	copy(out, u.reqs)
	return out
}

func mustDecodeJSON(t *testing.T, body string) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("invalid JSON body %q: %v", body, err)
	}
	return payload
}

func startBackend(
	t *testing.T,
	respond func(w http.ResponseWriter, req recordedRequest, call int),
) (*httptest.Server, *upstreamRecorder) {
	t.Helper()
	recorder := &upstreamRecorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		req := recordedRequest{
			Method: r.Method,
			Path:   r.URL.Path,
			Body:   string(body),
			Header: r.Header.Clone(),
		}
		call := recorder.add(req)
		respond(w, req, call)
	}))
	t.Cleanup(srv.Close)
	return srv, recorder
}
