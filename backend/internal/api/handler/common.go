package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"rotator/backend/internal/api/jsonapi"
)

type paramError struct {
	parameter string
	detail    string
}

func (e *paramError) Error() string {
	return e.detail
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", jsonapi.MediaType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, title, detail string, source *jsonapi.ErrorSource, meta map[string]any) {
	writeJSON(w, status, jsonapi.ErrorDocument(jsonapi.ErrorObject{
		Status: strconv.Itoa(status),
		Code:   code,
		Title:  title,
		Detail: detail,
		Source: source,
		Meta:   meta,
	}))
}

func writeParamError(w http.ResponseWriter, err *paramError) {
	writeError(w, http.StatusBadRequest, "invalid_parameter", "Invalid parameter", err.detail,
		&jsonapi.ErrorSource{Parameter: err.parameter}, nil)
}

func writeInternalError(w http.ResponseWriter) {
	writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error", "internal server error", nil, nil)
}

func pathParam(r *http.Request, name string) string {
	value := r.PathValue(name)
	if unescaped, err := url.PathUnescape(value); err == nil {
		return unescaped
	}
	return value
}

func parsePagination(q url.Values) (page, size int, err *paramError) {
	page, err = parseIntParam(q, "page[number]", 1, 1, 0)
	if err != nil {
		return 0, 0, err
	}
	size, err = parseIntParam(q, "page[size]", 50, 1, 200)
	if err != nil {
		return 0, 0, err
	}
	return page, size, nil
}

func parseIntParam(q url.Values, name string, fallback, min, max int) (int, *paramError) {
	raw := q.Get(name)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, &paramError{parameter: name, detail: fmt.Sprintf("%s must be an integer", name)}
	}
	if value < min || (max > 0 && value > max) {
		if max > 0 {
			return 0, &paramError{parameter: name, detail: fmt.Sprintf("%s must be between %d and %d", name, min, max)}
		}
		return 0, &paramError{parameter: name, detail: fmt.Sprintf("%s must be at least %d", name, min)}
	}
	return value, nil
}

func parseSortAscending(q url.Values, defaultSort, ascending, descending string) (bool, *paramError) {
	raw := q.Get("sort")
	if raw == "" {
		raw = defaultSort
	}
	switch raw {
	case ascending:
		return true, nil
	case descending:
		return false, nil
	default:
		return false, &paramError{
			parameter: "sort",
			detail:    fmt.Sprintf("sort must be %s or %s", ascending, descending),
		}
	}
}

func pageBounds(total, page, size int) (start, end int) {
	if page > 1 {
		if page-1 > total/size {
			start = total
		} else {
			start = (page - 1) * size
		}
	}
	end = start + size
	if end > total {
		end = total
	}
	return start, end
}

func buildPaginationLinks(r *http.Request, page, size, total int) jsonapi.PaginationLinks {
	pages := 1
	if total > 0 {
		pages = (total + size - 1) / size
	}
	link := func(number int) string {
		q := r.URL.Query()
		q.Set("page[number]", strconv.Itoa(number))
		q.Set("page[size]", strconv.Itoa(size))
		return r.URL.Path + "?" + q.Encode()
	}
	links := jsonapi.PaginationLinks{
		Self:  link(page),
		First: link(1),
		Last:  link(pages),
	}
	if page > 1 {
		prev := link(page - 1)
		links.Prev = &prev
	}
	if page < pages {
		next := link(page + 1)
		links.Next = &next
	}
	return links
}
