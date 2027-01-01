# Database

SQLite with four tables. Migrations live in `backend/migrations/`: `0001_burned_ips.sql`, `0002_rotations.sql`, `0003_model_catalog.sql`, and `0004_token_usage.sql` (the latter two are idempotent).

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

**`model_catalog`**
- `id` TEXT PRIMARY KEY
- `protocol` TEXT
- `metadata_json` TEXT
- `discovered_at` INTEGER (stale rows are marked `0`, not deleted; only `discovered_at>0` is served)

**`token_usage`**
- `id` INTEGER PRIMARY KEY AUTOINCREMENT
- `ip` TEXT, `model` TEXT, `endpoint` TEXT
- `prompt_tokens` INTEGER, `completion_tokens` INTEGER, `total_tokens` INTEGER
- `duration_ms` INTEGER
- `created_at` INTEGER
- Index on `created_at`

Auto-purge runs on a ticker (e.g., every 60s) deleting `burned_ips` rows where `expires_at < now`.
