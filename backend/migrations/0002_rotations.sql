CREATE TABLE IF NOT EXISTS rotations (
    id TEXT PRIMARY KEY,
    trigger TEXT NOT NULL CHECK (trigger IN ('reactive', 'manual')),
    status TEXT NOT NULL CHECK (status IN ('pending', 'searching', 'succeeded', 'failed')),
    attempts INTEGER NOT NULL DEFAULT 0,
    active_ip_before TEXT NULL,
    active_ip_after TEXT NULL,
    started_at INTEGER NOT NULL,
    completed_at INTEGER NULL,
    note TEXT NULL,
    error_code TEXT NULL,
    error_message TEXT NULL
);

CREATE INDEX IF NOT EXISTS idx_rotations_started_at ON rotations (started_at);
