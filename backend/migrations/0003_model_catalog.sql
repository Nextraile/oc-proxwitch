CREATE TABLE IF NOT EXISTS model_catalog (
    id TEXT PRIMARY KEY,
    protocol TEXT,
    metadata_json TEXT,
    discovered_at INTEGER
);
