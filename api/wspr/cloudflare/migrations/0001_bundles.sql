CREATE TABLE IF NOT EXISTS edge_bundles (
  lookup_hash TEXT PRIMARY KEY,
  key_id TEXT,
  version INTEGER NOT NULL DEFAULT 0,
  fenced_version INTEGER NOT NULL DEFAULT 0,
  revoked INTEGER NOT NULL DEFAULT 0,
  nonce TEXT,
  ciphertext TEXT,
  updated_at TEXT NOT NULL
);
