# Database

SQLite with two tables:

**`burned_ips`**
- `ip` TEXT PRIMARY KEY
- `reason` TEXT NOT NULL (`quota_exceeded|connection_failed|tls_failed|timeout|manual`)
- `burned_at` INTEGER NOT NULL (unix seconds)
- `expires_at` INTEGER NOT NULL (unix seconds)
- Index on `expires_at` for auto-purge queries

**`rotations`**
- `id` TEXT PRIMARY KEY (UUID)
- `trigger` TEXT NOT NULL (`reactive|manual`)
- `status` TEXT NOT NULL (`pending|searching|succeeded|failed`)
- `attempts` INTEGER NOT NULL DEFAULT 0
- `active_ip_before` TEXT NULL
- `active_ip_after` TEXT NULL
- `started_at` INTEGER NOT NULL
- `completed_at` INTEGER NULL
- `note` TEXT NULL
- `error_code` TEXT NULL
- `error_message` TEXT NULL
- Index on `started_at` for sorting

Auto-purge runs on a ticker (e.g., every 60s) deleting `burned_ips` rows where `expires_at < now`.
