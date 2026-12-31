# D17 — Egress provider returns Lease (IP + DialContext)

## Context

The gateway must route outbound client requests through the active egress path. Knowing only the IP string is insufficient: the provider selects the actual route (WARP TUN interface, WARP local proxy, or a configured HTTP/SOCKS5 proxy), and routing must follow that same path to reach the reported IP. Rotation also needs to release lease resources when the active route is replaced or a candidate is rejected.

## Options

- A. Keep returning an IP string and reconstruct the route elsewhere from configuration.
- B. Return a lease carrying the reported IP, the outbound `DialContext`, and a `Close` function.

## Decision

B. `egress.Provider.Acquire(ctx) (Lease, error)` returns `Lease{IP, DialContext, Close}`. The rotation engine holds the current lease, closes rejected or replaced leases, and exposes `WaitForLease` and `BurnAndRotateAsync` to the data plane.

## Rationale

Routing requires more than an IP; a lease carries the actual routing method used to verify that IP and to send subsequent traffic. Keeping the route and its cleanup together prevents mismatches between a reported IP and the path dialed, and keeps egress-specific transport knowledge inside egress adapters rather than in the gateway.
