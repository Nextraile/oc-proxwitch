# Timeout

**R16. Timeout does not burn the IP immediately.**
When a request times out:
1. The request is retried with the **same IP** using exponential backoff (e.g., 1s → 2s → 4s → 8s).
2. If any retry succeeds → done, the IP is not burned.
3. If all attempts time out → the IP is burned with reason `timeout`, then rotation is triggered (R13).
4. Attempt count and backoff base are **configurable**.
