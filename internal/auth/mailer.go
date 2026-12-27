package auth

import (
	"context"
	"net/url"
	"strings"

	"github.com/ims-erp/system/internal/config"
	"github.com/ims-erp/system/internal/lang"
	"github.com/ims-erp/system/internal/mail"
	"github.com/ims-erp/system/pkg/logger"
)

// SMTPMailer sends password links by email.
type SMTPMailer struct {
	sender    *mail.Sender
	publicURL string
	logger    *logger.Logger
}

// NewSMTPMailer returns a mailer. Without an SMTP host it only logs that a mail was due.
func NewSMTPMailer(cfg config.SMTPConfig, publicURL string, log *logger.Logger) *SMTPMailer {
	return &SMTPMailer{sender: mail.NewSender(cfg), publicURL: strings.TrimSuffix(publicURL, "/"), logger: log}
}

// passwordMails is the text of the mail with a password link in each language.
var passwordMails = map[lang.Language]struct{ subject, open, ignore string }{
	lang.English: {"Set your password", "Open this link to choose your password:", "If you did not expect this email, ignore it."},
	lang.Bulgarian: {"Задайте паролата си", "Отворете тази връзка, за да изберете паролата си:",
		"Ако не сте очаквали този имейл, не му обръщайте внимание."},
}

// SendPasswordLink sends the link for choosing a password, in the language of the request.
func (m *SMTPMailer) SendPasswordLink(ctx context.Context, email, token string) error {
	if m.sender == nil {
		m.logger.Warn("No SMTP server is configured, so a password link was not sent")
		return nil
	}
	text := passwordMails[lang.From(ctx)]
	link := m.publicURL + "/reset-password?token=" + url.QueryEscape(token)
	return m.sender.Send(ctx, mail.Message{To: email, Subject: text.subject, Text: text.open + "\n\n" + link + "\n\n" + text.ignore})
}
