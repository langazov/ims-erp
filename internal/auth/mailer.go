package auth

import (
	"context"
	"fmt"
	"mime"
	"net/smtp"
	"net/url"
	"strings"

	"github.com/ims-erp/system/internal/config"
	"github.com/ims-erp/system/internal/lang"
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

// passwordMails is the text of the mail with a password link in each language.
var passwordMails = map[lang.Language]struct{ subject, open, ignore string }{
	lang.English: {"Set your password", "Open this link to choose your password:", "If you did not expect this email, ignore it."},
	lang.Bulgarian: {"Задайте паролата си", "Отворете тази връзка, за да изберете паролата си:",
		"Ако не сте очаквали този имейл, не му обръщайте внимание."},
}

// SendPasswordLink sends the link for choosing a password, in the language of the request.
func (m *SMTPMailer) SendPasswordLink(ctx context.Context, email, token string) error {
	if m.config.Host == "" {
		m.logger.Warn("No SMTP server is configured, so a password link was not sent")
		return nil
	}
	if strings.ContainsAny(email, "\r\n") {
		return fmt.Errorf("invalid email address")
	}
	text := passwordMails[lang.From(ctx)]
	link := m.publicURL + "/reset-password?token=" + url.QueryEscape(token)
	message := "From: " + m.config.From + "\r\nTo: " + email + "\r\nSubject: " + mime.QEncoding.Encode("utf-8", text.subject) + "\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" +
		text.open + "\r\n\r\n" + link + "\r\n\r\n" + text.ignore + "\r\n"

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
