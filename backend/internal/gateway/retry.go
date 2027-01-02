package gateway

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	fhttp "github.com/bogdanfinn/fhttp"

	"rotator/backend/internal/domain"
	"rotator/backend/internal/observability/metrics"
	"rotator/backend/internal/rotation"
)

func (g *Gateway) burnAndRotate(ctx context.Context, ip string, reason domain.BurnReason) error {
	if reason == "" {
		reason = domain.BurnReasonConnectionFailed
	}
	if err := g.engine.BurnAndRotateAsync(ctx, ip, reason); err != nil {
		g.logger.WarnContext(ctx, "gateway burn failed", "ip", ip, "reason", reason, "error", err)
		return err
	}
	return nil
}

func (g *Gateway) logAttemptError(ctx context.Context, lease rotation.Lease, plan *RequestPlan, reason domain.BurnReason, err error) {
	if err == nil {
		return
	}
	g.logger.WarnContext(ctx, "gateway upstream attempt failed",
		"ip", lease.IP,
		"family", plan.Family,
		"profile", plan.ProfileName,
		"reason", reason,
		"error", err.Error(),
	)
}

func (g *Gateway) waitForLease(ctx context.Context) (rotation.Lease, error) {
	lease, err := g.engine.WaitForLease(ctx, g.opts.RotationWaitMax)
	if err == nil {
		g.metrics.IncGatewayRotationWait(metrics.GatewayWaitCompleted)
		return lease, nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		g.metrics.IncGatewayRotationWait(metrics.GatewayWaitTimeout)
	}
	return rotation.Lease{}, err
}

// doWithTimeoutRetry retries timeout failures on the same lease with R16
// exponential backoff. Non-timeout errors are returned after one attempt.
func (g *Gateway) doWithTimeoutRetry(
	ctx context.Context,
	attempt func(context.Context) (*fhttp.Response, func(), error),
) (*fhttp.Response, func(), error) {
	resp, cancel, err := attempt(ctx)
	if err == nil || !rotation.IsTimeoutError(err) {
		return resp, cancel, err
	}
	var retryResp *fhttp.Response
	var retryCancel func()
	retryErr := rotation.RetryTimeout(ctx, rotation.RetryConfig{
		MaxRetries: g.opts.TimeoutRetryMax,
		BaseDelay:  g.opts.TimeoutBackoffBase,
		MaxDelay:   g.opts.TimeoutBackoffMax,
	}, func(attemptCtx context.Context) error {
		r, c, aerr := attempt(attemptCtx)
		if aerr != nil {
			return aerr
		}
		retryResp, retryCancel = r, c
		return nil
	})
	if retryErr != nil {
		return nil, nil, retryErr
	}
	return retryResp, retryCancel, nil
}

func (g *Gateway) shouldProbe(plan *RequestPlan, body *requestBody) bool {
	return !g.opts.DisableProbe && plan.Family != FamilyUnknown && body.size >= g.opts.ProbeThresholdBytes
}

func (g *Gateway) registerAttemptFailure(
	ctx context.Context,
	w http.ResponseWriter,
	lease rotation.Lease,
	reason domain.BurnReason,
	body *requestBody,
	attempts *int,
	probeAttempt bool,
) bool {
	if err := g.burnAndRotate(ctx, lease.IP, reason); err != nil {
		g.metrics.IncGatewayRetry(metrics.GatewayRetryFailed)
		writeServiceUnavailable(w)
		return false
	}
	if !probeAttempt && body.overflow {
		g.metrics.IncGatewayRetry(metrics.GatewayRetryFailed)
		writeServiceUnavailable(w)
		return false
	}
	*attempts++
	if *attempts >= g.opts.MaxRetries {
		g.metrics.IncGatewayRetry(metrics.GatewayRetryFailed)
		writeServiceUnavailable(w)
		return false
	}
	return true
}

func (g *Gateway) handle(
	ctx context.Context,
	w http.ResponseWriter,
	plan *RequestPlan,
	body *requestBody,
	model string,
	streamRequested bool,
	start time.Time,
) {
	attempts := 0
	for {
		lease, err := g.waitForLease(ctx)
		if err != nil {
			if attempts > 0 {
				g.metrics.IncGatewayRetry(metrics.GatewayRetryFailed)
			}
			writeServiceUnavailable(w)
			return
		}
		if err := g.ValidateLease(lease); err != nil {
			source := lease.Source
			if source == "" {
				source = g.opts.EgressSource
			}
			if source == "" {
				source = "unknown"
			}
			g.logger.ErrorContext(ctx, "gateway outbound egress blocked",
				"endpoint", plan.Path,
				"lease_source", source,
			)
			writeDirectEgressBlocked(w)
			return
		}

		if g.shouldProbe(plan, body) {
			probeBody, ok, err := g.forwarder.upstream.buildProbeBody(plan.Family, model, g.opts.ProbeMaxTokens)
			if err != nil {
				g.logger.WarnContext(ctx, "gateway probe build failed", "error", err)
				writeBadGateway(w)
				return
			}
			if ok {
				resp, cancel, err := g.doWithTimeoutRetry(ctx, func(attemptCtx context.Context) (*fhttp.Response, func(), error) {
					return g.forwarder.Do(
						attemptCtx, lease, plan, bytes.NewReader(probeBody), int64(len(probeBody)), g.opts.UpstreamTimeout,
					)
				})
				if err != nil {
					g.metrics.IncGatewayProbe(probeOutcomeForError(err))
					reason := classifyGatewayError(err)
					g.logAttemptError(ctx, lease, plan, reason, err)
					if !g.registerAttemptFailure(ctx, w, lease, reason, body, &attempts, true) {
						return
					}
					continue
				}
				status := resp.StatusCode
				discardResponse(resp, cancel)
				if status >= 400 {
					g.metrics.IncGatewayUpstreamError(statusClass(status))
				}
				if status >= 200 && status < 300 {
					g.metrics.IncGatewayProbe(metrics.GatewayProbeOK)
				} else if status == http.StatusTooManyRequests {
					g.metrics.IncGatewayProbe(metrics.GatewayProbeQuota)
					g.metrics.IncGatewayQuotaExceeded()
					if !g.registerAttemptFailure(ctx, w, lease, domain.BurnReasonQuotaExceeded, body, &attempts, true) {
						return
					}
					continue
				} else {
					g.metrics.IncGatewayProbe(metrics.GatewayProbeUpstream)
					writeServiceUnavailable(w)
					return
				}
			}
		}

		timeout := g.opts.UpstreamTimeout
		if streamRequested {
			timeout = g.opts.StreamTimeout
		}
		var (
			resp    *fhttp.Response
			cancel  func()
			bodyErr error
		)
		if body.overflow {
			reader, length := body.readerForAttempt()
			resp, cancel, bodyErr = g.forwarder.Do(ctx, lease, plan, reader, length, timeout)
		} else {
			resp, cancel, bodyErr = g.doWithTimeoutRetry(ctx, func(attemptCtx context.Context) (*fhttp.Response, func(), error) {
				reader, length := body.readerForAttempt()
				if length == 0 {
					reader = nil
				}
				return g.forwarder.Do(attemptCtx, lease, plan, reader, length, timeout)
			})
		}
		if bodyErr != nil {
			reason := classifyGatewayError(bodyErr)
			g.logAttemptError(ctx, lease, plan, reason, bodyErr)
			if !g.registerAttemptFailure(ctx, w, lease, reason, body, &attempts, false) {
				return
			}
			continue
		}
		if resp.StatusCode >= 400 {
			g.metrics.IncGatewayUpstreamError(statusClass(resp.StatusCode))
		}

		switch responseCategory(resp.StatusCode) {
		case "quota":
			g.metrics.IncGatewayQuotaExceeded()
			discardResponse(resp, cancel)
			if !g.registerAttemptFailure(ctx, w, lease, domain.BurnReasonQuotaExceeded, body, &attempts, false) {
				return
			}
			continue
		case "passthrough":
			writeUpstreamErrorResponse(w, resp, cancel)
			return
		default:
			if isSSE(resp.Header) {
				started, streamErr := func() (bool, error) {
					defer cancel()
					defer func() { _ = resp.Body.Close() }()
					return g.streamResponse(ctx, w, resp, lease, plan, start)
				}()
				if !started {
					if errors.Is(streamErr, io.EOF) {
						writeBadGateway(w)
						return
					}
					reason := classifyGatewayError(streamErr)
					g.logAttemptError(ctx, lease, plan, reason, streamErr)
					if !g.registerAttemptFailure(ctx, w, lease, reason, body, &attempts, false) {
						return
					}
					continue
				}
				if attempts > 0 {
					g.metrics.IncGatewayRetry(metrics.GatewayRetrySuccess)
				}
				return
			}
			payload, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			cancel()
			if readErr != nil {
				reason := classifyGatewayError(readErr)
				g.logAttemptError(ctx, lease, plan, reason, readErr)
				if !g.registerAttemptFailure(ctx, w, lease, reason, body, &attempts, false) {
					return
				}
				continue
			}
			copySuccessHeaders(w.Header(), resp.Header)
			w.WriteHeader(resp.StatusCode)
			if len(payload) > 0 {
				_, _ = w.Write(payload)
			}
			if usage, ok := parseUsageOpenAI(payload); ok {
				g.recordUsage(ctx, lease.IP, plan.Path, model, usage, time.Since(start))
			} else {
				g.logger.DebugContext(ctx, "gateway response has no usage", "endpoint", plan.Path)
			}
			if attempts > 0 {
				g.metrics.IncGatewayRetry(metrics.GatewayRetrySuccess)
			}
			return
		}
	}
}

func writeUpstreamErrorResponse(w http.ResponseWriter, resp *fhttp.Response, cancel func()) {
	defer cancel()
	payload, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		writeBadGateway(w)
		return
	}
	copyErrorHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	if len(payload) > 0 {
		_, _ = w.Write(payload)
	}
}
