package main

import "database/sql"

func initDB() error {
	schema := `
	CREATE TABLE IF NOT EXISTS webhooks (
		id TEXT PRIMARY KEY,
		url TEXT NOT NULL,
		payload TEXT NOT NULL,
		signature_secret TEXT,
		status TEXT DEFAULT 'pending',
		attempts INTEGER DEFAULT 0,
		max_retries INTEGER DEFAULT 5,
		timeout_ms INTEGER DEFAULT 5000,
		last_error TEXT,
		last_response_status INTEGER,
		last_response_body TEXT,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		next_retry_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		delivered_at DATETIME
	);

	CREATE INDEX IF NOT EXISTS idx_webhooks_status ON webhooks(status);
	CREATE INDEX IF NOT EXISTS idx_webhooks_next_retry ON webhooks(next_retry_at);
	`

	_, err := db.Exec(schema)
	return err
}
