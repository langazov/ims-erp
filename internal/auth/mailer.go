package auth

import (
	"context"
	"fmt"
	"net/smtp"
	"net/url"
	"strings"

	"github.com/ims-erp/system/internal/config"
	"github.com/ims-erp/system/pkg/logger"
)

// SMTPMailer sends password links by email.
type SMTPMailer struct {
	config    config.SMTPConfig
	publicURL string
	logger    *logger.Logger
}

// NewSMTPMailer returns a mailer. Without an SMTP host it only logs that a mail was due.
func NewSMTPMailer(cfg config.SMTPConfig, publicURL string, log *logger.Logger) *SMTPMailer {
	return &SMTPMailer{config: cfg, publicURL: strings.TrimSuffix(publicURL, "/"), logger: log}
}

// SendPasswordLink sends the link for choosing a password.
func (m *SMTPMailer) SendPasswordLink(_ context.Context, email, token string) error {
	if m.config.Host == "" {
		m.logger.Warn("No SMTP server is configured, so a password link was not sent")
		return nil
	}
	if strings.ContainsAny(email, "\r\n") {
		return fmt.Errorf("invalid email address")
	}
	link := m.publicURL + "/reset-password?token=" + url.QueryEscape(token)
	message := "From: " + m.config.From + "\r\nTo: " + email + "\r\nSubject: Set your password\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
		"Open this link to choose your password:\r\n\r\n" + link + "\r\n\r\n" +
		"If you did not expect this email, ignore it.\r\n"

	var credentials smtp.Auth
	if m.config.Username != "" {
		credentials = smtp.PlainAuth("", m.config.Username, m.config.Password, m.config.Host)
	}
	address := fmt.Sprintf("%s:%d", m.config.Host, m.config.Port)
	if err := smtp.SendMail(address, credentials, m.config.From, []string{email}, []byte(message)); err != nil {
		return fmt.Errorf("failed to send mail: %w", err)
	}
	return nil
}
