# Rotation Flow

```mermaid
flowchart TD
    A[IP-blamed failure] --> B[Mark old IP as burned]
    B --> C[Start candidate search]
    C --> D{Minimum interval R12 met?}
    D -- No --> E[Wait]
    E --> D
    D -- Yes --> F[Request candidate from egress source]
    F --> G{Candidate burned?}
    G -- Yes --> H[Record metric<br/>Continue search]
    G -- No --> I{Candidate same as active IP?}
    I -- Yes --> J[Record unchanged metric<br/>Continue search]
    I -- No --> K[Valid candidate<br/>Set active IP]
    H --> L{Max attempts R13?}
    J --> L
    L -- No --> C
    L -- Yes --> M[Return failure to client]
    K --> N[Retry user request once<br/>this doubles as validation]
    N --> O{Success?}
    O -- Yes --> P[Done]
    O -- No --> Q[Return to A<br/>with new IP]
```

Note: there is no "probe" step for bodies below `GATEWAY_PROBE_THRESHOLD_BYTES`. Validation occurs in "Retry user request" — a request that is already needed, not an additional one. For large bodies, the R20 probe-first exception applies.
