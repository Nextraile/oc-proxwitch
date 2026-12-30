# Manual Rotation Convention

There are no strict business rules for manual rotation. The following conventions are **advisory guidance for users**:

- Endpoint `POST /api/v1/rotations` with `type: rotations`, `trigger: manual`.
- `burn-current` defaults to `false`; set to `true` to burn the old IP with reason `manual`.
- `note` is optional, max 500 chars, stored with the rotation job for audit.
- Manual rotation still follows R2 (valid candidate), R4 (serial), R12 (minimum interval), and R13 (max attempts).
- Recorded in metrics with `trigger="manual"` to distinguish from `trigger="reactive"`.
- Useful for debugging, or when the user knows externally that the current IP is problematic.
