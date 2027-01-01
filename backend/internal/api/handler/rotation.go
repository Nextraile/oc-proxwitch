package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"unicode/utf8"

	"rotator/backend/internal/api/jsonapi"
	"rotator/backend/internal/api/openapi"
	"rotator/backend/internal/domain"
	"rotator/backend/internal/observability/metrics"
	"rotator/backend/internal/rotation"
)

// RotationEngine is the rotation triggering operation the handler needs.
type RotationEngine interface {
	TriggerWithOptions(ctx context.Context, opts rotation.TriggerOptions) (domain.Rotation, error)
}

// RotationStore is the rotation query operations the handler needs.
type RotationStore interface {
	Get(ctx context.Context, id string) (domain.Rotation, error)
	List(ctx context.Context, filter rotation.ListFilter) ([]domain.Rotation, error)
}

// Burner adds an IP to the burn list.
type Burner interface {
	Burn(ctx context.Context, ip domain.IP, reason domain.BurnReason) error
}

// RotationHandler serves /api/v1/rotations routes.
type RotationHandler struct {
	engine  RotationEngine
	store   RotationStore
	burner  Burner
	metrics *metrics.Metrics
}

// NewRotationHandler creates a rotation handler.
func NewRotationHandler(engine RotationEngine, store RotationStore, burner Burner, m *metrics.Metrics) *RotationHandler {
	return &RotationHandler{engine: engine, store: store, burner: burner, metrics: m}
}

// List handles GET /api/v1/rotations.
func (h *RotationHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status, perr := parseRotationStatus(q)
	if perr != nil {
		writeParamError(w, perr)
		return
	}
	trigger, perr := parseRotationTrigger(q)
	if perr != nil {
		writeParamError(w, perr)
		return
	}
	ascending, perr := parseSortAscending(q, "-started-at", "started-at", "-started-at")
	if perr != nil {
		writeParamError(w, perr)
		return
	}
	page, size, perr := parsePagination(q)
	if perr != nil {
		writeParamError(w, perr)
		return
	}

	rotations, err := h.store.List(r.Context(), rotation.ListFilter{
		Status:  status,
		Trigger: trigger,
	})
	if err != nil {
		if errors.Is(err, domain.ErrInvalidRotationStatus) || errors.Is(err, domain.ErrInvalidTrigger) {
			writeParamError(w, &paramError{parameter: "filter", detail: err.Error()})
			return
		}
		writeInternalError(w)
		return
	}
	if ascending {
		slices.Reverse(rotations)
	}

	total := len(rotations)
	start, end := pageBounds(total, page, size)
	data := make([]openapi.RotationResource, 0, end-start)
	for _, rot := range rotations[start:end] {
		data = append(data, rotationResource(rot))
	}
	writeJSON(w, http.StatusOK, jsonapi.ListDocument(data, buildPaginationLinks(r, page, size, total), total))
}

// Create handles POST /api/v1/rotations.
func (h *RotationHandler) Create(w http.ResponseWriter, r *http.Request) {
	var doc openapi.RotationCreateDocument
	if err := json.NewDecoder(r.Body).Decode(&doc); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Bad Request", err.Error(), nil, nil)
		return
	}
	if doc.Data.Type != "rotations" {
		writeParamError(w, &paramError{parameter: "data.type", detail: "data.type must be rotations"})
		return
	}
	if doc.Data.Attributes.Trigger != openapi.RotationCreateDocumentDataAttributesTriggerManual {
		writeParamError(w, &paramError{parameter: "data.attributes.trigger", detail: "trigger must be manual"})
		return
	}
	note := ""
	if doc.Data.Attributes.Note != nil {
		note = *doc.Data.Attributes.Note
		if utf8.RuneCountInString(note) > 500 {
			writeParamError(w, &paramError{parameter: "data.attributes.note", detail: domain.ErrNoteTooLong.Error()})
			return
		}
	}
	burnCurrent := false
	if doc.Data.Attributes.BurnCurrent != nil {
		burnCurrent = *doc.Data.Attributes.BurnCurrent
	}

	rot, err := h.engine.TriggerWithOptions(r.Context(), rotation.TriggerOptions{
		Trigger: domain.TriggerManual,
		Note:    note,
	})
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrRotationInProgress):
			writeError(w, http.StatusConflict, "rotation_conflict", "Rotation in progress",
				"Another rotation job is currently active.", nil,
				map[string]any{"current-rotation-id": rot.ID})
		case errors.Is(err, rotation.ErrStreamWaitTimeout):
			writeError(w, http.StatusConflict, "rotation_conflict", "Rotation in progress",
				"Rotation timed out waiting for active streams to finish.", nil, nil)
		case errors.Is(err, rotation.ErrFailureCooldown):
			writeError(w, http.StatusConflict, "rotation_conflict", "Rotation in progress",
				"Rotation is in failure cooldown; try again later.", nil, nil)
		case errors.Is(err, domain.ErrNoteTooLong):
			writeParamError(w, &paramError{parameter: "data.attributes.note", detail: err.Error()})
		case errors.Is(err, domain.ErrInvalidTrigger):
			writeParamError(w, &paramError{parameter: "data.attributes.trigger", detail: err.Error()})
		default:
			writeInternalError(w)
		}
		return
	}

	if h.metrics != nil {
		h.metrics.IncRotations(domain.TriggerManual)
	}
	if burnCurrent && rot.ActiveIPBefore != nil {
		if h.burner == nil {
			writeInternalError(w)
			return
		}
		if err := h.burner.Burn(r.Context(), *rot.ActiveIPBefore, domain.BurnReasonManual); err != nil {
			writeInternalError(w)
			return
		}
		if h.metrics != nil {
			h.metrics.IncBurns(domain.BurnReasonManual)
		}
	}

	w.Header().Set("Location", "/api/v1/rotations/"+rot.ID)
	writeJSON(w, http.StatusAccepted, jsonapi.Document(rotationResource(rot)))
}

// Get handles GET /api/v1/rotations/{id}.
func (h *RotationHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	rot, err := h.store.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrRotationNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "Resource not found",
				fmt.Sprintf("No rotation with id %s", id), nil, nil)
			return
		}
		writeInternalError(w)
		return
	}
	writeJSON(w, http.StatusOK, jsonapi.Document(rotationResource(rot)))
}

func parseRotationStatus(q url.Values) (*domain.RotationStatus, *paramError) {
	raw := q.Get("filter[status]")
	if raw == "" {
		return nil, nil
	}
	status := domain.RotationStatus(raw)
	if !status.Valid() {
		return nil, &paramError{
			parameter: "filter[status]",
			detail:    "filter[status] must be one of pending, searching, succeeded, failed",
		}
	}
	return &status, nil
}

func parseRotationTrigger(q url.Values) (*domain.Trigger, *paramError) {
	raw := q.Get("filter[trigger]")
	if raw == "" {
		return nil, nil
	}
	trigger := domain.Trigger(raw)
	if !trigger.Valid() {
		return nil, &paramError{
			parameter: "filter[trigger]",
			detail:    "filter[trigger] must be one of reactive, manual",
		}
	}
	return &trigger, nil
}

func rotationResource(rot domain.Rotation) openapi.RotationResource {
	attributes := &openapi.RotationAttributes{
		Attempts:  rot.Attempts,
		StartedAt: rot.StartedAt.UTC(),
		Status:    openapi.RotationAttributesStatus(rot.Status),
		Trigger:   openapi.RotationAttributesTrigger(rot.Trigger),
	}
	if rot.ActiveIPBefore != nil {
		value := string(*rot.ActiveIPBefore)
		attributes.ActiveIpBefore = &value
	}
	if rot.ActiveIPAfter != nil {
		value := string(*rot.ActiveIPAfter)
		attributes.ActiveIpAfter = &value
	}
	if rot.CompletedAt != nil {
		value := rot.CompletedAt.UTC()
		attributes.CompletedAt = &value
	}
	if rot.Note != "" {
		value := rot.Note
		attributes.Note = &value
	}
	if rot.Error != nil {
		attributes.Error = &openapi.RotationError{
			Code:    openapi.RotationErrorCode(rot.Error.Code),
			Message: rot.Error.Message,
		}
	}
	return openapi.RotationResource{
		Id:         rot.ID,
		Type:       "rotations",
		Attributes: attributes,
	}
}
