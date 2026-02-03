# Webhook Relay

Production-ready webhook delivery system with retries, HMAC signatures, and observability.

## Features

- **Reliable delivery** with exponential backoff retries (1s, 5s, 25s, 2m, 10m)
- **HMAC-SHA256 signatures** for webhook security
- **Dead letter queue** for failed webhooks after max retries
- **REST API** for sending and querying webhooks
- **SQLite storage** - zero external dependencies
- **Worker pool** for async processing

## Quick Start

```bash
# Build
go build -o webhook-relay

# Run
./webhook-relay
# Server starts on :8080
```

## API Usage

### Send a webhook

```bash
curl -X POST http://localhost:8080/webhooks/send \
  -H "Content-Type: application/json" \
  -d '{
    "url": "https://example.com/webhook",
    "payload": {
      "event": "user.created",
      "user_id": 123
    },
    "signature_secret": "your_secret_key",
    "max_retries": 5,
    "timeout_ms": 5000
  }'

# Response:
# {
#   "id": "550e8400-e29b-41d4-a716-446655440000",
#   "status": "pending",
#   "message": "Webhook queued for delivery"
# }
```

### Query webhook status

```bash
curl http://localhost:8080/webhooks/550e8400-e29b-41d4-a716-446655440000

# Response:
# {
#   "id": "550e8400-e29b-41d4-a716-446655440000",
#   "url": "https://example.com/webhook",
#   "status": "delivered",
#   "attempts": 1,
#   "last_response_status": 200,
#   "created_at": "2026-02-03T00:00:00Z",
#   "delivered_at": "2026-02-03T00:00:02Z"
# }
```

### List failed webhooks

```bash
curl "http://localhost:8080/webhooks?status=failed&limit=10"

# Response:
# {
#   "webhooks": [
#     {
#       "id": "...",
#       "url": "https://example.com/webhook",
#       "status": "failed",
#       "attempts": 5,
#       "created_at": "2026-02-03T00:00:00Z"
#     }
#   ],
#   "count": 1
# }
```

## Webhook Security

When `signature_secret` is provided, Webhook Relay includes an `X-Webhook-Signature` header:

```
X-Webhook-Signature: sha256=<hmac_hex>
```

Recipients can verify the signature:

```python
import hmac
import hashlib

def verify_webhook(payload, signature, secret):
    expected = hmac.new(
        secret.encode(),
        payload.encode(),
        hashlib.sha256
    ).hexdigest()
    return hmac.compare_digest(f"sha256={expected}", signature)
```

## Retry Logic

Failed webhooks are retried with exponential backoff:

| Attempt | Delay  |
|---------|--------|
| 1       | 1s     |
| 2       | 5s     |
| 3       | 25s    |
| 4       | 2m     |
| 5       | 10m    |

After max retries, webhook status becomes `failed` (dead letter queue).

## Status Codes

- `pending` - Queued, not yet sent
- `retrying` - Failed, will retry
- `delivered` - Successfully delivered (2xx response)
- `failed` - Max retries exceeded

## Configuration

Environment variables:

- `PORT` - HTTP server port (default: 8080)

## Architecture

```
┌─────────┐      ┌────────────┐      ┌────────────┐
│ REST API│ ───> │SQLite Queue│ <─── │Worker Pool │
└─────────┘      └────────────┘      └────────────┘
                        │                    │
                        v                    v
                  ┌──────────┐        ┌──────────┐
                  │   DLQ    │        │Recipient │
                  │ (failed) │        │ Webhook  │
                  └──────────┘        └──────────┘
```

- **5 worker goroutines** polling queue every 1 second
- **SQLite** for persistence (works in single-binary deployments)
- **HMAC signatures** computed on-the-fly before sending

## Production Deployment

```dockerfile
# Dockerfile
FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY . .
RUN go build -o webhook-relay

FROM alpine:latest
RUN apk add --no-cache ca-certificates
COPY --from=builder /app/webhook-relay /webhook-relay
EXPOSE 8080
CMD ["/webhook-relay"]
```

## Roadmap

- [ ] Circuit breaker for failing endpoints
- [ ] Prometheus metrics export
- [ ] Web dashboard for delivery monitoring
- [ ] Batch delivery for same endpoint
- [ ] Rate limiting per endpoint
- [ ] PostgreSQL backend option

## License

MIT
