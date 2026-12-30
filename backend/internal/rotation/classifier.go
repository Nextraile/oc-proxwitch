package rotation

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"os"
	"strings"
	"syscall"

	"rotator/backend/internal/domain"
)

// Decision describes how the rotation loop should handle a failed request.
type Decision struct {
	Burn   bool
	Retry  bool
	Reason domain.BurnReason
}

// ClassifyHTTPStatus maps an upstream HTTP status to a burn decision (R5).
func ClassifyHTTPStatus(statusCode int) Decision {
	if statusCode == 429 {
		return Decision{Burn: true, Reason: domain.BurnReasonQuotaExceeded}
	}
	return Decision{}
}

// ClassifyError maps a transport/request error to a burn or retry decision (R5/R16).
func ClassifyError(err error) Decision {
	if err == nil {
		return Decision{}
	}
	if IsTimeoutError(err) {
		return Decision{Retry: true, Reason: domain.BurnReasonTimeout}
	}
	if strings.Contains(err.Error(), "FreeUsageLimitError") {
		return Decision{Burn: true, Reason: domain.BurnReasonQuotaExceeded}
	}
	if isTLSError(err) {
		return Decision{Burn: true, Reason: domain.BurnReasonTLSFailed}
	}
	if isConnectionError(err) {
		return Decision{Burn: true, Reason: domain.BurnReasonConnectionFailed}
	}
	return Decision{}
}

// Classify classifies an error when present, otherwise an HTTP status.
func Classify(statusCode int, err error) Decision {
	if err != nil {
		return ClassifyError(err)
	}
	return ClassifyHTTPStatus(statusCode)
}

// IsTimeoutError reports whether err represents a request timeout.
func IsTimeoutError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func isTLSError(err error) bool {
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &certErr) {
		return true
	}
	var recordErr tls.RecordHeaderError
	if errors.As(err, &recordErr) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "tls:") || strings.Contains(msg, "x509:") || strings.Contains(msg, "tls handshake")
}

func isConnectionError(err error) bool {
	for _, target := range []error{
		syscall.ECONNREFUSED,
		syscall.ECONNRESET,
		syscall.ECONNABORTED,
		syscall.EPIPE,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "broken pipe")
}
