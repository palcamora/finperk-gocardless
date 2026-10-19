# pkg/gocardless

Shared Go client library for the **GoCardless Bank Account Data API v2** (PSD2 / Open Banking), used by Finperk's `backend-api` and `backend-worker`.

## Features

- **Shared Token Management**: Supports selectable `TokenStore` (`nats` JetStream KV `finperk-tokens`, `mongo` collection `gocardless_tokens`, or `memory`) with automatic refresh (`POST /token/refresh/`) and new token acquisition (`POST /token/new/`).
- **Sandbox & Real API Compatibility (`SANDBOXFINANCE_SFIN0000`)**: Handles string-or-integer fields (`max_access_valid_for_days`, `max_historical_days`) across GoCardless Sandbox and Spanish institutions, and resolves requisitions by either `requisition_id` UUID or callback `reference` (`?ref=`).
- **Per-Endpoint Rate Limit Awareness**: Parses `HTTP_X_RATELIMIT_ACCOUNT_SUCCESS_REMAINING` and `HTTP_X_RATELIMIT_ACCOUNT_SUCCESS_RESET` headers on account endpoints and surfaces typed `*APIError` on `429 Too Many Requests`.
- **Exact Monetary Parsing**: `ParseAmountToCents("-25.50")` converts decimal strings directly into `int64` cents (`-2550`) without floating-point rounding bugs.
- **Pending Transaction Hashing**: `DeterministicPendingID(...)` computes stable `pending_<sha256>` identifiers for pending bank movements that do not yet have a bank `transactionId`.

## Package Structure

| File | Description |
|------|-------------|
| `client.go` | HTTP client, auth middleware, `TokenStore`, rate-limit header extraction |
| `types.go` | GoCardless DTOs, `RateLimitInfo`, `RateLimitError`, `ParseAmountToCents`, `DeterministicPendingID` |
| `institutions.go` | List and fetch PSD2 institutions by country (`ES`) |
| `agreements.go` | Create End-User Agreements (historical days & access duration) |
| `requisitions.go` | Create, inspect, and delete bank requisitions (OAuth-like consent links) |
| `accounts.go` | Fetch account metadata (`iban`, `status`, `institution_id`) and account details |
| `balances.go` | Fetch account balances (`expected`, `closingBooked`, `interimAvailable`) |
| `transactions.go` | Fetch `booked` and `pending` transactions with optional date range |
| `client_test.go` | Unit tests covering token refresh, `429` rate limits, cents parsing, and deterministic IDs |

## Usage

Both `backend-api` and `backend-worker` import this module via local `replace` in `go.mod`:

```go
require pkg/gocardless v0.0.0
replace pkg/gocardless => ../pkg/gocardless
```

```go
store := gocardless.NewMemoryTokenStore() // or NATS KV implementation
client := gocardless.NewClient(secretID, secretKey, store)

txResp, rl, err := client.GetAccountTransactions(ctx, accountID, "2026-01-01", "2026-03-01")
```

## Development

```bash
make test    # Run unit tests with race detector
make vet     # Run go vet
make fmt     # Format code with gofmt
make lint    # Run golangci-lint
```
