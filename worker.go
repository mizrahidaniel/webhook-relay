package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

func worker() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		processQueue()
	}
}

func processQueue() {
	// Get pending webhooks ready for delivery
	rows, err := db.Query(`
		SELECT id, url, payload, signature_secret, timeout_ms, attempts, max_retries
		FROM webhooks
		WHERE status IN ('pending', 'retrying')
		  AND next_retry_at <= datetime('now')
		LIMIT 10
	`)
	if err != nil {
		log.Printf("Error querying webhooks: %v", err)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var id, url, payload, signatureSecret string
		var timeoutMs, attempts, maxRetries int

		if err := rows.Scan(&id, &url, &payload, &signatureSecret, &timeoutMs, &attempts, &maxRetries); err != nil {
			log.Printf("Error scanning webhook: %v", err)
			continue
		}

		// Deliver webhook
		deliverWebhook(id, url, payload, signatureSecret, timeoutMs, attempts, maxRetries)
	}
}

func deliverWebhook(id, url, payload, signatureSecret string, timeoutMs, attempts, maxRetries int) {
	attempts++

	// Calculate HMAC signature if secret provided
	var signature string
	if signatureSecret != "" {
		mac := hmac.New(sha256.New, []byte(signatureSecret))
		mac.Write([]byte(payload))
		signature = hex.EncodeToString(mac.Sum(nil))
	}

	// Create HTTP request
	req, err := http.NewRequest("POST", url, bytes.NewBufferString(payload))
	if err != nil {
		updateWebhookError(id, attempts, maxRetries, fmt.Sprintf("Invalid URL: %v", err))
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Webhook-Relay/1.0")
	req.Header.Set("X-Webhook-ID", id)
	req.Header.Set("X-Webhook-Timestamp", fmt.Sprintf("%d", time.Now().Unix()))

	if signature != "" {
		req.Header.Set("X-Webhook-Signature", "sha256="+signature)
	}

	// Send request with timeout
	client := &http.Client{
		Timeout: time.Duration(timeoutMs) * time.Millisecond,
	}

	resp, err := client.Do(req)
	if err != nil {
		updateWebhookError(id, attempts, maxRetries, fmt.Sprintf("Request failed: %v", err))
		return
	}
	defer resp.Body.Close()

	// Read response body
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*10)) // Max 10KB

	// Check if successful
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		updateWebhookSuccess(id, resp.StatusCode, string(body))
		log.Printf("✓ Webhook %s delivered to %s (status %d)", id, url, resp.StatusCode)
	} else {
		errMsg := fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(body))
		updateWebhookError(id, attempts, maxRetries, errMsg)
		log.Printf("✗ Webhook %s failed: %s", id, errMsg)
	}
}

func updateWebhookSuccess(id string, statusCode int, body string) {
	_, err := db.Exec(`
		UPDATE webhooks
		SET status = 'delivered',
		    last_response_status = ?,
		    last_response_body = ?,
		    delivered_at = datetime('now')
		WHERE id = ?
	`, statusCode, body, id)

	if err != nil {
		log.Printf("Error updating webhook success: %v", err)
	}
}

func updateWebhookError(id string, attempts, maxRetries int, errorMsg string) {
	// Calculate next retry time (exponential backoff)
	retryDelays := []int{1, 5, 25, 120, 600} // seconds
	var nextRetryDelay int
	if attempts <= len(retryDelays) {
		nextRetryDelay = retryDelays[attempts-1]
	} else {
		nextRetryDelay = 600
	}

	status := "retrying"
	var nextRetryAt sql.NullString

	if attempts >= maxRetries {
		status = "failed"
		nextRetryAt.Valid = false // No more retries
	} else {
		nextRetryAt.Valid = true
		nextRetryAt.String = fmt.Sprintf("datetime('now', '+%d seconds')", nextRetryDelay)
	}

	query := `
		UPDATE webhooks
		SET status = ?,
		    attempts = ?,
		    last_error = ?,
		    next_retry_at = ` + nextRetryAt.String + `
		WHERE id = ?
	`
	if !nextRetryAt.Valid {
		query = `
			UPDATE webhooks
			SET status = ?,
			    attempts = ?,
			    last_error = ?
			WHERE id = ?
		`
	}

	_, err := db.Exec(query, status, attempts, errorMsg, id)
	if err != nil {
		log.Printf("Error updating webhook error: %v", err)
	}
}
