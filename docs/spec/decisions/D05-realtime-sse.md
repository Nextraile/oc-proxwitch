# D05 — Real-time: SSE over WebSocket

## Context

Dashboard needs live updates for rotation progress and TTL countdown.

## Options

WebSocket, SSE, polling.

## Decision

SSE.

## Rationale

One-way (server → client); native `EventSource` in browser; native `http.Flusher` in Go; auto-reconnect built in. WebSocket would add complexity for no benefit.
