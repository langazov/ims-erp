// Package payments talks to payment providers.
package payments

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/ims-erp/system/pkg/webhook"
	"github.com/shopspring/decimal"
	"github.com/stripe/stripe-go/v87"
)

const (
	requestTimeout = 15 * time.Second
	// integration labels the payment pages of this system in Stripe's Dashboard.
	integration = "ims_erp_invoice_qkvtmwbz"
)

// Stripe takes payments through Stripe's hosted checkout page, so card details never
// reach this system. Its types are translated here; nothing else uses the SDK. The SDK
// fixes the API version, so a change at Stripe cannot change the replies.
type Stripe struct {
	secretKey      string
	webhookSecrets []string
	client         *stripe.Client
}

// NewStripe returns nil if there is no secret key. Several webhook secrets are separated
// by commas, because the old one stays valid for a while when it is changed.
func NewStripe(secretKey, webhookSecrets string) *Stripe {
	secretKey = strings.TrimSpace(secretKey)
	if secretKey == "" {
		return nil
	}
	s := &Stripe{secretKey: secretKey, client: newClient(secretKey, stripe.BackendConfig{MaxNetworkRetries: stripe.Int64(1)})}
	for secret := range strings.SplitSeq(webhookSecrets, ",") {
		if secret = strings.TrimSpace(secret); secret != "" {
			s.webhookSecrets = append(s.webhookSecrets, secret)
		}
	}
	return s
}

func newClient(key string, config stripe.BackendConfig) *stripe.Client {
	config.HTTPClient = &http.Client{Timeout: requestTimeout}
	config.EnableTelemetry = stripe.Bool(false)
	config.LeveledLogger = &stripe.LeveledLogger{Level: stripe.LevelNull} // errors are returned
	return stripe.NewClient(key, stripe.WithBackends(stripe.NewBackendsWithConfig(&config)))
}

// WithBaseURL points the client at another server. It is used in tests.
func (s *Stripe) WithBaseURL(baseURL string) *Stripe {
	s.client = newClient(s.secretKey, stripe.BackendConfig{URL: &baseURL, MaxNetworkRetries: stripe.Int64(0)})
	return s
}

// Live reports whether the key moves real money.
func (s *Stripe) Live() bool { return strings.Contains(s.secretKey, "_live_") }

// HasWebhook reports whether messages from Stripe can be verified.
func (s *Stripe) HasWebhook() bool { return len(s.webhookSecrets) > 0 }

// DashboardURL is the page of a payment in Stripe's Dashboard.
func (s *Stripe) DashboardURL(paymentIntent string) string {
	if s.Live() {
		return "https://dashboard.stripe.com/payments/" + paymentIntent
	}
	return "https://dashboard.stripe.com/test/payments/" + paymentIntent
}

// Owner says which payment of this system an object at Stripe belongs to. It is empty for
// objects that were not made by this system.
type Owner struct {
	PaymentID string
	TenantID  string
}

func (o Owner) metadata() map[string]string {
	return map[string]string{"payment_id": o.PaymentID, "tenant_id": o.TenantID}
}

func ownerOf(metadata map[string]string) Owner {
	return Owner{PaymentID: metadata["payment_id"], TenantID: metadata["tenant_id"]}
}

// Checkout describes a payment to collect.
type Checkout struct {
	Owner
	Key         string // the same key returns the same page
	Description string
	Email       string
	Amount      decimal.Decimal
	Currency    string
	Bulgarian   bool   // language of the page; otherwise it follows the browser
	SuccessURL  string // where the client goes after paying
	CancelURL   string
}

// SessionState is how far the client got on a payment page.
type SessionState string

const (
	SessionOpen      SessionState = "open"
	SessionSubmitted SessionState = "submitted" // the client is done but the money is not there yet
	SessionPaid      SessionState = "paid"
	SessionFailed    SessionState = "failed"
	SessionExpired   SessionState = "expired"
)

// Session is a hosted payment page.
type Session struct {
	Owner
	ID            string
	URL           string
	State         SessionState
	PaymentIntent string
	Problem       string // why a submitted payment failed
}

// CreateSession creates a payment page.
func (s *Stripe) CreateSession(ctx context.Context, c Checkout) (*Session, error) {
	minor, err := toMinor(c.Amount, c.Currency)
	if err != nil {
		return nil, err
	}
	params := &stripe.CheckoutSessionCreateParams{
		Mode: stripe.String("payment"),
		LineItems: []*stripe.CheckoutSessionCreateLineItemParams{{
			Quantity: stripe.Int64(1),
			PriceData: &stripe.CheckoutSessionCreateLineItemPriceDataParams{
				Currency: stripe.String(strings.ToLower(c.Currency)), UnitAmount: &minor,
				ProductData: &stripe.CheckoutSessionCreateLineItemPriceDataProductDataParams{Name: &c.Description},
			},
		}},
		// An invoice is paid in its own currency
		AdaptivePricing:       &stripe.CheckoutSessionCreateAdaptivePricingParams{Enabled: stripe.Bool(false)},
		ClientReferenceID:     &c.PaymentID,
		Metadata:              c.metadata(),
		PaymentIntentData:     &stripe.CheckoutSessionCreatePaymentIntentDataParams{Description: &c.Description, Metadata: c.metadata()},
		IntegrationIdentifier: stripe.String(integration),
		SuccessURL:            &c.SuccessURL,
		CancelURL:             &c.CancelURL,
	}
	if c.Email != "" {
		params.CustomerEmail = &c.Email
	}
	if c.Bulgarian {
		params.Locale = stripe.String("bg")
	}
	params.SetIdempotencyKey("checkout-" + c.Key)
	session, err := s.client.V1CheckoutSessions.Create(ctx, params)
	if err != nil {
		return nil, problem(err)
	}
	return newSession(session), nil
}

// GetSession returns the current state of a payment page.
func (s *Stripe) GetSession(ctx context.Context, id string) (*Session, error) {
	session, err := s.client.V1CheckoutSessions.Retrieve(ctx, id, &stripe.CheckoutSessionRetrieveParams{Expand: []*string{stripe.String("payment_intent")}})
	if err != nil {
		return nil, problem(err)
	}
	return newSession(session), nil
}

// ExpireSession closes a payment page, so that it can no longer be paid. Stripe refuses
// if the page was just paid or has expired.
func (s *Stripe) ExpireSession(ctx context.Context, id string) error {
	if _, err := s.client.V1CheckoutSessions.Expire(ctx, id, nil); err != nil {
		return problem(err)
	}
	return nil
}

func newSession(from *stripe.CheckoutSession) *Session {
	session := &Session{Owner: ownerOf(from.Metadata), ID: from.ID, URL: from.URL, State: SessionOpen}
	intent := from.PaymentIntent
	if intent != nil {
		session.PaymentIntent = intent.ID
	}
	switch {
	case from.PaymentStatus == stripe.CheckoutSessionPaymentStatusPaid:
		session.State = SessionPaid
	case from.Status == stripe.CheckoutSessionStatusExpired:
		session.State = SessionExpired
	case from.Status == stripe.CheckoutSessionStatusComplete:
		session.State = SessionSubmitted
		if intent != nil && (intent.Status == stripe.PaymentIntentStatusRequiresPaymentMethod || intent.Status == stripe.PaymentIntentStatusCanceled) {
			session.State = SessionFailed
			if intent.LastPaymentError != nil {
				session.Problem = intent.LastPaymentError.Msg
			}
		}
	}
	return session
}

// Settlement is what reaches the Stripe balance for a payment. It can be in another
// currency than the payment.
type Settlement struct {
	Fee, Net     decimal.Decimal
	Currency     string
	ExchangeRate decimal.Decimal // 0 if the currency stayed the same
}

// GetSettlement returns nil if Stripe has not worked it out yet.
func (s *Stripe) GetSettlement(ctx context.Context, paymentIntent string) (*Settlement, error) {
	intent, err := s.client.V1PaymentIntents.Retrieve(ctx, paymentIntent, &stripe.PaymentIntentRetrieveParams{Expand: []*string{stripe.String("latest_charge.balance_transaction")}})
	if err != nil {
		return nil, problem(err)
	}
	if intent.LatestCharge == nil || intent.LatestCharge.BalanceTransaction == nil || intent.LatestCharge.BalanceTransaction.Currency == "" {
		return nil, nil
	}
	entry := intent.LatestCharge.BalanceTransaction
	currency := upper(entry.Currency)
	return &Settlement{Fee: fromMinor(entry.Fee, currency), Net: fromMinor(entry.Net, currency), Currency: currency, ExchangeRate: decimal.NewFromFloat(entry.ExchangeRate)}, nil
}

// RefundState tells where returned money is.
type RefundState string

const (
	RefundPending   RefundState = "pending"
	RefundSucceeded RefundState = "succeeded"
	RefundFailed    RefundState = "failed"
)

// Refund is money returned to a client.
type Refund struct {
	Owner
	ID            string
	RefundID      string // of this system; empty if it was made in the Dashboard
	PaymentIntent string
	Amount        decimal.Decimal
	Currency      string
	State         RefundState
	Problem       string
	CreatedAt     time.Time
}

// CreateRefund returns money. RefundID identifies the refund, so that a retry does not pay twice.
func (s *Stripe) CreateRefund(ctx context.Context, paymentIntent, refundID string, amount decimal.Decimal, currency string) (*Refund, error) {
	minor, err := toMinor(amount, currency)
	if err != nil {
		return nil, err
	}
	params := &stripe.RefundCreateParams{PaymentIntent: &paymentIntent, Amount: &minor, Metadata: map[string]string{"refund_id": refundID}}
	params.SetIdempotencyKey("refund-" + refundID)
	refund, err := s.client.V1Refunds.Create(ctx, params)
	if err != nil {
		return nil, problem(err)
	}
	return newRefund(refund), nil
}

// GetRefund returns the current state of a refund.
func (s *Stripe) GetRefund(ctx context.Context, id string) (*Refund, error) {
	refund, err := s.client.V1Refunds.Retrieve(ctx, id, &stripe.RefundRetrieveParams{Expand: []*string{stripe.String("payment_intent")}})
	if err != nil {
		return nil, problem(err)
	}
	return newRefund(refund), nil
}

// RefundsSince lists refunds created from a time on.
func (s *Stripe) RefundsSince(ctx context.Context, since time.Time) ([]Refund, error) {
	return s.refunds(ctx, &stripe.RefundListParams{CreatedRange: from(since)})
}

// RefundsOf lists the refunds of one payment.
func (s *Stripe) RefundsOf(ctx context.Context, paymentIntent string) ([]Refund, error) {
	return s.refunds(ctx, &stripe.RefundListParams{PaymentIntent: &paymentIntent})
}

func (s *Stripe) refunds(ctx context.Context, params *stripe.RefundListParams) ([]Refund, error) {
	params.Expand = []*string{stripe.String("data.payment_intent")}
	params.Limit = stripe.Int64(100)
	return collect(ctx, s.client.V1Refunds.List(ctx, params), func(r *stripe.Refund) Refund { return *newRefund(r) })
}

func newRefund(from *stripe.Refund) *Refund {
	currency := upper(from.Currency)
	refund := &Refund{ID: from.ID, RefundID: from.Metadata["refund_id"], Amount: fromMinor(from.Amount, currency), Currency: currency,
		State: RefundPending, CreatedAt: time.Unix(from.Created, 0).UTC()}
	if from.PaymentIntent != nil {
		refund.PaymentIntent, refund.Owner = from.PaymentIntent.ID, ownerOf(from.PaymentIntent.Metadata)
	}
	switch from.Status {
	case stripe.RefundStatusSucceeded:
		refund.State = RefundSucceeded
	case stripe.RefundStatusFailed, stripe.RefundStatusCanceled:
		refund.State, refund.Problem = RefundFailed, strings.ReplaceAll(string(from.FailureReason), "_", " ")
	}
	return refund
}

// Dispute is a payment that the client challenged at their bank.
type Dispute struct {
	Owner
	ID            string
	PaymentIntent string
	Amount        decimal.Decimal
	Currency      string
	Fee           decimal.Decimal // in FeeCurrency
	FeeCurrency   string
	Reason        string
	Status        string // as Stripe names it, e.g. needs_response
	ReplyBy       *time.Time
	CreatedAt     time.Time
}

// GetDispute returns the current state of a dispute.
func (s *Stripe) GetDispute(ctx context.Context, id string) (*Dispute, error) {
	dispute, err := s.client.V1Disputes.Retrieve(ctx, id, &stripe.DisputeRetrieveParams{Expand: []*string{stripe.String("payment_intent")}})
	if err != nil {
		return nil, problem(err)
	}
	return newDispute(dispute), nil
}

// DisputesSince lists disputes opened from a time on.
func (s *Stripe) DisputesSince(ctx context.Context, since time.Time) ([]Dispute, error) {
	params := &stripe.DisputeListParams{CreatedRange: from(since), Expand: []*string{stripe.String("data.payment_intent")}}
	params.Limit = stripe.Int64(100)
	return collect(ctx, s.client.V1Disputes.List(ctx, params), func(d *stripe.Dispute) Dispute { return *newDispute(d) })
}

func newDispute(from *stripe.Dispute) *Dispute {
	currency := upper(from.Currency)
	dispute := &Dispute{ID: from.ID, Amount: fromMinor(from.Amount, currency), Currency: currency, Reason: string(from.Reason), Status: string(from.Status),
		CreatedAt: time.Unix(from.Created, 0).UTC()}
	if from.PaymentIntent != nil {
		dispute.PaymentIntent, dispute.Owner = from.PaymentIntent.ID, ownerOf(from.PaymentIntent.Metadata)
	}
	if from.EvidenceDetails != nil && from.EvidenceDetails.DueBy > 0 {
		at := time.Unix(from.EvidenceDetails.DueBy, 0).UTC()
		dispute.ReplyBy = &at
	}
	for _, entry := range from.BalanceTransactions { // a won dispute can give the fee back
		dispute.FeeCurrency = upper(entry.Currency)
		dispute.Fee = dispute.Fee.Add(fromMinor(entry.Fee, dispute.FeeCurrency))
	}
	return dispute
}

// Payout is a transfer from the Stripe balance to the bank account.
type Payout struct {
	ID         string
	Amount     decimal.Decimal
	Currency   string
	ArrivesAt  time.Time
	Status     string // as Stripe names it, e.g. in_transit
	Automatic  bool
	Reconciled bool // its lines are complete; only automatic payouts have lines
	Problem    string
	CreatedAt  time.Time
}

// GetPayout returns the current state of a payout.
func (s *Stripe) GetPayout(ctx context.Context, id string) (*Payout, error) {
	payout, err := s.client.V1Payouts.Retrieve(ctx, id, nil)
	if err != nil {
		return nil, problem(err)
	}
	return newPayout(payout), nil
}

// PayoutsSince lists payouts created from a time on.
func (s *Stripe) PayoutsSince(ctx context.Context, since time.Time) ([]Payout, error) {
	params := &stripe.PayoutListParams{CreatedRange: from(since)}
	params.Limit = stripe.Int64(100)
	return collect(ctx, s.client.V1Payouts.List(ctx, params), func(p *stripe.Payout) Payout { return *newPayout(p) })
}

func newPayout(from *stripe.Payout) *Payout {
	currency := upper(from.Currency)
	return &Payout{ID: from.ID, Amount: fromMinor(from.Amount, currency), Currency: currency, ArrivesAt: time.Unix(from.ArrivalDate, 0).UTC(),
		Status: string(from.Status), Automatic: from.Automatic, Reconciled: from.Automatic && from.ReconciliationStatus == stripe.PayoutReconciliationStatusCompleted,
		Problem: from.FailureMessage, CreatedAt: time.Unix(from.Created, 0).UTC()}
}

// LineKind groups the lines of a payout.
type LineKind string

const (
	LinePayment LineKind = "payment"
	LineRefund  LineKind = "refund"
	LineDispute LineKind = "dispute"
	LineFee     LineKind = "fee"
	LineOther   LineKind = "other"
)

// Line is a change of the Stripe balance. Net is Amount less Fee.
type Line struct {
	ID            string
	Kind          LineKind
	Description   string
	PaymentIntent string // empty if it does not belong to a payment
	Amount        decimal.Decimal
	Fee           decimal.Decimal
	Net           decimal.Decimal
	Currency      string
	CreatedAt     time.Time
}

// PayoutLines lists what a payout consists of, without the payout itself.
func (s *Stripe) PayoutLines(ctx context.Context, payoutID string) ([]Line, error) {
	params := &stripe.BalanceTransactionListParams{Payout: &payoutID, Expand: []*string{stripe.String("data.source")}}
	params.Limit = stripe.Int64(100)
	entries, err := collect(ctx, s.client.V1BalanceTransactions.List(ctx, params), func(b *stripe.BalanceTransaction) *stripe.BalanceTransaction { return b })
	if err != nil {
		return nil, err
	}
	lines := []Line{}
	for _, entry := range entries {
		if entry.Type == stripe.BalanceTransactionTypePayout && (entry.Source == nil || entry.Source.ID == payoutID) {
			continue
		}
		lines = append(lines, newLine(entry))
	}
	return lines, nil
}

func newLine(from *stripe.BalanceTransaction) Line {
	currency := upper(from.Currency)
	line := Line{ID: from.ID, Kind: LineOther, Description: from.Description, Amount: fromMinor(from.Amount, currency), Fee: fromMinor(from.Fee, currency),
		Net: fromMinor(from.Net, currency), Currency: currency, CreatedAt: time.Unix(from.Created, 0).UTC()}
	switch category := string(from.ReportingCategory); category {
	case "charge", "charge_failure":
		line.Kind = LinePayment
	case "refund", "refund_failure", "partial_capture_reversal":
		line.Kind = LineRefund
	case "dispute", "dispute_reversal":
		line.Kind = LineDispute
	case "fee", "tax":
		line.Kind = LineFee
	}
	if source := from.Source; source != nil {
		var intent *stripe.PaymentIntent
		switch {
		case source.Charge != nil:
			intent = source.Charge.PaymentIntent
		case source.Refund != nil:
			intent = source.Refund.PaymentIntent
		case source.Dispute != nil:
			intent = source.Dispute.PaymentIntent
		}
		if intent != nil {
			line.PaymentIntent = intent.ID
		}
	}
	return line
}

// Event is a webhook message. It only says what changed; the change itself is asked from
// Stripe, because messages can come late, twice or in the wrong order.
type Event struct {
	ID       string
	Type     string
	ObjectID string
}

// ParseEvent verifies that a webhook message was sent by Stripe and is recent.
func (s *Stripe) ParseEvent(payload []byte, header string, at time.Time) (*Event, error) {
	if !s.HasWebhook() {
		return nil, apperr.ServiceUnavailable("the Stripe webhook secret is not configured")
	}
	if !slices.ContainsFunc(s.webhookSecrets, func(secret string) bool { return webhook.Verify(secret, header, payload, at) }) {
		return nil, apperr.InvalidArgument("invalid signature")
	}
	var event struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Livemode bool   `json:"livemode"`
		Data     struct {
			Object struct {
				ID string `json:"id"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &event); err != nil || event.ID == "" {
		return nil, apperr.InvalidArgument("invalid event")
	}
	if event.Livemode != s.Live() {
		return nil, apperr.InvalidArgument("the event and the Stripe key are not both live or both for testing")
	}
	return &Event{ID: event.ID, Type: event.Type, ObjectID: event.Data.Object.ID}, nil
}

// Refused reports whether Stripe definitely did not do what it was asked. After any other
// error, such as a timeout, it may have been done.
func Refused(err error) bool {
	var reply *stripe.Error
	if !errors.As(err, &reply) {
		return apperr.Is(err, apperr.CodeInvalidArgument) // not even sent
	}
	code := reply.HTTPStatusCode
	return code >= 400 && code < 500 && code != http.StatusConflict && code != http.StatusTooManyRequests
}

// problem turns an error of the SDK into one that can be shown.
func problem(err error) error {
	var reply *stripe.Error
	if !errors.As(err, &reply) {
		return apperr.Wrap(err, apperr.CodeServiceUnavailable, "Stripe cannot be reached, try again later")
	}
	switch code := reply.HTTPStatusCode; {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return apperr.Wrap(err, apperr.CodeServiceUnavailable, "Stripe does not accept the key, or the key lacks a permission")
	case code >= http.StatusInternalServerError || code == http.StatusConflict || code == http.StatusTooManyRequests:
		return apperr.Wrap(err, apperr.CodeServiceUnavailable, "Stripe is not available, try again later")
	}
	return apperr.Wrap(err, apperr.CodeUnprocessable, "Stripe: "+reply.Msg)
}

func from(since time.Time) *stripe.RangeQueryParams {
	return &stripe.RangeQueryParams{GreaterThanOrEqual: since.Unix()}
}

// collect reads all pages of a list.
func collect[T, V any](ctx context.Context, list *stripe.V1List[T], convert func(T) V) ([]V, error) {
	result := []V{}
	for item, err := range list.All(ctx) {
		if err != nil {
			return nil, problem(err)
		}
		result = append(result, convert(item))
	}
	return result, nil
}

func upper(currency stripe.Currency) string { return strings.ToUpper(string(currency)) }

// Currencies whose smallest unit is not a hundredth. Stripe wants amounts in ISK and UGX
// in hundredths although these have none, so theirs must be whole.
var (
	noDecimals    = []string{"BIF", "CLP", "DJF", "GNF", "JPY", "KMF", "KRW", "MGA", "PYG", "RWF", "VND", "VUV", "XAF", "XOF", "XPF"}
	wholeOnly     = []string{"ISK", "UGX"}
	threeDecimals = []string{"BHD", "JOD", "KWD", "OMR", "TND"}
)

func decimals(currency string) int32 {
	switch {
	case slices.Contains(noDecimals, currency):
		return 0
	case slices.Contains(threeDecimals, currency):
		return 3
	}
	return 2
}

// Supported reports whether invoices in a currency can be paid online.
func Supported(currency string) bool { return !slices.Contains(threeDecimals, currency) }

func toMinor(amount decimal.Decimal, currency string) (int64, error) {
	currency = strings.ToUpper(currency)
	if !Supported(currency) {
		return 0, apperr.InvalidArgument("online payment in %s is not supported", currency)
	}
	minor := amount.Shift(decimals(currency))
	if !minor.IsInteger() || !minor.IsPositive() || !minor.LessThan(decimal.New(1, 15)) || slices.Contains(wholeOnly, currency) && !amount.IsInteger() {
		return 0, apperr.InvalidArgument("%s is not a valid amount in %s", amount, currency)
	}
	return minor.IntPart(), nil
}

func fromMinor(minor int64, currency string) decimal.Decimal {
	return decimal.New(minor, -decimals(currency))
}

// Sign returns the signature header that Stripe would send. It is used in tests.
func Sign(secret string, payload []byte, at time.Time) string {
	return webhook.Sign(secret, payload, at)
}
