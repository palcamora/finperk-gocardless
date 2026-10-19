package gocardless

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultBaseURL is the production GoCardless Bank Account Data API v2 base URL.
	DefaultBaseURL = "https://bankaccountdata.gocardless.com/api/v2"
	// DefaultTokenKVKey is the key used in the NATS JetStream KV bucket finperk-tokens.
	DefaultTokenKVKey = "gocardless.tokens"
)

// APIError represents an HTTP error returned by the GoCardless API.
type APIError struct {
	StatusCode int              `json:"status_code"`
	Summary    string           `json:"summary"`
	Detail     string           `json:"detail"`
	RateLimits RateLimitHeaders `json:"rate_limits"`
}

func (e *APIError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("gocardless api error (%d): %s - %s", e.StatusCode, e.Summary, e.Detail)
	}
	return fmt.Sprintf("gocardless api error (%d): %s", e.StatusCode, e.Summary)
}

// IsConsentExpired reports whether the error indicates expired 90-day PSD2 access.
func (e *APIError) IsConsentExpired() bool {
	return e.StatusCode == http.StatusUnauthorized || e.StatusCode == http.StatusForbidden
}

// IsRateLimited reports whether the error is a 429 Too Many Requests response.
func (e *APIError) IsRateLimited() bool {
	return e.StatusCode == http.StatusTooManyRequests
}

// TokenStore abstracts persistence of the shared GoCardless access/refresh token pair
// (e.g. backed by NATS JetStream KV bucket finperk-tokens or in-memory for tests).
type TokenStore interface {
	GetTokens(ctx context.Context) (*TokenPair, error)
	SaveTokens(ctx context.Context, tokens *TokenPair) error
}

// MemoryTokenStore is a thread-safe in-memory TokenStore implementation.
type MemoryTokenStore struct {
	mu     sync.RWMutex
	tokens *TokenPair
}

// NewMemoryTokenStore creates an in-memory TokenStore.
func NewMemoryTokenStore() *MemoryTokenStore {
	return &MemoryTokenStore{}
}

func (s *MemoryTokenStore) GetTokens(_ context.Context) (*TokenPair, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.tokens == nil {
		return nil, nil
	}
	cp := *s.tokens
	return &cp, nil
}

func (s *MemoryTokenStore) SaveTokens(_ context.Context, tokens *TokenPair) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if tokens == nil {
		s.tokens = nil
		return nil
	}
	cp := *tokens
	s.tokens = &cp
	return nil
}

// KVBucket defines the minimal interface of a distributed Key-Value store (such as NATS JetStream KV).
type KVBucket interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Put(ctx context.Context, key string, data []byte) error
}

// KVTokenStore implements TokenStore on top of a distributed KVBucket (e.g., NATS JetStream KV finperk-tokens).
type KVTokenStore struct {
	bucket KVBucket
	key    string
}

// NewKVTokenStore creates a TokenStore backed by a distributed KVBucket.
func NewKVTokenStore(bucket KVBucket, key string) *KVTokenStore {
	if key == "" {
		key = DefaultTokenKVKey
	}
	return &KVTokenStore{bucket: bucket, key: key}
}

func (s *KVTokenStore) GetTokens(ctx context.Context) (*TokenPair, error) {
	raw, err := s.bucket.Get(ctx, s.key)
	if err != nil || len(raw) == 0 {
		return nil, nil
	}
	var pair TokenPair
	if err := json.Unmarshal(raw, &pair); err != nil {
		return nil, err
	}
	return &pair, nil
}

func (s *KVTokenStore) SaveTokens(ctx context.Context, tokens *TokenPair) error {
	raw, err := json.Marshal(tokens)
	if err != nil {
		return err
	}
	return s.bucket.Put(ctx, s.key, raw)
}

// Client is the GoCardless Bank Account Data API v2 client.
type Client struct {
	baseURL    string
	secretID   string
	secretKey  string
	httpClient *http.Client
	tokenStore TokenStore
	tokenMu    sync.Mutex
	nowFunc    func() time.Time
}

// Option customizes a GoCardless Client.
type Option func(*Client)

// WithBaseURL overrides the default GoCardless base URL.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if baseURL != "" {
			c.baseURL = strings.TrimRight(baseURL, "/")
		}
	}
}

// WithHTTPClient sets a custom http.Client.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// WithTokenStore sets a distributed TokenStore (e.g., NATS JetStream KV).
func WithTokenStore(store TokenStore) Option {
	return func(c *Client) {
		if store != nil {
			c.tokenStore = store
		}
	}
}

// NewClient constructs a new GoCardless API client.
func NewClient(secretID, secretKey string, opts ...Option) *Client {
	c := &Client{
		baseURL:    DefaultBaseURL,
		secretID:   secretID,
		secretKey:  secretKey,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		tokenStore: NewMemoryTokenStore(),
		nowFunc:    time.Now,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

type tokenNewRequest struct {
	SecretID  string `json:"secret_id"`
	SecretKey string `json:"secret_key"`
}

type tokenRefreshRequest struct {
	Refresh string `json:"refresh"`
}

type tokenResponse struct {
	Access         string `json:"access"`
	AccessExpires  int    `json:"access_expires"`
	Refresh        string `json:"refresh"`
	RefreshExpires int    `json:"refresh_expires"`
}

// ensureAccessToken returns a valid access token, refreshing or requesting a new token pair if needed.
func (c *Client) ensureAccessToken(ctx context.Context) (string, error) {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()

	now := c.nowFunc()
	safetyMargin := 60 * time.Second

	pair, err := c.tokenStore.GetTokens(ctx)
	if err == nil && pair != nil {
		if pair.AccessToken != "" && now.Add(safetyMargin).Before(pair.AccessExpiresAt) {
			return pair.AccessToken, nil
		}
		if pair.RefreshToken != "" && now.Add(safetyMargin).Before(pair.RefreshExpiresAt) {
			refreshed, err := c.refreshAccessToken(ctx, pair)
			if err == nil {
				_ = c.tokenStore.SaveTokens(ctx, refreshed)
				return refreshed.AccessToken, nil
			}
		}
	}

	created, err := c.requestNewTokenPair(ctx)
	if err != nil {
		return "", err
	}
	if err := c.tokenStore.SaveTokens(ctx, created); err != nil {
		return "", err
	}
	return created.AccessToken, nil
}

func (c *Client) requestNewTokenPair(ctx context.Context) (*TokenPair, error) {
	if c.secretID == "" || c.secretKey == "" {
		return nil, errors.New("gocardless: secret_id and secret_key are required")
	}
	reqBody := tokenNewRequest{
		SecretID:  c.secretID,
		SecretKey: c.secretKey,
	}
	var resp tokenResponse
	if _, err := c.doRaw(ctx, http.MethodPost, "/token/new/", reqBody, &resp, false); err != nil {
		return nil, err
	}
	now := c.nowFunc()
	accessExp := resp.AccessExpires
	if accessExp <= 0 {
		accessExp = 86400
	}
	refreshExp := resp.RefreshExpires
	if refreshExp <= 0 {
		refreshExp = 2592000
	}
	return &TokenPair{
		AccessToken:      resp.Access,
		AccessExpiresAt:  now.Add(time.Duration(accessExp) * time.Second),
		RefreshToken:     resp.Refresh,
		RefreshExpiresAt: now.Add(time.Duration(refreshExp) * time.Second),
	}, nil
}

func (c *Client) refreshAccessToken(ctx context.Context, current *TokenPair) (*TokenPair, error) {
	reqBody := tokenRefreshRequest{Refresh: current.RefreshToken}
	var resp tokenResponse
	if _, err := c.doRaw(ctx, http.MethodPost, "/token/refresh/", reqBody, &resp, false); err != nil {
		return nil, err
	}
	now := c.nowFunc()
	accessExp := resp.AccessExpires
	if accessExp <= 0 {
		accessExp = 86400
	}
	return &TokenPair{
		AccessToken:      resp.Access,
		AccessExpiresAt:  now.Add(time.Duration(accessExp) * time.Second),
		RefreshToken:     current.RefreshToken,
		RefreshExpiresAt: current.RefreshExpiresAt,
	}, nil
}

func (c *Client) do(ctx context.Context, method, path string, reqBody, respBody any) (RateLimitHeaders, error) {
	return c.doRaw(ctx, method, path, reqBody, respBody, true)
}

func (c *Client) doRaw(ctx context.Context, method, path string, reqBody, respBody any, authenticated bool) (RateLimitHeaders, error) {
	var bodyReader io.Reader
	var reqBodyStr string
	if reqBody != nil {
		buf, err := json.Marshal(reqBody)
		if err != nil {
			return RateLimitHeaders{}, fmt.Errorf("gocardless: marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(buf)
		if slog.Default().Enabled(ctx, slog.LevelDebug) {
			if strings.Contains(path, "/token/new") {
				reqBodyStr = `{"secret_id":"[REDACTED]","secret_key":"[REDACTED]"}`
			} else if strings.Contains(path, "/token/refresh") {
				reqBodyStr = `{"refresh":"[REDACTED]"}`
			} else {
				reqBodyStr = string(buf)
			}
		}
	}

	fullURL := c.baseURL + path
	if slog.Default().Enabled(ctx, slog.LevelDebug) {
		slog.Debug("gocardless api request",
			"method", method,
			"url", fullURL,
			"body", reqBodyStr,
		)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return RateLimitHeaders{}, fmt.Errorf("gocardless: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	if authenticated {
		token, err := c.ensureAccessToken(ctx)
		if err != nil {
			return RateLimitHeaders{}, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}

	start := time.Now()
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return RateLimitHeaders{}, fmt.Errorf("gocardless: execute request: %w", err)
	}
	defer resp.Body.Close()

	rateLimits := ExtractRateLimitHeaders(resp.Header)
	rawBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return rateLimits, fmt.Errorf("gocardless: read response body: %w", err)
	}

	if slog.Default().Enabled(ctx, slog.LevelDebug) {
		respBodyStr := string(rawBytes)
		if strings.Contains(path, "/token/") {
			respBodyStr = `{"access":"[REDACTED]","refresh":"[REDACTED]"}`
		}
		slog.Debug("gocardless api response",
			"method", method,
			"url", fullURL,
			"status", resp.StatusCode,
			"duration_ms", time.Since(start).Milliseconds(),
			"body", respBodyStr,
		)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &APIError{
			StatusCode: resp.StatusCode,
			RateLimits: rateLimits,
		}
		_ = json.Unmarshal(rawBytes, apiErr)
		if apiErr.Summary == "" && apiErr.Detail == "" {
			apiErr.Detail = strings.TrimSpace(string(rawBytes))
		}
		return rateLimits, apiErr
	}

	if respBody != nil && len(rawBytes) > 0 {
		if err := json.Unmarshal(rawBytes, respBody); err != nil {
			return rateLimits, fmt.Errorf("gocardless: decode response: %w", err)
		}
	}

	return rateLimits, nil
}
