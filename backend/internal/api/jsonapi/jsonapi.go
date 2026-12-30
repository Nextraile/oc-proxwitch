package jsonapi

// MediaType is the JSON:API media type used by resource endpoints.
const MediaType = "application/vnd.api+json"

// PaginationLinks matches the OpenAPI PaginationLinks schema.
type PaginationLinks struct {
	Self  string  `json:"self"`
	First string  `json:"first,omitempty"`
	Prev  *string `json:"prev,omitempty"`
	Next  *string `json:"next,omitempty"`
	Last  string  `json:"last,omitempty"`
}

// ListMeta matches the OpenAPI ListMeta schema.
type ListMeta struct {
	Total int `json:"total"`
}

// ErrorSource identifies the source of a JSON:API error object.
type ErrorSource struct {
	Pointer   string `json:"pointer,omitempty"`
	Parameter string `json:"parameter,omitempty"`
	Header    string `json:"header,omitempty"`
}

// ErrorObject matches the OpenAPI ErrorObject schema.
type ErrorObject struct {
	ID     string         `json:"id,omitempty"`
	Status string         `json:"status"`
	Code   string         `json:"code,omitempty"`
	Title  string         `json:"title"`
	Detail string         `json:"detail,omitempty"`
	Source *ErrorSource   `json:"source,omitempty"`
	Meta   map[string]any `json:"meta,omitempty"`
}

// Document wraps a resource or resources in a JSON:API data envelope.
func Document(data any) map[string]any {
	return map[string]any{"data": data}
}

// ListDocument wraps collection data with pagination links and total metadata.
func ListDocument(data any, links PaginationLinks, total int) map[string]any {
	return map[string]any{
		"data":  data,
		"links": links,
		"meta":  ListMeta{Total: total},
	}
}

// ErrorDocument wraps one or more error objects in a JSON:API error envelope.
func ErrorDocument(errors ...ErrorObject) map[string]any {
	if errors == nil {
		errors = []ErrorObject{}
	}
	return map[string]any{"errors": errors}
}
