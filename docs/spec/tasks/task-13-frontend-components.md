# Task 13 — Frontend components

**Depends on:** Task 12

## Deliverables
- `frontend/src/lib/components/StatusCard.svelte` — shows active IP, source, uptime, "Rotate now" button
- `frontend/src/lib/components/BurnTable.svelte` — table of burned IPs with TTL countdown, purge per row, purge all
- `frontend/src/lib/components/RotationList.svelte` — recent rotations live-updated
- `frontend/src/lib/components/ActionBar.svelte` — wraps rotate / purge actions

## Acceptance Criteria
- Components render cleanly with empty state (no IP, no burns, no rotations)
- "Rotate now" calls `POST /api/v1/rotations` and shows optimistic state
- Purge buttons call `DELETE` and update store
- TTL countdown visible and decrements
- Components pass basic accessibility (labels, focus states)
