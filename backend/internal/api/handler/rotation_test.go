package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"rotator/backend/internal/api/jsonapi"
	"rotator/backend/internal/domain"
	"rotator/backend/internal/rotation"
)

type gatedEgress struct {
	started     chan struct{}
	releaseCh   chan struct{}
	startOnce   sync.Once
	releaseOnce sync.Once
	ip          string
}

func newGatedEgress(ip string) *gatedEgress {
	return &gatedEgress{
		started:   make(chan struct{}),
		releaseCh: make(chan struct{}),
		ip:        ip,
	}
}

func (g *gatedEgress) Acquire(ctx context.Context) (rotation.Lease, error) {
	g.startOnce.Do(func() { close(g.started) })
	select {
	case <-g.releaseCh:
		return rotation.Lease{IP: g.ip, Close: func() error { return nil }}, nil
	case <-ctx.Done():
		return rotation.Lease{}, ctx.Err()
	}
}

func (g *gatedEgress) Release() {
	g.releaseOnce.Do(func() { close(g.releaseCh) })
}

type rotationDocument struct {
	Data struct {
		ID         string         `json:"id"`
		Type       string         `json:"type"`
		Attributes map[string]any `json:"attributes"`
	} `json:"data"`
}

func TestCreateRotationBurnCurrentAndConflictContract(t *testing.T) {
	active := domain.IP("203.0.113.1")
	egress := newGatedEgress("203.0.113.50")
	env := newTestEnv(t, testEnvOptions{egress: egress, activeIP: &active})
	defer egress.Release()

	body := `{"data":{"type":"rotations","attributes":{"trigger":"manual","burn-current":true,"note":"confirmed bad IP"}}}`
	rec, req := env.do(t, http.MethodPost, "/api/v1/rotations", body)
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("create status = %d, want 202: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != jsonapi.MediaType {
		t.Fatalf("Content-Type = %q, want %q", got, jsonapi.MediaType)
	}
	var created rotationDocument
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created rotation: %v", err)
	}
	if created.Data.ID == "" || created.Data.Type != "rotations" {
		t.Fatalf("created resource = %+v", created.Data)
	}
	if got := rec.Header().Get("Location"); got != "/api/v1/rotations/"+created.Data.ID {
		t.Fatalf("Location = %q, want /api/v1/rotations/%s", got, created.Data.ID)
	}
	if created.Data.Attributes["status"] != "pending" || created.Data.Attributes["trigger"] != "manual" {
		t.Fatalf("created attributes = %v", created.Data.Attributes)
	}
	if created.Data.Attributes["note"] != "confirmed bad IP" {
		t.Fatalf("note = %v, want confirmed bad IP", created.Data.Attributes["note"])
	}

	rec, req = env.do(t, http.MethodPost, "/api/v1/rotations", body)
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	var conflict struct {
		Errors []struct {
			Status string         `json:"status"`
			Code   string         `json:"code"`
			Title  string         `json:"title"`
			Meta   map[string]any `json:"meta"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &conflict); err != nil {
		t.Fatalf("decode conflict: %v", err)
	}
	if len(conflict.Errors) != 1 || conflict.Errors[0].Status != "409" ||
		conflict.Errors[0].Code != "rotation_conflict" {
		t.Fatalf("conflict errors = %+v", conflict.Errors)
	}
	if conflict.Errors[0].Meta["current-rotation-id"] != created.Data.ID {
		t.Fatalf("meta.current-rotation-id = %v, want %s",
			conflict.Errors[0].Meta["current-rotation-id"], created.Data.ID)
	}

	rec, req = env.do(t, http.MethodGet, "/api/v1/burned-ips?filter%5Breason%5D=manual", "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusOK {
		t.Fatalf("burned list status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var burned burnedListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &burned); err != nil {
		t.Fatalf("decode burned list: %v", err)
	}
	if len(burned.Data) != 1 || burned.Data[0].ID != "203.0.113.1" ||
		burned.Data[0].Attributes["reason"] != "manual" {
		t.Fatalf("burned list = %+v, want old IP burned manually", burned.Data)
	}

	egress.Release()
	completed, err := env.engine.WaitForCompletion(context.Background(), created.Data.ID, 2*time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if completed.Status != domain.RotationStatusSucceeded || completed.ActiveIPAfter == nil ||
		*completed.ActiveIPAfter != "203.0.113.50" {
		t.Fatalf("completed rotation = %+v", completed)
	}

	rec, req = env.do(t, http.MethodGet, "/api/v1/rotations/"+created.Data.ID, "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusOK {
		t.Fatalf("get rotation status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var got rotationDocument
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode rotation: %v", err)
	}
	if got.Data.Attributes["status"] != "succeeded" ||
		got.Data.Attributes["active-ip-before"] != "203.0.113.1" ||
		got.Data.Attributes["active-ip-after"] != "203.0.113.50" ||
		got.Data.Attributes["note"] != "confirmed bad IP" ||
		got.Data.Attributes["attempts"] != float64(1) {
		t.Fatalf("rotation attributes = %v", got.Data.Attributes)
	}

	rec, req = env.do(t, http.MethodGet, "/api/v1/status", "")
	assertResponseContract(t, req, rec)
	var status struct {
		Data struct {
			Attributes map[string]any `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.Data.Attributes["active-ip"] != "203.0.113.50" ||
		status.Data.Attributes["searching"] != false ||
		status.Data.Attributes["current-rotation-id"] != nil {
		t.Fatalf("status attributes = %v", status.Data.Attributes)
	}

	rec, req = env.do(t, http.MethodGet, "/api/v1/rotations?filter%5Bstatus%5D=succeeded&page%5Bsize%5D=1", "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusOK {
		t.Fatalf("list rotations status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Data []map[string]any `json:"data"`
		Meta struct {
			Total int `json:"total"`
		} `json:"meta"`
		Links map[string]any `json:"links"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode rotations list: %v", err)
	}
	if len(list.Data) != 1 || list.Meta.Total != 1 || list.Links["self"] == nil {
		t.Fatalf("list = %+v", list)
	}
	if !strings.Contains(env.metrics.String(), `rotator_rotations_total{trigger="manual"} 1`) {
		t.Fatalf("metrics = %s, want manual rotation count 1", env.metrics.String())
	}
}

func TestRotationNotFoundAndInvalidRequestContract(t *testing.T) {
	env := newTestEnv(t, testEnvOptions{})
	rec, req := env.do(t, http.MethodGet, "/api/v1/rotations/8f3c5e2a-9d4b-4c1e-9c7a-2b1d3e4f5a6b", "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing rotation status = %d, want 404: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != jsonapi.MediaType {
		t.Fatalf("Content-Type = %q, want %q", got, jsonapi.MediaType)
	}

	rec, req = env.do(t, http.MethodPost, "/api/v1/rotations",
		`{"data":{"type":"rotations","attributes":{"trigger":"reactive"}}}`)
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid trigger status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != jsonapi.MediaType {
		t.Fatalf("validation Content-Type = %q, want %q", got, jsonapi.MediaType)
	}
}

func TestCreateRotationStreamWaitConflict_R3(t *testing.T) {
	env := newTestEnv(t, testEnvOptions{rotationWaitMax: 20 * time.Millisecond})
	env.engine.StreamStarted()
	defer env.engine.StreamFinished()

	rec, req := env.do(t, http.MethodPost, "/api/v1/rotations",
		`{"data":{"type":"rotations","attributes":{"trigger":"manual","burn-current":false,"note":"stream wait"}}}`)
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusConflict {
		t.Fatalf("create status = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	var conflict struct {
		Errors []struct {
			Status string `json:"status"`
			Code   string `json:"code"`
			Title  string `json:"title"`
			Detail string `json:"detail"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &conflict); err != nil {
		t.Fatalf("decode conflict: %v", err)
	}
	if len(conflict.Errors) != 1 || conflict.Errors[0].Status != "409" ||
		conflict.Errors[0].Code != "rotation_conflict" {
		t.Fatalf("conflict errors = %+v", conflict.Errors)
	}
	if conflict.Errors[0].Detail == "" {
		t.Fatalf("conflict detail = %q, want non-empty", conflict.Errors[0].Detail)
	}
}

func TestCreateRotationFailureCooldown_R22(t *testing.T) {
	env := newTestEnv(t, testEnvOptions{
		egress: egressFunc(func(context.Context) (string, error) {
			return "", errors.New("egress source failed")
		}),
	})
	body := `{"data":{"type":"rotations","attributes":{"trigger":"manual","burn-current":false,"note":"cooldown test"}}}`
	rec, req := env.do(t, http.MethodPost, "/api/v1/rotations", body)
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("first create status = %d, want 202: %s", rec.Code, rec.Body.String())
	}
	var created rotationDocument
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created rotation: %v", err)
	}
	completed, err := env.engine.WaitForCompletion(context.Background(), created.Data.ID, 2*time.Second)
	if err != nil {
		t.Fatalf("WaitForCompletion() error = %v", err)
	}
	if completed.Status != domain.RotationStatusFailed {
		t.Fatalf("first rotation status = %q, want failed", completed.Status)
	}

	rec, req = env.do(t, http.MethodPost, "/api/v1/rotations", body)
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusConflict {
		t.Fatalf("cooldown create status = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	var conflict struct {
		Errors []struct {
			Status string `json:"status"`
			Code   string `json:"code"`
			Detail string `json:"detail"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &conflict); err != nil {
		t.Fatalf("decode conflict: %v", err)
	}
	if len(conflict.Errors) != 1 || conflict.Errors[0].Status != "409" ||
		conflict.Errors[0].Code != "rotation_conflict" || conflict.Errors[0].Detail == "" {
		t.Fatalf("cooldown conflict errors = %+v", conflict.Errors)
	}
}
