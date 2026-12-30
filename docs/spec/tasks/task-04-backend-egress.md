# Task 04 — Backend egress

**Depends on:** Task 1

## Deliverables
- `internal/egress/egress.go` — `Provider` interface:
  ```go
  type Provider interface {
      Name() string
      Obtain(ctx context.Context) (ip string, err error)
  }
  ```
- `internal/egress/warp/warp.go` — WARP adapter running `warp-cli` sequence + verifying IP changed
- `internal/egress/manual/manual.go` — manual adapter reading `proxies.txt` + rotating round-robin
- `internal/egress/warp/warp_test.go` — fake `warp-cli` on PATH
- `internal/egress/manual/manual_test.go`

## Acceptance Criteria
- `go test ./internal/egress/...` passes
- WARP adapter returns error if IP unchanged (R2 verification happens in rotation, but adapter must report)
- Manual adapter returns candidates in round-robin order
- `Provider.Name()` returns `"warp"` or `"manual"`
