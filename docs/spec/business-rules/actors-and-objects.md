# Actors and Business Objects

| Object | Role |
| :--- | :--- |
| **Gateway** | Single entry point (OpenAI-compatible) where clients send requests; holds the response, so it can read status codes |
| **Operator** | Decides when to rotate and which IP is active |
| **Active IP** | The single egress IP currently in use; nullable during initialization |
| **Candidate IP** | An IP from an egress source that is not yet active |
| **Burn List** | Records of IPs that must not be used until their TTL expires |
| **Egress Source** | Where the operator obtains new IPs (Cloudflare WARP / manual proxy list) |
| **Trigger** | An event that causes the operator to consider rotation |
