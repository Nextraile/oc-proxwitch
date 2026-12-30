CREATE TABLE IF NOT EXISTS burned_ips (
    ip TEXT PRIMARY KEY,
    reason TEXT NOT NULL CHECK (reason IN ('quota_exceeded', 'connection_failed', 'tls_failed', 'timeout', 'manual')),
    burned_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_burned_ips_expires_at ON burned_ips (expires_at);
