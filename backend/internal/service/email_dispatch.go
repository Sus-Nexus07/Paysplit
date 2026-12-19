package service

import (
	"context"
	"html"
	"log/slog"
	"strings"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
)

type EmailDispatchMessage struct {
	ToEmail string
	ToName  string
	Subject string
	Text    string
	HTML    string
}

type EmailSenderPort interface {
	SendTransactionalEmail(ctx context.Context, msg EmailDispatchMessage) error
}

// DispatchEmail sends a preference-checked, deduped, HTML-escaped transactional email
// without ever failing or rolling back the caller's financial transaction.
func DispatchEmail(
	ctx context.Context,
	store repository.PaySplitStore,
	sender EmailSenderPort,
	logger *slog.Logger,
	userID, dedupeKey, eventType, subject, headline string,
	lines []string,
	mandatory bool,
) {
	if store == nil || userID == "" {
		return
	}

	var profile domain.Profile
	var prefs domain.NotificationPreferences
	var shouldSend bool

	_ = store.WithTx(ctx, func(tx repository.TxStore) error {
		p, err := tx.GetProfile(ctx, userID)
		if err != nil {
			return err
		}
		profile = p
		pr, err := tx.GetNotificationPreferences(ctx, userID)
		if err == nil {
			prefs = pr
		} else {
			prefs = domain.NotificationPreferences{
				EmailEnabled:             true,
				SalaryReceivedEmail:      true,
				DisbursementReceiptEmail: true,
				FailedTransferEmail:      true,
			}
		}

		// Check preferences (mandatory security/KYC notices bypass opt-outs).
		allowed := mandatory || prefs.EmailEnabled
		if allowed && !mandatory {
			switch eventType {
			case "salary_received":
				allowed = prefs.SalaryReceivedEmail
			case "disbursement_receipt":
				allowed = prefs.DisbursementReceiptEmail
			case "failed_transfer_alert":
				allowed = prefs.FailedTransferEmail
			}
		}
		shouldSend = allowed && sender != nil && strings.TrimSpace(profile.Email) != ""
		return nil
	})

	if !shouldSend {
		return
	}

	// Reserve dedupe key before sending so concurrent/repeated calls never double-send.
	reserved := false
	_ = store.WithTx(ctx, func(tx repository.TxStore) error {
		err := tx.CreateNotification(ctx, domain.Notification{
			UserID:    userID,
			Type:      eventType + "_email",
			Title:     subject,
			Message:   headline,
			Channel:   "email",
			EmailSent: true,
			DedupeKey: dedupeKey,
		})
		if err == nil {
			reserved = true
		}
		return err
	})
	if !reserved {
		return
	}

	var textBuf strings.Builder
	var htmlBuf strings.Builder
	textBuf.WriteString(headline + "\n\n")
	htmlBuf.WriteString("<!doctype html><html><body><h2>" + html.EscapeString(headline) + "</h2><ul>")
	for _, line := range lines {
		textBuf.WriteString("- " + line + "\n")
		htmlBuf.WriteString("<li>" + html.EscapeString(line) + "</li>")
	}
	htmlBuf.WriteString("</ul></body></html>")

	sendErr := sender.SendTransactionalEmail(ctx, EmailDispatchMessage{
		ToEmail: profile.Email,
		ToName:  profile.FullName,
		Subject: subject,
		Text:    textBuf.String(),
		HTML:    htmlBuf.String(),
	})

	if sendErr != nil {
		if logger != nil {
			logger.Warn("transactional_email_failed", "user_id", userID, "event_type", eventType, "dedupe_key", dedupeKey, "error", sendErr)
		}
		_ = store.WithTx(ctx, func(tx repository.TxStore) error {
			return tx.CreateNotification(ctx, domain.Notification{
				UserID:    userID,
				Type:      eventType + "_email_failed",
				Title:     subject,
				Message:   "Email delivery failed; in-app record preserved.",
				Channel:   "email",
				EmailSent: false,
			})
		})
		return
	}
}
