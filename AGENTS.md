# AGENTS.md — pkg/gocardless

## Overview

Shared Go library wrapping the **GoCardless Bank Account Data API v2** (`https://bankaccountdata.gocardless.com/api/v2/`). Consumed by both `backend-api` and `backend-worker` via local `replace` directive (`replace pkg/gocardless => ../pkg/gocardless`).

## Responsibilities

- **Authentication & Selectable Token Lifecycle** (`client.go`, `nats_kv.go`, `mongo_token.go`):
  - `POST /token/new/` (`secret_id` + `secret_key` → refresh token valid 30d + access token valid 24h)
  - `POST /token/refresh/` (refresh token → new access token valid 24h)
  - `TokenStore` interface with selectable implementations via `NewSelectableTokenStore` (`ParseTokenBackend`):
    - **NATS JetStream KV** (`NewNATSTokenStore`, bucket `finperk-tokens`, `GOCARDLESS_TOKEN_STORE=nats`)
    - **MongoDB** (`NewMongoTokenStore`, collection `gocardless_tokens`, `GOCARDLESS_TOKEN_STORE=mongo`)
    - **In-Memory** (`NewMemoryTokenStore`, `GOCARDLESS_TOKEN_STORE=memory` or fallback)
  - Automatic safety margin before token expiration.
- **Rate Limit Tracking** (`client.go`, `types.go`):
  - Extracts `HTTP_X_RATELIMIT_ACCOUNT_SUCCESS_REMAINING` and `HTTP_X_RATELIMIT_ACCOUNT_SUCCESS_RESET` headers on every account-scoped call (`details`, `balances`, `transactions`).
  - Returns typed `*RateLimitError` on HTTP `429 Too Many Requests` with `ResetSeconds`.
- **Endpoints**:
  - `institutions.go`: `ListInstitutions(ctx, country)`, `GetInstitution(ctx, id)`
  - `agreements.go`: `CreateEndUserAgreement(ctx, req)`
  - `requisitions.go`: `CreateRequisition(ctx, req)`, `GetRequisition(ctx, id)`, `DeleteRequisition(ctx, id)`
  - `accounts.go`: `GetAccountMetadata(ctx, accountID)`, `GetAccountDetails(ctx, accountID)`
  - `balances.go`: `GetAccountBalances(ctx, accountID)`
  - `transactions.go`: `GetAccountTransactions(ctx, accountID, dateFrom, dateTo)`
- **Domain Helpers** (`types.go`):
  - `ParseAmountToCents(amountStr string) (int64, error)`: Exact string-to-cents (`int64`) conversion without `float64` precision loss (e.g., `"-25.50"` → `-2550`).
  - `DeterministicPendingID(accountID, bookingDate, amountStr, description string) string`: Generates deterministic SHA-256 IDs (`pend_<hex>`) for pending transactions that lack a GoCardless `transactionId`.

## Key Rules & Conventions

- **Zero floating-point math for money**: Always use `ParseAmountToCents` returning `int64` cents.
- **Per-endpoint rate limits**: GoCardless enforces rate limits (~4 calls/day/account) independently per endpoint (`details`, `balances`, `transactions`). Always return `*RateLimitInfo` alongside account responses so callers can persist `next_allowed_sync_at`.
- **No external runtime dependencies in core package**: Keep `pkg/gocardless` pure Go standard library (`net/http`, `encoding/json`, `crypto/sha256`) so it remains lightweight and easy to test.
- **Sandbox institution**: Use `SANDBOXFINANCE_SFIN0000` for sandbox testing.

## Commands

```bash
make test    # go test -v -race ./...
make vet     # go vet ./...
make fmt     # gofmt -s -w .
make lint    # golangci-lint run ./...
```
