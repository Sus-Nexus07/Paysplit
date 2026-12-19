package smtpnotifier

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

const defaultSMTPTimeout = 5 * time.Second

type Config struct {
	Host      string
	Port      int
	Username  string
	Password  string
	FromEmail string
	FromName  string
	Timeout   time.Duration
}

type Notifier struct {
	cfg Config
}

func NewNotifier(cfg Config) (*Notifier, error) {
	if strings.TrimSpace(cfg.Host) == "" {
		return nil, fmt.Errorf("smtp host is required")
	}
	if cfg.Port <= 0 {
		cfg.Port = 587
	}
	if strings.TrimSpace(cfg.FromEmail) == "" {
		return nil, fmt.Errorf("smtp from email is required")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultSMTPTimeout
	}
	return &Notifier{cfg: cfg}, nil
}

func (n *Notifier) SendEmail(ctx context.Context, msg provider.EmailMessage) error {
	return n.send(ctx, msg.ToEmail, msg.ToName, msg.Subject, msg.Text, msg.HTML)
}

func (n *Notifier) SendTransactionalEmail(ctx context.Context, msg service.EmailDispatchMessage) error {
	return n.send(ctx, msg.ToEmail, msg.ToName, msg.Subject, msg.Text, msg.HTML)
}

func (n *Notifier) send(ctx context.Context, toEmail, toName, subject, textBody, htmlBody string) error {
	to := strings.TrimSpace(toEmail)
	if to == "" {
		return fmt.Errorf("recipient email is required")
	}
	// Prevent header injection.
	if strings.ContainsAny(to, "\r\n") || strings.ContainsAny(subject, "\r\n") || strings.ContainsAny(toName, "\r\n") {
		return fmt.Errorf("invalid header characters in email")
	}

	sendCtx, cancel := context.WithTimeout(ctx, n.cfg.Timeout)
	defer cancel()

	addr := fmt.Sprintf("%s:%d", n.cfg.Host, n.cfg.Port)
	dialer := net.Dialer{Timeout: n.cfg.Timeout}
	conn, err := dialer.DialContext(sendCtx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("smtp dial %s: %w", addr, err)
	}
	_ = conn.SetDeadline(time.Now().Add(n.cfg.Timeout))

	client, err := smtp.NewClient(conn, n.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp client: %w", err)
	}
	defer client.Close()

	if ok, _ := client.Extension("STARTTLS"); ok {
		tlsCfg := &tls.Config{ServerName: n.cfg.Host, MinVersion: tls.VersionTLS12}
		if err := client.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
	}

	if strings.TrimSpace(n.cfg.Username) != "" {
		auth := smtp.PlainAuth("", n.cfg.Username, n.cfg.Password, n.cfg.Host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}

	if err := client.Mail(n.cfg.FromEmail); err != nil {
		return fmt.Errorf("smtp MAIL FROM: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("smtp RCPT TO: %w", err)
	}

	wc, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp DATA: %w", err)
	}
	fromHeader := n.cfg.FromEmail
	if strings.TrimSpace(n.cfg.FromName) != "" {
		fromHeader = fmt.Sprintf("%s <%s>", strings.ReplaceAll(n.cfg.FromName, "\r", ""), n.cfg.FromEmail)
	}
	boundary := "paysplit-mime-boundary"
	var b strings.Builder
	b.WriteString("From: " + fromHeader + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + subject + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: multipart/alternative; boundary=" + boundary + "\r\n\r\n")
	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n\r\n")
	b.WriteString(textBody + "\r\n\r\n")
	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: text/html; charset=UTF-8\r\n\r\n")
	b.WriteString(htmlBody + "\r\n\r\n")
	b.WriteString("--" + boundary + "--\r\n")

	if _, err := wc.Write([]byte(b.String())); err != nil {
		_ = wc.Close()
		return fmt.Errorf("smtp write body: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("smtp close data: %w", err)
	}
	return client.Quit()
}
