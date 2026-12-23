// Package payments talks to payment providers.
package payments

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
)

const (
	stripeURL        = "https://api.stripe.com"
	signatureMaxAge  = 5 * time.Minute
	maxProviderReply = 1 << 20
)

// Stripe takes payments through Stripe's hosted checkout page, so card details never
// reach this system.
type Stripe struct {
	secretKey     string
	webhookSecret string
	baseURL       string
	client        *http.Client
}

// NewStripe returns nil if there is no secret key.
func NewStripe(secretKey, webhookSecret string) *Stripe {
	if secretKey == "" {
		return nil
	}
	return &Stripe{secretKey: secretKey, webhookSecret: webhookSecret, baseURL: stripeURL, client: &http.Client{Timeout: 20 * time.Second}}
}

// WithBaseURL points the client at another server. It is used in tests.
func (s *Stripe) WithBaseURL(baseURL string) *Stripe {
	s.baseURL = baseURL
	return s
}

// Checkout describes a payment to collect.
type Checkout struct {
	PaymentID   string
	TenantID    string
	Description string
	Email       string
	Amount      decimal.Decimal
	Currency    string
	ReturnURL   string
}

// Session is a hosted payment page.
type Session struct {
	ID            string `json:"id"`
	URL           string `json:"url"`
	PaymentStatus string `json:"payment_status"`
	PaymentIntent string `json:"payment_intent"`
	Metadata      struct {
		PaymentID string `json:"payment_id"`
		TenantID  string `json:"tenant_id"`
	} `json:"metadata"`
}

// Event is a webhook message about a session.
type Event struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Data struct {
		Object Session `json:"object"`
	} `json:"data"`
}

// CreateSession creates a payment page.
func (s *Stripe) CreateSession(ctx context.Context, c Checkout) (*Session, error) {
	minor, err := minorUnits(c.Amount, c.Currency)
	if err != nil {
		return nil, err
	}
	form := url.Values{
		"mode":                                          {"payment"},
		"line_items[0][price_data][currency]":           {strings.ToLower(c.Currency)},
		"line_items[0][price_data][unit_amount]":        {minor},
		"line_items[0][price_data][product_data][name]": {c.Description},
		"line_items[0][quantity]":                       {"1"},
		"client_reference_id":                           {c.PaymentID},
		"metadata[payment_id]":                          {c.PaymentID},
		"metadata[tenant_id]":                           {c.TenantID},
		"success_url":                                   {c.ReturnURL},
		"cancel_url":                                    {c.ReturnURL},
	}
	if c.Email != "" {
		form.Set("customer_email", c.Email)
	}
	var session Session
	return &session, s.post(ctx, "/v1/checkout/sessions", "checkout-"+c.PaymentID, form, &session)
}

// ExpireSession closes a payment page, so that it can no longer be paid.
func (s *Stripe) ExpireSession(ctx context.Context, sessionID string) error {
	return s.post(ctx, "/v1/checkout/sessions/"+url.PathEscape(sessionID)+"/expire", "", nil, nil)
}

// Refund returns money. The key identifies the refund, so that a retry does not pay twice.
func (s *Stripe) Refund(ctx context.Context, paymentIntent string, amount decimal.Decimal, currency, key string) error {
	minor, err := minorUnits(amount, currency)
	if err != nil {
		return err
	}
	return s.post(ctx, "/v1/refunds", key, url.Values{"payment_intent": {paymentIntent}, "amount": {minor}}, nil)
}

func (s *Stripe) post(ctx context.Context, path, key string, form url.Values, out interface{}) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("failed to create Stripe request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Authorization", "Bearer "+s.secretKey)
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	response, err := s.client.Do(request)
	if err != nil {
		return apperr.Wrap(err, apperr.CodeServiceUnavailable, "Stripe cannot be reached, try again later")
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxProviderReply))
	if err != nil {
		return fmt.Errorf("failed to read Stripe reply: %w", err)
	}
	if response.StatusCode >= http.StatusBadRequest {
		var reply struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(body, &reply)
		if response.StatusCode == http.StatusUnauthorized || response.StatusCode >= http.StatusInternalServerError {
			return apperr.Wrap(fmt.Errorf("stripe: %d %s", response.StatusCode, reply.Error.Message),
				apperr.CodeServiceUnavailable, "Stripe is not available, try again later")
		}
		return apperr.New(apperr.CodeUnprocessable, "Stripe: "+reply.Error.Message)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("failed to read Stripe reply: %w", err)
	}
	return nil
}

// ParseEvent verifies that a webhook message was sent by Stripe and is recent.
func (s *Stripe) ParseEvent(payload []byte, header string, at time.Time) (*Event, error) {
	if s.webhookSecret == "" {
		return nil, apperr.ServiceUnavailable("the Stripe webhook secret is not configured")
	}
	invalid := apperr.InvalidArgument("invalid signature")
	var timestamp string
	var signatures []string
	for part := range strings.SplitSeq(header, ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch key {
		case "t":
			timestamp = value
		case "v1":
			signatures = append(signatures, value)
		}
	}
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return nil, invalid
	}
	if age := at.Sub(time.Unix(seconds, 0)); age > signatureMaxAge || age < -signatureMaxAge {
		return nil, invalid
	}
	expected := signature(s.webhookSecret, timestamp, payload)
	if !slices.ContainsFunc(signatures, func(one string) bool {
		given, err := hex.DecodeString(one)
		return err == nil && hmac.Equal(given, expected)
	}) {
		return nil, invalid
	}
	var event Event
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, apperr.InvalidArgument("invalid event")
	}
	return &event, nil
}

// Currencies whose smallest unit is not a hundredth.
var (
	noDecimals    = []string{"BIF", "CLP", "DJF", "GNF", "JPY", "KMF", "KRW", "MGA", "PYG", "RWF", "UGX", "VND", "VUV", "XAF", "XOF", "XPF"}
	threeDecimals = []string{"BHD", "JOD", "KWD", "OMR", "TND"}
)

func minorUnits(amount decimal.Decimal, currency string) (string, error) {
	currency = strings.ToUpper(currency)
	if slices.Contains(threeDecimals, currency) {
		return "", apperr.InvalidArgument("online payment in %s is not supported", currency)
	}
	places := int32(2)
	if slices.Contains(noDecimals, currency) {
		places = 0
	}
	minor := amount.Shift(places)
	if !minor.IsInteger() || !minor.IsPositive() {
		return "", apperr.InvalidArgument("%s is not a valid amount in %s", amount, currency)
	}
	return minor.String(), nil
}

func signature(secret, timestamp string, payload []byte) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(payload)
	return mac.Sum(nil)
}

// Sign returns the signature header that Stripe would send. It is used in tests.
func Sign(secret string, payload []byte, at time.Time) string {
	timestamp := strconv.FormatInt(at.Unix(), 10)
	return "t=" + timestamp + ",v1=" + hex.EncodeToString(signature(secret, timestamp, payload))
}
