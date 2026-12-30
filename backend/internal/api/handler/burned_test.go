package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"rotator/backend/internal/api/jsonapi"
	"rotator/backend/internal/domain"
)

type burnedListResponse struct {
	Data []struct {
		ID         string         `json:"id"`
		Type       string         `json:"type"`
		Attributes map[string]any `json:"attributes"`
	} `json:"data"`
	Links map[string]any `json:"links"`
	Meta  struct {
		Total int `json:"total"`
	} `json:"meta"`
}

func TestBurnedIPListFilterAndGetContract(t *testing.T) {
	env := newTestEnv(t, testEnvOptions{})
	ctx := context.Background()
	if err := env.registry.Burn(ctx, "203.0.113.42", domain.BurnReasonQuotaExceeded); err != nil {
		t.Fatalf("Burn() error = %v", err)
	}
	if err := env.registry.Burn(ctx, "2001:db8::1", domain.BurnReasonTimeout); err != nil {
		t.Fatalf("Burn() error = %v", err)
	}

	rec, req := env.do(t, http.MethodGet, "/api/v1/burned-ips", "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != jsonapi.MediaType {
		t.Fatalf("Content-Type = %q, want %q", got, jsonapi.MediaType)
	}
	var list burnedListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Data) != 2 || list.Meta.Total != 2 {
		t.Fatalf("list data/total = %d/%d, want 2/2", len(list.Data), list.Meta.Total)
	}
	if list.Links["self"] == nil || list.Links["self"] == "" {
		t.Fatalf("links.self = %v, want non-empty", list.Links["self"])
	}
	for _, item := range list.Data {
		if item.Type != "burned-ip" || item.ID == "" {
			t.Fatalf("resource = %+v", item)
		}
	}

	rec, req = env.do(t, http.MethodGet, "/api/v1/burned-ips?filter%5Breason%5D=timeout", "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusOK {
		t.Fatalf("filtered list status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	list = burnedListResponse{}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode filtered list: %v", err)
	}
	if len(list.Data) != 1 || list.Data[0].ID != "2001:db8::1" || list.Meta.Total != 1 {
		t.Fatalf("filtered data = %+v", list.Data)
	}
	if list.Data[0].Attributes["reason"] != "timeout" {
		t.Fatalf("reason = %v, want timeout", list.Data[0].Attributes["reason"])
	}
	if list.Data[0].Attributes["remaining-ttl-seconds"] != float64(120) {
		t.Fatalf("remaining-ttl-seconds = %v, want 120", list.Data[0].Attributes["remaining-ttl-seconds"])
	}

	rec, req = env.do(t, http.MethodGet, "/api/v1/burned-ips/2001%3Adb8%3A%3A1", "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var doc struct {
		Data struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode document: %v", err)
	}
	if doc.Data.ID != "2001:db8::1" || doc.Data.Type != "burned-ip" {
		t.Fatalf("document = %+v", doc.Data)
	}

	rec, req = env.do(t, http.MethodGet, "/api/v1/burned-ips/203.0.113.99", "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d, want 404: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != jsonapi.MediaType {
		t.Fatalf("missing Content-Type = %q, want %q", got, jsonapi.MediaType)
	}
	var errDoc struct {
		Errors []struct {
			Status string `json:"status"`
			Code   string `json:"code"`
			Title  string `json:"title"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &errDoc); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if len(errDoc.Errors) != 1 || errDoc.Errors[0].Status != "404" || errDoc.Errors[0].Code != "not_found" {
		t.Fatalf("errors = %+v", errDoc.Errors)
	}
}

func TestPurgeBurnedIPsByReasonContract(t *testing.T) {
	env := newTestEnv(t, testEnvOptions{})
	ctx := context.Background()
	if err := env.registry.Burn(ctx, "203.0.113.10", domain.BurnReasonQuotaExceeded); err != nil {
		t.Fatalf("Burn() error = %v", err)
	}
	if err := env.registry.Burn(ctx, "203.0.113.11", domain.BurnReasonTimeout); err != nil {
		t.Fatalf("Burn() error = %v", err)
	}

	rec, req := env.do(t, http.MethodDelete, "/api/v1/burned-ips?filter%5Breason%5D=timeout", "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("purge by reason status = %d, want 204: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(env.metrics.String(), `rotator_burned_purged_total{source="manual"} 1`) {
		t.Fatalf("metrics = %s, want manual purge count 1", env.metrics.String())
	}

	rec, req = env.do(t, http.MethodGet, "/api/v1/burned-ips", "")
	assertResponseContract(t, req, rec)
	var list burnedListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Data) != 1 || list.Data[0].ID != "203.0.113.10" || list.Meta.Total != 1 {
		t.Fatalf("list after reason purge = %+v, want only quota entry", list.Data)
	}
}

func TestBurnedIPDeleteContract(t *testing.T) {
	env := newTestEnv(t, testEnvOptions{})
	ctx := context.Background()
	for _, ip := range []domain.IP{"203.0.113.1", "203.0.113.2"} {
		if err := env.registry.Burn(ctx, ip, domain.BurnReasonQuotaExceeded); err != nil {
			t.Fatalf("Burn() error = %v", err)
		}
	}

	rec, req := env.do(t, http.MethodDelete, "/api/v1/burned-ips/203.0.113.1", "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete item status = %d, want 204: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(env.metrics.String(), `rotator_burned_purged_total{source="manual"} 1`) {
		t.Fatalf("metrics = %s, want manual purge count 1", env.metrics.String())
	}

	rec, req = env.do(t, http.MethodDelete, "/api/v1/burned-ips/203.0.113.1", "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing status = %d, want 404", rec.Code)
	}

	rec, req = env.do(t, http.MethodDelete, "/api/v1/burned-ips", "")
	assertResponseContract(t, req, rec)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete all status = %d, want 204: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(env.metrics.String(), `rotator_burned_purged_total{source="manual"} 2`) {
		t.Fatalf("metrics = %s, want manual purge count 2", env.metrics.String())
	}

	rec, req = env.do(t, http.MethodGet, "/api/v1/burned-ips", "")
	assertResponseContract(t, req, rec)
	var list burnedListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Data) != 0 || list.Meta.Total != 0 {
		t.Fatalf("list after purge = %+v, want empty", list)
	}
}
