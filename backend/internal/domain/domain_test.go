package domain

import (
	"testing"
	"time"
)

func TestBurnReasonEnum(t *testing.T) {
	reasons := []BurnReason{
		BurnReasonQuotaExceeded,
		BurnReasonConnectionFailed,
		BurnReasonTLSFailed,
		BurnReasonTimeout,
		BurnReasonManual,
	}
	want := []string{
		"quota_exceeded",
		"connection_failed",
		"tls_failed",
		"timeout",
		"manual",
	}
	if len(reasons) != len(want) {
		t.Fatalf("burn reasons = %d, want %d", len(reasons), len(want))
	}
	for i, reason := range reasons {
		if string(reason) != want[i] {
			t.Errorf("reason[%d] = %q, want %q", i, reason, want[i])
		}
		if !reason.Valid() {
			t.Errorf("reason %q should be valid", reason)
		}
	}
	if BurnReason("unknown").Valid() {
		t.Error("unknown burn reason should be invalid")
	}
}

func TestBurnReasonTTLDefaults_R7(t *testing.T) {
	cases := map[BurnReason]time.Duration{
		BurnReasonQuotaExceeded:    24 * time.Hour,
		BurnReasonConnectionFailed: 10 * time.Minute,
		BurnReasonTLSFailed:        10 * time.Minute,
		BurnReasonTimeout:          2 * time.Minute,
		BurnReasonManual:           24 * time.Hour,
	}
	for reason, want := range cases {
		if got := reason.TTL(); got != want {
			t.Errorf("%s.TTL() = %v, want %v", reason, got, want)
		}
	}
	if got := BurnReason("unknown").TTL(); got != 0 {
		t.Errorf("unknown.TTL() = %v, want 0", got)
	}
}

func TestRotationStatusEnum(t *testing.T) {
	statuses := []RotationStatus{
		RotationStatusPending,
		RotationStatusSearching,
		RotationStatusSucceeded,
		RotationStatusFailed,
	}
	want := []string{"pending", "searching", "succeeded", "failed"}
	for i, status := range statuses {
		if string(status) != want[i] {
			t.Errorf("status[%d] = %q, want %q", i, status, want[i])
		}
		if !status.Valid() {
			t.Errorf("status %q should be valid", status)
		}
	}
	if RotationStatus("unknown").Valid() {
		t.Error("unknown rotation status should be invalid")
	}
}

func TestTriggerEnum(t *testing.T) {
	if string(TriggerReactive) != "reactive" || !TriggerReactive.Valid() {
		t.Error("invalid reactive trigger")
	}
	if string(TriggerManual) != "manual" || !TriggerManual.Valid() {
		t.Error("invalid manual trigger")
	}
	if Trigger("unknown").Valid() {
		t.Error("unknown trigger should be invalid")
	}
}

func TestRotationErrorCodeEnum(t *testing.T) {
	codes := []RotationErrorCode{
		RotationErrorMaxAttemptsExhausted,
		RotationErrorEgressSourceFailed,
	}
	want := []string{"max_attempts_exhausted", "egress_source_failed"}
	for i, code := range codes {
		if string(code) != want[i] {
			t.Errorf("code[%d] = %q, want %q", i, code, want[i])
		}
		if !code.Valid() {
			t.Errorf("code %q should be valid", code)
		}
	}
	if RotationErrorCode("unknown").Valid() {
		t.Error("unknown rotation error code should be invalid")
	}
	err := RotationError{Code: RotationErrorMaxAttemptsExhausted, Message: "no valid candidate"}
	if err.Error() != "no valid candidate" {
		t.Errorf("Error() = %q, want %q", err.Error(), "no valid candidate")
	}
}

func TestDomainErrorSentinels(t *testing.T) {
	for _, err := range []error{
		ErrNoValidCandidate,
		ErrRotationInProgress,
		ErrBurned,
		ErrEgressSourceFailed,
		ErrRotationNotFound,
		ErrBurnedIPNotFound,
		ErrInvalidBurnReason,
		ErrInvalidRotationStatus,
		ErrInvalidTrigger,
		ErrNoteTooLong,
	} {
		if err == nil {
			t.Error("sentinel error is nil")
		}
	}
}
