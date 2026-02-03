package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

func handleSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req SendRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// Validate required fields
	if req.URL == "" {
		http.Error(w, "url is required", http.StatusBadRequest)
		return
	}

	// Set defaults
	if req.MaxRetries == 0 {
		req.MaxRetries = 5
	}
	if req.TimeoutMs == 0 {
		req.TimeoutMs = 5000
	}

	// Serialize payload
	payloadJSON, err := json.Marshal(req.Payload)
	if err != nil {
		http.Error(w, "Invalid payload", http.StatusBadRequest)
		return
	}

	// Create webhook record
	id := uuid.New().String()
	_, err = db.Exec(`
		INSERT INTO webhooks (id, url, payload, signature_secret, max_retries, timeout_ms)
		VALUES (?, ?, ?, ?, ?, ?)
	`, id, req.URL, string(payloadJSON), req.SignatureSecret, req.MaxRetries, req.TimeoutMs)

	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{
		"id":      id,
		"status":  "pending",
		"message": "Webhook queued for delivery",
	})
}

func handleGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Extract ID from path
	id := strings.TrimPrefix(r.URL.Path, "/webhooks/")
	if id == "" {
		// List webhooks
		handleList(w, r)
		return
	}

	// Get single webhook
	var wh Webhook
	var deliveredAt sql.NullTime

	err := db.QueryRow(`
		SELECT id, url, payload, signature_secret, status, attempts, max_retries, 
		       timeout_ms, last_error, last_response_status, last_response_body,
		       created_at, next_retry_at, delivered_at
		FROM webhooks WHERE id = ?
	`, id).Scan(
		&wh.ID, &wh.URL, &wh.Payload, &wh.SignatureSecret, &wh.Status,
		&wh.Attempts, &wh.MaxRetries, &wh.TimeoutMs, &wh.LastError,
		&wh.LastResponseStatus, &wh.LastResponseBody, &wh.CreatedAt,
		&wh.NextRetryAt, &deliveredAt,
	)

	if err == sql.ErrNoRows {
		http.Error(w, "Webhook not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	if deliveredAt.Valid {
		wh.DeliveredAt = &deliveredAt.Time
	}

	json.NewEncoder(w).Encode(wh)
}

func handleList(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	limit := r.URL.Query().Get("limit")
	if limit == "" {
		limit = "50"
	}

	query := "SELECT id, url, status, attempts, created_at, delivered_at FROM webhooks"
	args := []interface{}{}

	if status != "" {
		query += " WHERE status = ?"
		args = append(args, status)
	}

	query += " ORDER BY created_at DESC LIMIT ?"
	args = append(args, limit)

	rows, err := db.Query(query, args...)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	webhooks := []map[string]interface{}{}
	for rows.Next() {
		var id, url, status string
		var attempts int
		var createdAt time.Time
		var deliveredAt sql.NullTime

		if err := rows.Scan(&id, &url, &status, &attempts, &createdAt, &deliveredAt); err != nil {
			continue
		}

		wh := map[string]interface{}{
			"id":         id,
			"url":        url,
			"status":     status,
			"attempts":   attempts,
			"created_at": createdAt,
		}

		if deliveredAt.Valid {
			wh["delivered_at"] = deliveredAt.Time
		}

		webhooks = append(webhooks, wh)
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"webhooks": webhooks,
		"count":    len(webhooks),
	})
}
