package jsonapi

import (
	"encoding/json"
	"testing"
)

func decodeJSON(t *testing.T, value any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return decoded
}

func TestDocument(t *testing.T) {
	resource := map[string]any{"id": "current", "type": "status"}
	decoded := decodeJSON(t, Document(resource))
	if len(decoded) != 1 {
		t.Fatalf("Document() fields = %v, want only data", decoded)
	}
	data, ok := decoded["data"].(map[string]any)
	if !ok || data["id"] != "current" || data["type"] != "status" {
		t.Fatalf("Document() data = %v, want resource", decoded["data"])
	}
}

func TestListDocument(t *testing.T) {
	prev := "/api/v1/rotations?page[number]=1&page[size]=2"
	next := "/api/v1/rotations?page[number]=3&page[size]=2"
	links := PaginationLinks{
		Self:  "/api/v1/rotations?page[number]=2&page[size]=2",
		First: "/api/v1/rotations?page[number]=1&page[size]=2",
		Prev:  &prev,
		Next:  &next,
		Last:  "/api/v1/rotations?page[number]=5&page[size]=2",
	}
	data := []map[string]any{{"id": "rotation-1", "type": "rotations"}}

	decoded := decodeJSON(t, ListDocument(data, links, 42))
	if len(decoded) != 3 {
		t.Fatalf("ListDocument() fields = %v, want data, links, meta", decoded)
	}
	if _, ok := decoded["data"].([]any); !ok {
		t.Fatalf("ListDocument() data = %T, want array", decoded["data"])
	}
	linksObj, ok := decoded["links"].(map[string]any)
	if !ok {
		t.Fatalf("ListDocument() links = %T, want object", decoded["links"])
	}
	if linksObj["self"] != links.Self || linksObj["first"] != links.First ||
		linksObj["prev"] != prev || linksObj["next"] != next || linksObj["last"] != links.Last {
		t.Fatalf("ListDocument() links = %v, want %+v", linksObj, links)
	}
	meta, ok := decoded["meta"].(map[string]any)
	if !ok || meta["total"] != float64(42) {
		t.Fatalf("ListDocument() meta = %v, want total 42", decoded["meta"])
	}
}

func TestPaginationLinksOmitsUnsetOptionalFields(t *testing.T) {
	decoded := decodeJSON(t, PaginationLinks{Self: "/self"})
	if len(decoded) != 1 || decoded["self"] != "/self" {
		t.Fatalf("PaginationLinks JSON = %v, want only self", decoded)
	}
}

func TestErrorDocument(t *testing.T) {
	decoded := decodeJSON(t, ErrorDocument(ErrorObject{
		Status: "404",
		Code:   "not_found",
		Title:  "Resource not found",
		Detail: "No rotation with id x",
		Source: &ErrorSource{Parameter: "filter[reason]"},
		Meta:   map[string]any{"current-rotation-id": "rotation-1"},
	}))
	errors, ok := decoded["errors"].([]any)
	if !ok || len(errors) != 1 {
		t.Fatalf("ErrorDocument() errors = %v, want one error", decoded["errors"])
	}
	errObj, ok := errors[0].(map[string]any)
	if !ok {
		t.Fatalf("ErrorDocument() error = %T, want object", errors[0])
	}
	if errObj["status"] != "404" || errObj["title"] != "Resource not found" ||
		errObj["code"] != "not_found" || errObj["detail"] != "No rotation with id x" {
		t.Fatalf("ErrorDocument() error = %v", errObj)
	}
	source, ok := errObj["source"].(map[string]any)
	if !ok || source["parameter"] != "filter[reason]" {
		t.Fatalf("ErrorDocument() source = %v, want parameter", errObj["source"])
	}
	meta, ok := errObj["meta"].(map[string]any)
	if !ok || meta["current-rotation-id"] != "rotation-1" {
		t.Fatalf("ErrorDocument() meta = %v, want current-rotation-id", errObj["meta"])
	}
}

func TestErrorDocumentEmptyErrorsIsArray(t *testing.T) {
	decoded := decodeJSON(t, ErrorDocument())
	errors, ok := decoded["errors"].([]any)
	if !ok || len(errors) != 0 {
		t.Fatalf("ErrorDocument() errors = %#v, want empty array", decoded["errors"])
	}
}
