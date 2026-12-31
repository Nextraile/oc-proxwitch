package gateway

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
)

const overflowPrefixLimit = 64 * 1024

var (
	modelJSONPattern  = regexp.MustCompile(`"model"\s*:\s*"([^"]*)"`)
	streamJSONPattern = regexp.MustCompile(`"stream"\s*:\s*true`)
)

type requestBody struct {
	buffered      []byte
	prefix        []byte
	stream        io.Reader
	size          int64
	contentLength int64
	overflow      bool
}

// readRequestBody enforces the R21 buffering limit. Bodies up to maxBytes are
// buffered for retry; larger bodies are streamed with a small prefix peek.
func readRequestBody(r *http.Request, maxBytes int64) (*requestBody, error) {
	if r.Body == nil || r.Body == http.NoBody {
		return &requestBody{}, nil
	}
	if maxBytes > 0 && r.ContentLength > maxBytes {
		prefix := make([]byte, 0, overflowPrefixLimit)
		buf := make([]byte, 32*1024)
		for len(prefix) < overflowPrefixLimit {
			want := overflowPrefixLimit - len(prefix)
			if want > len(buf) {
				want = len(buf)
			}
			n, err := r.Body.Read(buf[:want])
			if n > 0 {
				prefix = append(prefix, buf[:n]...)
			}
			if err != nil {
				if err == io.EOF {
					if int64(len(prefix)) <= maxBytes || maxBytes <= 0 {
						return &requestBody{buffered: prefix, size: int64(len(prefix))}, nil
					}
					return &requestBody{
						prefix:        prefix,
						stream:        io.MultiReader(bytes.NewReader(prefix)),
						size:          int64(len(prefix)),
						contentLength: int64(len(prefix)),
						overflow:      true,
					}, nil
				}
				return nil, err
			}
			if len(prefix) >= overflowPrefixLimit {
				break
			}
		}
		return &requestBody{
			prefix:        prefix,
			stream:        io.MultiReader(bytes.NewReader(prefix), r.Body),
			size:          r.ContentLength,
			contentLength: r.ContentLength,
			overflow:      true,
		}, nil
	}

	var reader io.Reader = r.Body
	if maxBytes > 0 {
		reader = io.LimitReader(r.Body, maxBytes+1)
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, reader); err != nil {
		return nil, err
	}
	data := buf.Bytes()
	if maxBytes > 0 && int64(len(data)) > maxBytes {
		return &requestBody{
			prefix:        data,
			stream:        io.MultiReader(bytes.NewReader(data), r.Body),
			size:          int64(len(data)),
			contentLength: 0,
			overflow:      true,
		}, nil
	}
	return &requestBody{buffered: data, size: int64(len(data)), contentLength: int64(len(data))}, nil
}

func (b *requestBody) readerForAttempt() (io.Reader, int64) {
	if b.overflow {
		return b.stream, b.contentLength
	}
	return bytes.NewReader(b.buffered), int64(len(b.buffered))
}

func (b *requestBody) inspectJSON() (model string, streamRequested bool) {
	if !b.overflow {
		if len(b.buffered) == 0 {
			return "", false
		}
		var payload map[string]any
		if err := json.Unmarshal(b.buffered, &payload); err != nil {
			return extractModelFromPrefix(b.buffered), streamJSONPattern.Match(b.buffered)
		}
		if value, ok := payload["model"].(string); ok {
			model = value
		}
		if value, ok := payload["stream"].(bool); ok {
			streamRequested = value
		}
		return model, streamRequested
	}
	return extractModelFromPrefix(b.prefix), streamJSONPattern.Match(b.prefix)
}

func extractModelFromPrefix(data []byte) string {
	match := modelJSONPattern.FindSubmatch(data)
	if match == nil {
		return ""
	}
	return string(match[1])
}
