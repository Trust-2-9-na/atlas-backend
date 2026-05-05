package utils

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"net/smtp"
	"strings"

	"atlas-erp/libs/configs"
)

type EmailMessage struct {
	To       []string
	Subject  string
	HTMLBody string
	TextBody string
}

type EmailService struct {
	cfg configs.Config
}

func NewEmailService() EmailService {
	return EmailService{cfg: configs.Load()}
}

func (s EmailService) Send(message EmailMessage) error {
	if s.cfg.SMTPHost == "" {
		return errors.New("SMTP_HOST is not configured")
	}
	if len(message.To) == 0 {
		return errors.New("email recipient is required")
	}
	if strings.TrimSpace(message.Subject) == "" {
		return errors.New("email subject is required")
	}

	host := strings.TrimSpace(s.cfg.SMTPHost)
	if strings.ContainsAny(host, " \t\r\n") {
		return errors.New("SMTP_HOST contains whitespace — fix .env (hostname must be a single token)")
	}
	if strings.Contains(host, "://") {
		return errors.New(`SMTP_HOST must not include a URL scheme — use e.g. smtp.gmail.com not smtp://...`)
	}
	port := strings.TrimSpace(s.cfg.SMTPPort)
	if port == "" {
		port = "587"
	}

	addr := host + ":" + port
	auth := smtp.PlainAuth("", strings.TrimSpace(s.cfg.SMTPUsername), strings.TrimSpace(s.cfg.SMTPPassword), host)

	var body bytes.Buffer
	from := fmt.Sprintf("%s <%s>", s.cfg.SMTPFromName, s.cfg.SMTPFromEmail)
	body.WriteString("From: " + from + "\r\n")
	body.WriteString("To: " + strings.Join(message.To, ",") + "\r\n")
	body.WriteString("Subject: " + message.Subject + "\r\n")
	body.WriteString("MIME-Version: 1.0\r\n")

	if message.HTMLBody != "" {
		body.WriteString(`Content-Type: text/html; charset="UTF-8"` + "\r\n\r\n")
		body.WriteString(message.HTMLBody)
	} else {
		body.WriteString(`Content-Type: text/plain; charset="UTF-8"` + "\r\n\r\n")
		body.WriteString(message.TextBody)
	}

	if err := smtp.SendMail(addr, auth, s.cfg.SMTPFromEmail, message.To, body.Bytes()); err != nil {
		return fmt.Errorf("SMTP delivery failed (server %s): %w — check SMTP_HOST (hostname only, e.g. smtp.gmail.com), SMTP_PORT, and credentials; many providers require an app-specific password", addr, err)
	}
	return nil
}

// SendTenantAdminCredentialsEmail emails workspace URL, login email, and temporary password to the initial tenant admin.
func SendTenantAdminCredentialsEmail(to, organizationName, tenantSlug, loginEmail, temporaryPassword string) error {
	cfg := configs.Load()
	workspaceURL := strings.TrimRight(cfg.AppBaseURL, "/") + "/auth/" + strings.TrimSpace(tenantSlug)
	orgEsc := html.EscapeString(strings.TrimSpace(organizationName))
	emailEsc := html.EscapeString(strings.TrimSpace(loginEmail))
	passEsc := html.EscapeString(strings.TrimSpace(temporaryPassword))
	htmlBody := fmt.Sprintf(`<!doctype html>
<html><body style="font-family: Arial, sans-serif; color: #111827;">
<p>%s has been registered on Atlas ERP.</p>
<p><strong>Workspace sign-in:</strong> <a href="%s">%s</a></p>
<p><strong>Email:</strong> %s</p>
<p><strong>Temporary password:</strong> <code style="font-size: 14px;">%s</code></p>
<p>Sign in with the temporary password, then choose a new password when prompted.</p>
<p style="font-size: 12px; color: #6b7280;">If you did not expect this message, contact your platform administrator.</p>
</body></html>`,
		orgEsc,
		workspaceURL, workspaceURL,
		emailEsc,
		passEsc,
	)
	textBody := fmt.Sprintf(`%s has been registered on Atlas ERP.

Workspace sign-in: %s
Email: %s
Temporary password: %s

Sign in with the temporary password, then choose a new password when prompted.`,
		strings.TrimSpace(organizationName),
		workspaceURL,
		strings.TrimSpace(loginEmail),
		strings.TrimSpace(temporaryPassword),
	)

	return NewEmailService().Send(EmailMessage{
		To:       []string{to},
		Subject:  "Your Atlas ERP workspace is ready",
		HTMLBody: htmlBody,
		TextBody: textBody,
	})
}

func SendInviteEmail(to, inviteURL string) error {
	cfg := configs.Load()
	html, err := RenderInviteEmail(cfg.SMTPFromName, inviteURL)
	if err != nil {
		return err
	}

	return NewEmailService().Send(EmailMessage{
		To:       []string{to},
		Subject:  "Activate your Atlas ERP account",
		HTMLBody: html,
		TextBody: "You have been invited to Atlas ERP. Activate your account: " + inviteURL,
	})
}
