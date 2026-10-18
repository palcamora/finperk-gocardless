package gocardless

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseAmountToCents(t *testing.T) {
	tests := []struct {
		input   string
		want    int64
		wantErr bool
	}{
		{input: "-25.50", want: -2550},
		{input: "1500.00", want: 150000},
		{input: "1500", want: 150000},
		{input: "-0.05", want: -5},
		{input: "+42.1", want: 4210},
		{input: "0.00", want: 0},
		{input: "-15.999", want: -1600},
		{input: "", wantErr: true},
		{input: "abc", wantErr: true},
		{input: "12.34.56", wantErr: true},
	}

	for _, tc := range tests {
		got, err := ParseAmountToCents(tc.input)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("ParseAmountToCents(%q) expected error, got %d", tc.input, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ParseAmountToCents(%q) unexpected error: %v", tc.input, err)
		}
		if got != tc.want {
			t.Fatalf("ParseAmountToCents(%q) = %d, want %d", tc.input, got, tc.want)
		}
	}
}

func TestDeterministicPendingID(t *testing.T) {
	id1 := DeterministicPendingID("acc-1", "2026-05-10", -2550, "Mercadona Purchase ")
	id2 := DeterministicPendingID("acc-1", "2026-05-10", -2550, "MERCADONA PURCHASE")
	if id1 != id2 {
		t.Fatalf("expected deterministic pending IDs to match across case/whitespace, got %s vs %s", id1, id2)
	}
}

func TestClientTokenLifecycleAndEndpoints(t *testing.T) {
	var tokenNewCalls atomic.Int32
	var tokenRefreshCalls atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("POST /token/new/", func(w http.ResponseWriter, r *http.Request) {
		tokenNewCalls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access":          "access-token-1",
			"access_expires":  86400,
			"refresh":         "refresh-token-1",
			"refresh_expires": 2592000,
		})
	})
	mux.HandleFunc("POST /token/refresh/", func(w http.ResponseWriter, r *http.Request) {
		tokenRefreshCalls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access":         "access-token-2",
			"access_expires": 86400,
		})
	})
	mux.HandleFunc("GET /accounts/{id}/transactions/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("HTTP_X_RATELIMIT_LIMIT", "4")
		w.Header().Set("HTTP_X_RATELIMIT_REMAINING", "3")
		w.Header().Set("HTTP_X_RATELIMIT_ACCOUNT_SUCCESS_RESET", "21600")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"transactions": map[string]any{
				"booked": []map[string]any{
					{
						"transactionId":                     "tx-booked-1",
						"bookingDate":                       "2026-05-01",
						"transactionAmount":                 map[string]string{"amount": "-25.50", "currency": "EUR"},
						"remittanceInformationUnstructured": "MERCADONA PURCHASE",
					},
				},
				"pending": []map[string]any{},
			},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	store := NewMemoryTokenStore()
	client := NewClient("sec-id", "sec-key", WithBaseURL(srv.URL), WithTokenStore(store))

	ctx := context.Background()
	txs, rl, err := client.GetTransactions(ctx, "acc-123", "", "")
	if err != nil {
		t.Fatalf("GetTransactions failed: %v", err)
	}
	if len(txs.Booked) != 1 || txs.Booked[0].TransactionID != "tx-booked-1" {
		t.Fatalf("unexpected booked transactions: %+v", txs.Booked)
	}
	if rl.Limit != 4 || rl.Remaining != 3 || rl.AccountSuccessReset != 21600 {
		t.Fatalf("unexpected rate limit headers: %+v", rl)
	}
	if tokenNewCalls.Load() != 1 {
		t.Fatalf("expected 1 token/new call, got %d", tokenNewCalls.Load())
	}

	// Second call should reuse cached access token from TokenStore
	_, _, err = client.GetTransactions(ctx, "acc-123", "", "")
	if err != nil {
		t.Fatalf("second GetTransactions failed: %v", err)
	}
	if tokenNewCalls.Load() != 1 || tokenRefreshCalls.Load() != 0 {
		t.Fatalf("expected cached token reuse, got new=%d refresh=%d", tokenNewCalls.Load(), tokenRefreshCalls.Load())
	}

	// Simulate access token expiry while refresh token is still valid
	pair, _ := store.GetTokens(ctx)
	pair.AccessExpiresAt = time.Now().Add(-10 * time.Minute)
	_ = store.SaveTokens(ctx, pair)

	_, _, err = client.GetTransactions(ctx, "acc-123", "", "")
	if err != nil {
		t.Fatalf("third GetTransactions failed: %v", err)
	}
	if tokenRefreshCalls.Load() != 1 {
		t.Fatalf("expected 1 token/refresh call, got %d", tokenRefreshCalls.Load())
	}
}

func TestParseTokenBackendAndSelectableTokenStore(t *testing.T) {
	if got := ParseTokenBackend("mongo"); got != TokenBackendMongo {
		t.Fatalf("expected TokenBackendMongo for 'mongo', got %q", got)
	}
	if got := ParseTokenBackend("MONGODB"); got != TokenBackendMongo {
		t.Fatalf("expected TokenBackendMongo for 'MONGODB', got %q", got)
	}
	if got := ParseTokenBackend("queue"); got != TokenBackendNATS {
		t.Fatalf("expected TokenBackendNATS for 'queue', got %q", got)
	}
	if got := ParseTokenBackend("nats"); got != TokenBackendNATS {
		t.Fatalf("expected TokenBackendNATS for 'nats', got %q", got)
	}
	if got := ParseTokenBackend("memory"); got != TokenBackendMemory {
		t.Fatalf("expected TokenBackendMemory for 'memory', got %q", got)
	}

	store, resolved, err := NewSelectableTokenStore(TokenStoreOptions{
		Backend: TokenBackendMongo,
	})
	if err != nil || store == nil || resolved != TokenBackendMemory {
		t.Fatalf("expected fallback to memory when neither Mongo nor NATS is provided, got resolved=%q err=%v", resolved, err)
	}
}

