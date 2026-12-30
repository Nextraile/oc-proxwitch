# IP and Rotation

**R1. Single active IP at a time.**
The operator has exactly one active egress IP. Rotation changes the global IP, not per-request.

**R2. A candidate IP is valid only if it satisfies two conditions:**
- (a) it is not in the burn list (unexpired), and
- (b) it differs from the current active IP.

Both conditions are treated **equally** — a candidate failing either condition is considered an *invalid candidate* and the search continues. The reason (`burned` vs `unchanged`) is recorded in metrics for observability only, not to differentiate behavior.

**R3. In-flight requests are not moved to a new IP, unless the old IP is detected invalid mid-process.**
If the old IP is still valid, in-flight requests (e.g., streaming) finish with the old IP. If the old IP is detected invalid mid-process (connection drop, timeout, 429 mid-stream), the request may continue with the new IP.

**R4. Rotation is serial.**
No two rotations may occur concurrently.
