package gocardless

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ErrInvalidAmount is returned when a decimal amount string cannot be parsed into integer cents.
var ErrInvalidAmount = errors.New("gocardless: invalid monetary amount format")

// TokenPair holds GoCardless access and refresh tokens with their expiration timestamps.
type TokenPair struct {
	AccessToken      string    `json:"access"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshToken     string    `json:"refresh"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

// RateLimitHeaders stores GoCardless rate-limit header values for an endpoint call.
type RateLimitHeaders struct {
	Limit               int `json:"x_ratelimit_limit"`
	Remaining           int `json:"x_ratelimit_remaining"`
	Reset               int `json:"x_ratelimit_reset"`
	AccountSuccessReset int `json:"x_ratelimit_account_success_reset"`
}

// ExtractRateLimitHeaders reads GoCardless rate limit headers from an HTTP response.
func ExtractRateLimitHeaders(h http.Header) RateLimitHeaders {
	parseHeader := func(keys ...string) int {
		for _, k := range keys {
			if val := strings.TrimSpace(h.Get(k)); val != "" {
				if n, err := strconv.Atoi(val); err == nil {
					return n
				}
			}
		}
		return 0
	}

	return RateLimitHeaders{
		Limit: parseHeader(
			"HTTP_X_RATELIMIT_LIMIT",
			"X-Ratelimit-Limit",
		),
		Remaining: parseHeader(
			"HTTP_X_RATELIMIT_REMAINING",
			"X-Ratelimit-Remaining",
		),
		Reset: parseHeader(
			"HTTP_X_RATELIMIT_RESET",
			"X-Ratelimit-Reset",
		),
		AccountSuccessReset: parseHeader(
			"HTTP_X_RATELIMIT_ACCOUNT_SUCCESS_RESET",
			"X-Ratelimit-Account-Success-Reset",
		),
	}
}

func parseFlexInt(raw json.RawMessage, fallback int) int {
	if len(raw) == 0 {
		return fallback
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		return n
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if parsed, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			return parsed
		}
	}
	return fallback
}

func parseFlexString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		return strconv.Itoa(n)
	}
	return ""
}

// Institution represents a bank supported by GoCardless.
type Institution struct {
	ID                   string   `json:"id"`
	Name                 string   `json:"name"`
	BIC                  string   `json:"bic"`
	TransactionTotalDays string   `json:"transaction_total_days"`
	Countries            []string `json:"countries"`
	Logo                 string   `json:"logo"`
	MaxAccessValidDays   int      `json:"max_access_valid_for_days"`
}

// UnmarshalJSON decodes an Institution while tolerating string or integer representations
// of max_access_valid_for_days and transaction_total_days from GoCardless API v2.
func (i *Institution) UnmarshalJSON(data []byte) error {
	var raw struct {
		ID                   string          `json:"id"`
		Name                 string          `json:"name"`
		BIC                  string          `json:"bic"`
		TransactionTotalDays json.RawMessage `json:"transaction_total_days"`
		Countries            []string        `json:"countries"`
		Logo                 string          `json:"logo"`
		MaxAccessValidDays   json.RawMessage `json:"max_access_valid_for_days"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	i.ID = raw.ID
	i.Name = raw.Name
	i.BIC = raw.BIC
	i.TransactionTotalDays = parseFlexString(raw.TransactionTotalDays)
	i.Countries = raw.Countries
	i.Logo = raw.Logo
	i.MaxAccessValidDays = parseFlexInt(raw.MaxAccessValidDays, 90)
	return nil
}

// AgreementRequest represents the payload to create an end-user agreement.
type AgreementRequest struct {
	InstitutionID      string   `json:"institution_id"`
	MaxHistoricalDays  int      `json:"max_historical_days,omitempty"`
	AccessValidForDays int      `json:"access_valid_for_days,omitempty"`
	AccessScope        []string `json:"access_scope,omitempty"`
}

// Agreement represents a GoCardless end-user agreement.
type Agreement struct {
	ID                 string   `json:"id"`
	Created            string   `json:"created"`
	InstitutionID      string   `json:"institution_id"`
	MaxHistoricalDays  int      `json:"max_historical_days"`
	AccessValidForDays int      `json:"access_valid_for_days"`
	AccessScope        []string `json:"access_scope"`
	Accepted           string   `json:"accepted,omitempty"`
}

// UnmarshalJSON decodes an Agreement while tolerating string or integer representations
// of max_historical_days and access_valid_for_days from GoCardless API v2.
func (a *Agreement) UnmarshalJSON(data []byte) error {
	var raw struct {
		ID                 string          `json:"id"`
		Created            string          `json:"created"`
		InstitutionID      string          `json:"institution_id"`
		MaxHistoricalDays  json.RawMessage `json:"max_historical_days"`
		AccessValidForDays json.RawMessage `json:"access_valid_for_days"`
		AccessScope        []string        `json:"access_scope"`
		Accepted           string          `json:"accepted"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	a.ID = raw.ID
	a.Created = raw.Created
	a.InstitutionID = raw.InstitutionID
	a.MaxHistoricalDays = parseFlexInt(raw.MaxHistoricalDays, 90)
	a.AccessValidForDays = parseFlexInt(raw.AccessValidForDays, 90)
	a.AccessScope = raw.AccessScope
	a.Accepted = raw.Accepted
	return nil
}

// RequisitionRequest represents the payload to create a bank connection link.
type RequisitionRequest struct {
	Redirect      string `json:"redirect"`
	InstitutionID string `json:"institution_id"`
	Agreement     string `json:"agreement,omitempty"`
	Reference     string `json:"reference,omitempty"`
	UserLanguage  string `json:"user_language,omitempty"`
}

// Requisition represents a GoCardless requisition session and its linked account IDs.
type Requisition struct {
	ID            string   `json:"id"`
	Created       string   `json:"created"`
	Redirect      string   `json:"redirect"`
	Status        string   `json:"status"`
	InstitutionID string   `json:"institution_id"`
	Agreement     string   `json:"agreement"`
	Reference     string   `json:"reference"`
	Accounts      []string `json:"accounts"`
	Link          string   `json:"link"`
}

// RequisitionsListResponse wraps paginated requisitions returned by GET /requisitions/.
type RequisitionsListResponse struct {
	Results []Requisition `json:"results"`
}

// AccountMetadata represents top-level metadata returned by GET /accounts/{id}/.
type AccountMetadata struct {
	ID            string `json:"id"`
	Created       string `json:"created"`
	LastAccessed  string `json:"last_accessed"`
	IBAN          string `json:"iban"`
	InstitutionID string `json:"institution_id"`
	Status        string `json:"status"`
	OwnerName     string `json:"owner_name"`
}

// AccountDetailsResponse wraps the GoCardless /accounts/{id}/details/ response.
type AccountDetailsResponse struct {
	Account AccountDetails `json:"account"`
}

// AccountDetails contains detailed account information.
type AccountDetails struct {
	ResourceID  string `json:"resourceId"`
	IBAN        string `json:"iban"`
	Currency    string `json:"currency"`
	OwnerName   string `json:"ownerName"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Product     string `json:"product"`
	Status      string `json:"status"`
}

// BalancesResponse wraps the GoCardless /accounts/{id}/balances/ response.
type BalancesResponse struct {
	Balances []Balance `json:"balances"`
}

// Balance represents a single GoCardless account balance entry.
type Balance struct {
	BalanceAmount BalanceAmount `json:"balanceAmount"`
	BalanceType   string        `json:"balanceType"`
	ReferenceDate string        `json:"referenceDate,omitempty"`
}

// BalanceAmount holds the decimal string amount and currency code.
type BalanceAmount struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

// TransactionsResponse wraps the GoCardless /accounts/{id}/transactions/ response.
type TransactionsResponse struct {
	Transactions TransactionsList `json:"transactions"`
}

// TransactionsList separates confirmed (booked) and pending transactions.
type TransactionsList struct {
	Booked  []Transaction `json:"booked"`
	Pending []Transaction `json:"pending"`
}

// Transaction represents a single movement returned by GoCardless.
type Transaction struct {
	TransactionID                     string            `json:"transactionId"`
	InternalTransactionID             string            `json:"internalTransactionId,omitempty"`
	BookingDate                       string            `json:"bookingDate,omitempty"`
	ValueDate                         string            `json:"valueDate,omitempty"`
	TransactionAmount                 TransactionAmount `json:"transactionAmount"`
	RemittanceInformationUnstructured string            `json:"remittanceInformationUnstructured"`
	RemittanceInformationArray        []string          `json:"remittanceInformationUnstructuredArray,omitempty"`
	DebtorName                        string            `json:"debtorName,omitempty"`
	DebtorAccount                     *AccountRef       `json:"debtorAccount,omitempty"`
	CreditorName                      string            `json:"creditorName,omitempty"`
	CreditorAccount                   *AccountRef       `json:"creditorAccount,omitempty"`
	BalanceAfterTransaction           *Balance          `json:"balanceAfterTransaction,omitempty"`
	BankTransactionCode               string            `json:"bankTransactionCode,omitempty"`
}

// TransactionAmount holds the decimal string amount and currency of a transaction.
type TransactionAmount struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

// AccountRef holds an IBAN reference for a debtor or creditor account.
type AccountRef struct {
	IBAN string `json:"iban"`
}

// ParseAmountToCents converts a decimal string (e.g., "-25.50", "1500", "0.05")
// into exact integer cents (int64) without using floating-point arithmetic.
func ParseAmountToCents(amountStr string) (int64, error) {
	s := strings.TrimSpace(amountStr)
	if s == "" {
		return 0, ErrInvalidAmount
	}

	negative := false
	switch s[0] {
	case '-':
		negative = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	if s == "" {
		return 0, ErrInvalidAmount
	}

	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("%w: %q", ErrInvalidAmount, amountStr)
	}

	wholePart := parts[0]
	if wholePart == "" {
		wholePart = "0"
	}
	whole, err := strconv.ParseInt(wholePart, 10, 64)
	if err != nil || whole < 0 {
		return 0, fmt.Errorf("%w: %q", ErrInvalidAmount, amountStr)
	}

	var frac int64
	if len(parts) == 2 {
		fracStr := parts[1]
		if len(fracStr) > 2 {
			// Round half-up on the 3rd decimal digit if banks return >2 decimals
			for _, ch := range fracStr {
				if ch < '0' || ch > '9' {
					return 0, fmt.Errorf("%w: %q", ErrInvalidAmount, amountStr)
				}
			}
			thirdDigit := fracStr[2] - '0'
			frac, err = strconv.ParseInt(fracStr[:2], 10, 64)
			if err != nil {
				return 0, fmt.Errorf("%w: %q", ErrInvalidAmount, amountStr)
			}
			if thirdDigit >= 5 {
				frac++
			}
		} else {
			for len(fracStr) < 2 {
				fracStr += "0"
			}
			frac, err = strconv.ParseInt(fracStr, 10, 64)
			if err != nil || frac < 0 {
				return 0, fmt.Errorf("%w: %q", ErrInvalidAmount, amountStr)
			}
		}
	}

	cents := whole*100 + frac
	if negative {
		cents = -cents
	}
	return cents, nil
}

// DeterministicPendingID computes a stable SHA-256 identifier when GoCardless
// omits transactionId on a pending transaction.
func DeterministicPendingID(accountID, valueDate string, amountCents int64, description string) string {
	normDesc := strings.ToLower(strings.TrimSpace(description))
	payload := fmt.Sprintf("%s|%s|%d|%s", strings.TrimSpace(accountID), strings.TrimSpace(valueDate), amountCents, normDesc)
	sum := sha256.Sum256([]byte(payload))
	return "pending_" + hex.EncodeToString(sum[:16])
}
