package einvoice

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ims-erp/system/pkg/webhook"
)

// Message is an e-invoice on its way to a client.
type Message struct {
	ID       string // stays the same when the message is sent again
	Number   string
	Sender   string // electronic address, "scheme:number"
	Receiver string
	Document []byte
}

// RefusedError is a refusal by the provider that sending again will not change.
type RefusedError struct{ Reason string }

func (e *RefusedError) Error() string { return e.Reason }

// Provider connects to a service that exchanges e-invoices, such as a Peppol access
// point. Each has its own API; this one speaks a plain HTTP form that a small adapter
// can translate. DEVELOPMENT.md describes it.
type Provider struct {
	url    string
	key    string
	secret string
	client *http.Client
}

// NewProvider returns nil if no address is set.
func NewProvider(address, key, webhookSecret string) (*Provider, error) {
	if address == "" {
		return nil, nil
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || parsed.Scheme != "https" && parsed.Scheme != "http" {
		return nil, fmt.Errorf("the address of the e-invoice provider is not valid: %s", address)
	}
	return &Provider{url: address, key: key, secret: webhookSecret, client: &http.Client{
		Timeout: 30 * time.Second,
		// A redirect would carry the invoice to another place
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// Send hands a message to the provider and returns the provider's ID for it.
func (p *Provider) Send(ctx context.Context, message Message) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(message.Document))
	if err != nil {
		return "", fmt.Errorf("failed to create the request: %w", err)
	}
	for name, value := range map[string]string{"Content-Type": "application/xml", "Accept": "application/json", "Idempotency-Key": message.ID,
		"X-Document-Number": url.QueryEscape(message.Number), "X-Sender": message.Sender, "X-Receiver": message.Receiver} {
		request.Header.Set(name, value)
	}
	if p.key != "" {
		request.Header.Set("Authorization", "Bearer "+p.key)
	}
	response, err := p.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("the e-invoice provider cannot be reached: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<16))
	if err != nil {
		return "", fmt.Errorf("failed to read the reply of the e-invoice provider: %w", err)
	}
	var reply struct {
		ID      string `json:"id"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &reply)
	switch code := response.StatusCode; {
	case code >= 200 && code < 300:
		return reply.ID, nil
	case code == http.StatusBadRequest || code == http.StatusNotFound || code == http.StatusConflict || code == http.StatusUnprocessableEntity:
		reason := strings.TrimSpace(reply.Message)
		if reason == "" {
			reason = fmt.Sprintf("refused with status %d", code)
		}
		return "", &RefusedError{reason}
	default:
		return "", fmt.Errorf("the e-invoice provider answered with status %d", code)
	}
}

// Verify reports whether an incoming message was signed by the provider.
func (p *Provider) Verify(header string, payload []byte, at time.Time) bool {
	return webhook.Verify(p.secret, header, payload, at)
}
