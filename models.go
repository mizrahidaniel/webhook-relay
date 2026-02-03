package main

import "time"

type Webhook struct {
	ID                 string     `json:"id"`
	URL                string     `json:"url"`
	Payload            string     `json:"payload"`
	SignatureSecret    string     `json:"signature_secret,omitempty"`
	Status             string     `json:"status"`
	Attempts           int        `json:"attempts"`
	MaxRetries         int        `json:"max_retries"`
	TimeoutMs          int        `json:"timeout_ms"`
	LastError          string     `json:"last_error,omitempty"`
	LastResponseStatus int        `json:"last_response_status,omitempty"`
	LastResponseBody   string     `json:"last_response_body,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	NextRetryAt        time.Time  `json:"next_retry_at"`
	DeliveredAt        *time.Time `json:"delivered_at,omitempty"`
}

type SendRequest struct {
	URL             string                 `json:"url"`
	Payload         map[string]interface{} `json:"payload"`
	SignatureSecret string                 `json:"signature_secret,omitempty"`
	MaxRetries      int                    `json:"max_retries,omitempty"`
	TimeoutMs       int                    `json:"timeout_ms,omitempty"`
}
