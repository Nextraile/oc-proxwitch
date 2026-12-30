package rotation

import (
	"context"
	"errors"
	"fmt"
	"net"
	"syscall"
	"testing"

	"rotator/backend/internal/domain"
)

func TestClassifyHTTPStatus_R5(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		wantBurn   bool
		wantReason domain.BurnReason
	}{
		{name: "429 quota exceeded", status: 429, wantBurn: true, wantReason: domain.BurnReasonQuotaExceeded},
		{name: "400", status: 400},
		{name: "401", status: 401},
		{name: "403", status: 403},
		{name: "404", status: 404},
		{name: "408", status: 408},
		{name: "500", status: 500},
		{name: "502", status: 502},
		{name: "503", status: 503},
		{name: "200", status: 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyHTTPStatus(tc.status)
			if got.Burn != tc.wantBurn {
				t.Errorf("Burn = %v, want %v", got.Burn, tc.wantBurn)
			}
			if got.Retry {
				t.Errorf("Retry = true, want false")
			}
			if got.Reason != tc.wantReason {
				t.Errorf("Reason = %q, want %q", got.Reason, tc.wantReason)
			}
		})
	}
}

type timeoutNetError struct{}

func (timeoutNetError) Error() string   { return "i/o timeout" }
func (timeoutNetError) Timeout() bool   { return true }
func (timeoutNetError) Temporary() bool { return true }

func TestClassifyError_R5_R16(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantBurn   bool
		wantRetry  bool
		wantReason domain.BurnReason
	}{
		{
			name:       "FreeUsageLimitError",
			err:        errors.New("FreeUsageLimitError: quota exhausted"),
			wantBurn:   true,
			wantReason: domain.BurnReasonQuotaExceeded,
		},
		{
			name:       "connection refused wrapped",
			err:        fmt.Errorf("request failed: %w", syscall.ECONNREFUSED),
			wantBurn:   true,
			wantReason: domain.BurnReasonConnectionFailed,
		},
		{
			name:       "connection reset wrapped",
			err:        fmt.Errorf("request failed: %w", syscall.ECONNRESET),
			wantBurn:   true,
			wantReason: domain.BurnReasonConnectionFailed,
		},
		{
			name:       "tls handshake error",
			err:        errors.New("tls: failed to verify certificate"),
			wantBurn:   true,
			wantReason: domain.BurnReasonTLSFailed,
		},
		{
			name:       "x509 certificate error",
			err:        errors.New("x509: certificate signed by unknown authority"),
			wantBurn:   true,
			wantReason: domain.BurnReasonTLSFailed,
		},
		{
			name:       "context deadline timeout",
			err:        context.DeadlineExceeded,
			wantRetry:  true,
			wantReason: domain.BurnReasonTimeout,
		},
		{
			name:       "net timeout error",
			err:        &net.OpError{Op: "dial", Net: "tcp", Err: timeoutNetError{}},
			wantRetry:  true,
			wantReason: domain.BurnReasonTimeout,
		},
		{
			name: "context canceled is not burned",
			err:  context.Canceled,
		},
		{
			name: "unknown error is not burned",
			err:  errors.New("unexpected upstream failure"),
		},
		{
			name: "nil error",
			err:  nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyError(tc.err)
			if got.Burn != tc.wantBurn {
				t.Errorf("Burn = %v, want %v", got.Burn, tc.wantBurn)
			}
			if got.Retry != tc.wantRetry {
				t.Errorf("Retry = %v, want %v", got.Retry, tc.wantRetry)
			}
			if got.Reason != tc.wantReason {
				t.Errorf("Reason = %q, want %q", got.Reason, tc.wantReason)
			}
		})
	}
}

func TestClassify_PrefersErrorOverStatus(t *testing.T) {
	got := Classify(500, context.DeadlineExceeded)
	if !got.Retry || got.Reason != domain.BurnReasonTimeout {
		t.Fatalf("Classify(status, timeout err) = %+v, want timeout retry", got)
	}
	got = Classify(429, nil)
	if !got.Burn || got.Reason != domain.BurnReasonQuotaExceeded {
		t.Fatalf("Classify(429, nil) = %+v, want quota burn", got)
	}
}
