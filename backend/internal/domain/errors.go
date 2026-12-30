package domain

import "errors"

var (
	ErrNoValidCandidate      = errors.New("no valid candidate")
	ErrRotationInProgress    = errors.New("rotation already in progress")
	ErrBurned                = errors.New("ip is burned")
	ErrEgressSourceFailed    = errors.New("egress source failed")
	ErrRotationNotFound      = errors.New("rotation not found")
	ErrBurnedIPNotFound      = errors.New("burned ip not found")
	ErrInvalidBurnReason     = errors.New("invalid burn reason")
	ErrInvalidRotationStatus = errors.New("invalid rotation status")
	ErrInvalidTrigger        = errors.New("invalid trigger")
	ErrNoteTooLong           = errors.New("note must be at most 500 characters")
)
