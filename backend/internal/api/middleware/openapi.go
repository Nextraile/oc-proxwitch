package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/getkin/kin-openapi/openapi3filter"
	oapimiddleware "github.com/oapi-codegen/nethttp-middleware"

	"rotator/backend/internal/api/jsonapi"
	"rotator/backend/internal/api/openapi"
)

func init() {
	openapi3filter.RegisterBodyDecoder(jsonapi.MediaType, openapi3filter.JSONBodyDecoder)
}

// OpenAPIValidator returns request validation middleware generated from the
// embedded api/openapi.yaml specification.
func OpenAPIValidator() (func(http.Handler) http.Handler, error) {
	spec, err := openapi.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("load embedded OpenAPI spec: %w", err)
	}
	return oapimiddleware.OapiRequestValidatorWithOptions(spec, &oapimiddleware.Options{
		DoNotValidateServers: true,
		ErrorHandlerWithOpts: writeValidationError,
	}), nil
}

func writeValidationError(_ context.Context, err error, w http.ResponseWriter, _ *http.Request, opts oapimiddleware.ErrorHandlerOpts) {
	status := opts.StatusCode
	if status < 400 || status > 599 {
		status = http.StatusBadRequest
	}
	title := http.StatusText(status)
	if title == "" {
		title = "Request validation failed"
	}
	w.Header().Set("Content-Type", jsonapi.MediaType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(jsonapi.ErrorDocument(jsonapi.ErrorObject{
		Status: strconv.Itoa(status),
		Code:   "invalid_request",
		Title:  title,
		Detail: err.Error(),
	}))
}
