package gateway

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"sync"

	fhttp "github.com/bogdanfinn/fhttp"

	"rotator/backend/internal/rotation"
)

// streamResponse sends an SSE response to the client. It returns started=false
// with an error when no bytes have been written yet, so the caller may retry.
func (g *Gateway) streamResponse(
	ctx context.Context,
	w http.ResponseWriter,
	resp *fhttp.Response,
	lease rotation.Lease,
	plan *RequestPlan,
) (bool, error) {
	reader := bufio.NewReader(resp.Body)
	if _, err := reader.Peek(1); err != nil {
		return false, err
	}

	g.engine.StreamStarted()
	var finishOnce sync.Once
	finishStream := func() { finishOnce.Do(g.engine.StreamFinished) }
	defer finishStream()

	copySuccessHeaders(w.Header(), resp.Header)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(resp.StatusCode)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}

	buf := make([]byte, 32*1024)
	for {
		n, readErr := reader.Read(buf)
		if n > 0 {
			if _, writeErr := w.Write(buf[:n]); writeErr != nil {
				return true, nil
			}
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return true, nil
			}
			finishStream()
			reason := classifyGatewayError(readErr)
			g.logAttemptError(ctx, lease, plan, reason, readErr)
			g.burnAndRotate(ctx, lease.IP, reason)
			_ = resp.Body.Close()
			panic(http.ErrAbortHandler)
		}
	}
}
