// Package mail ports backend/src/modules/auth/email-sender.ts (nodemailer over SMTP_URL).
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

// Subject and body identical to SmtpPasswordResetEmailSender.
const (
	PasswordResetSubject = "Redefinição de senha — Controle de horas"
	passwordResetBody    = "Recebemos uma solicitação para redefinir sua senha. Use este link em até 30 minutos:\n%s\n\nSe não foi você, ignore este e-mail."
	defaultSMTPPort      = "587"
	defaultSMTPSPort     = "465"
	defaultDialTimeout   = 30 * time.Second
)

// SMTPPasswordResetSender implements auth.PasswordResetEmailSender.
//
// SMTP_URL follows nodemailer: smtp://[user:pass@]host[:587] (STARTTLS when the server offers it)
// or smtps://[user:pass@]host[:465] (implicit TLS). Unlike nodemailer, net/smtp refuses to send
// credentials over an unencrypted connection to a non-localhost server.
type SMTPPasswordResetSender struct {
	host     string
	address  string
	secure   bool
	auth     smtp.Auth
	from     string
	envelope string
}

func NewSMTPPasswordResetSender(smtpURL, from string) (*SMTPPasswordResetSender, error) {
	parsed, err := parseSMTPURL(smtpURL)
	if err != nil {
		return nil, fmt.Errorf("parse SMTP_URL: %w", err)
	}
	if parsed.Scheme != "smtp" && parsed.Scheme != "smtps" {
		return nil, errors.New("SMTP_URL must use smtp:// or smtps://")
	}
	host := parsed.Hostname()
	if host == "" {
		return nil, errors.New("SMTP_URL must include a host")
	}
	sender, err := parseSMTPFrom(from)
	if err != nil {
		return nil, fmt.Errorf("parse SMTP_FROM: %w", err)
	}
	from = sender.String()
	secure := parsed.Scheme == "smtps"
	port := parsed.Port()
	if port == "" {
		port = defaultSMTPPort
		if secure {
			port = defaultSMTPSPort
		}
	}
	result := &SMTPPasswordResetSender{
		host: host, address: net.JoinHostPort(host, port), secure: secure, from: from, envelope: sender.Address,
	}
	if parsed.User != nil && parsed.User.Username() != "" {
		password, _ := parsed.User.Password()
		result.auth = smtp.PlainAuth("", parsed.User.Username(), password, host)
	}
	return result, nil
}

// SendPasswordReset sends the reset link; ctx bounds the whole SMTP session.
func (s *SMTPPasswordResetSender) SendPasswordReset(ctx context.Context, recipient, resetURL string) error {
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(defaultDialTimeout)
	}
	dialer := &net.Dialer{Deadline: deadline}
	var connection net.Conn
	var err error
	if s.secure {
		connection, err = (&tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", s.address)
	} else {
		connection, err = dialer.DialContext(ctx, "tcp", s.address)
	}
	if err != nil {
		return fmt.Errorf("connect to SMTP server: %w", err)
	}
	defer connection.Close()
	if err := connection.SetDeadline(deadline); err != nil {
		return err
	}
	client, err := smtp.NewClient(connection, s.host)
	if err != nil {
		return fmt.Errorf("SMTP greeting: %w", err)
	}
	defer client.Close()
	if !s.secure {
		if supported, _ := client.Extension("STARTTLS"); supported {
			if err := client.StartTLS(&tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}); err != nil {
				return fmt.Errorf("SMTP STARTTLS: %w", err)
			}
		}
	}
	if s.auth != nil {
		if err := client.Auth(s.auth); err != nil {
			return fmt.Errorf("SMTP auth: %w", err)
		}
	}
	if err := client.Mail(s.envelope); err != nil {
		return fmt.Errorf("SMTP MAIL FROM: %w", err)
	}
	if err := client.Rcpt(recipient); err != nil {
		return fmt.Errorf("SMTP RCPT TO: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP DATA: %w", err)
	}
	if _, err := writer.Write(PasswordResetMessage(s.from, recipient, resetURL, time.Now())); err != nil {
		return fmt.Errorf("SMTP write: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("SMTP end of data: %w", err)
	}
	return client.Quit()
}

// PasswordResetMessage builds the RFC 5322 message (UTF-8, quoted-printable body).
func PasswordResetMessage(from, recipient, resetURL string, date time.Time) []byte {
	var body bytes.Buffer
	encoder := quotedprintable.NewWriter(&body)
	_, _ = encoder.Write([]byte(strings.ReplaceAll(fmt.Sprintf(passwordResetBody, resetURL), "\n", "\r\n")))
	_ = encoder.Close()

	var message bytes.Buffer
	headers := [][2]string{
		{"From", from},
		{"To", recipient},
		{"Subject", mime.QEncoding.Encode("utf-8", PasswordResetSubject)},
		{"Date", date.Format(time.RFC1123Z)},
		{"Message-ID", "<" + randomID() + "@controle-horas>"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	}
	for _, header := range headers {
		message.WriteString(header[0] + ": " + header[1] + "\r\n")
	}
	message.WriteString("\r\n")
	message.Write(body.Bytes())
	return message.Bytes()
}

func randomID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		panic(err)
	}
	return hex.EncodeToString(bytes)
}

// parseSMTPURL accepts nodemailer-style URLs, including app passwords pasted with spaces.
func parseSMTPURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err == nil {
		return parsed, nil
	}
	return url.Parse(encodeSMTPUserinfoSpaces(raw))
}

func encodeSMTPUserinfoSpaces(raw string) string {
	schemeSep := strings.Index(raw, "://")
	if schemeSep < 0 {
		return raw
	}
	rest := raw[schemeSep+3:]
	at := strings.LastIndex(rest, "@")
	if at < 0 {
		return raw
	}
	return raw[:schemeSep+3] + strings.ReplaceAll(rest[:at], " ", "%20") + "@" + rest[at+1:]
}

// parseSMTPFrom accepts "email@host" or "Name <email@host>", and also the nodemailer-friendly
// "Name email@host" form that Go's net/mail rejects with "no angle-addr".
func parseSMTPFrom(from string) (*netmail.Address, error) {
	trimmed := strings.TrimSpace(from)
	for len(trimmed) >= 2 && trimmed[0] == trimmed[len(trimmed)-1] && (trimmed[0] == '"' || trimmed[0] == '\'') {
		trimmed = strings.TrimSpace(trimmed[1 : len(trimmed)-1])
	}
	sender, err := netmail.ParseAddress(trimmed)
	if err == nil {
		return sender, nil
	}
	space := strings.LastIndex(trimmed, " ")
	if space < 0 {
		return nil, err
	}
	name := strings.Trim(strings.TrimSpace(trimmed[:space]), "\"'")
	email := strings.Trim(strings.TrimSpace(trimmed[space+1:]), "\"'<>")
	if name == "" || !strings.Contains(email, "@") {
		return nil, err
	}
	return netmail.ParseAddress(fmt.Sprintf("%s <%s>", name, email))
}
