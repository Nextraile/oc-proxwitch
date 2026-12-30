# Timeout Flow with Exponential Backoff

```mermaid
flowchart TD
    A[Request timeout] --> B[Retry with same IP<br/>wait backoff]
    B --> C{Success?}
    C -- Yes --> D[Done<br/>IP not burned]
    C -- No --> E{Max attempts?}
    E -- No --> F[Next backoff<br/>2x multiplier]
    F --> B
    E -- Yes --> G[Mark IP burned<br/>reason timeout]
    G --> H[Trigger rotation R13]
```
