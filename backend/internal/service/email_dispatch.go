package service

import (
	"context"
	"html"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
)

const (
	defaultEmailSendTimeout = 5 * time.Second
	defaultEmailConcurrency = 4
	defaultEmailMaxAttempts = 5
	defaultEmailBackoffBase = 30 * time.Second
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

// DispatchEmail records a notification and enqueues a pending email job inside a single
// DB transaction without performing SMTP I/O on the HTTP request path.
func DispatchEmail(
	ctx context.Context,
	store repository.PaySplitStore,
	sender EmailSenderPort,
	_ *slog.Logger,
	userID, dedupeKey, eventType, subject, headline string,
	lines []string,
	mandatory bool,
) {
	if store == nil || userID == "" || sender == nil {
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

	_ = store.WithTx(ctx, func(tx repository.TxStore) error {
		profile, err := tx.GetProfile(ctx, userID)
		if err != nil || strings.TrimSpace(profile.Email) == "" {
			return err
		}

		prefs, err := tx.GetNotificationPreferences(ctx, userID)
		if err != nil {
			prefs = domain.NotificationPreferences{
				EmailEnabled:             true,
				SalaryReceivedEmail:      true,
				DisbursementReceiptEmail: true,
				FailedTransferEmail:      true,
			}
		}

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
		if !allowed {
			return nil
		}

		notif, err := tx.CreateNotificationReturningID(ctx, domain.Notification{
			UserID:      userID,
			Type:        eventType + "_email",
			Title:       subject,
			Message:     headline,
			Channel:     "email",
			EmailSent:   false,
			EmailStatus: "pending",
			DedupeKey:   dedupeKey,
		})
		if err != nil {
			return err
		}

		_, err = tx.CreateEmailJob(ctx, domain.EmailJob{
			NotificationID: notif.ID,
			UserID:         userID,
			DedupeKey:      dedupeKey,
			ToEmail:        profile.Email,
			ToName:         profile.FullName,
			Subject:        subject,
			TextBody:       textBuf.String(),
			HTMLBody:       htmlBuf.String(),
			Status:         "pending",
			MaxAttempts:    defaultEmailMaxAttempts,
			NextAttemptAt:  time.Now().UTC(),
		})
		return err
	})
}

// ProcessDueEmails claims due email jobs and delivers them with bounded concurrency,
// a 5-second per-send timeout, and exponential backoff retries.
func ProcessDueEmails(
	ctx context.Context,
	store repository.PaySplitStore,
	sender EmailSenderPort,
	logger *slog.Logger,
	limit int,
	backoffBase time.Duration,
) (sent int, failed int) {
	if store == nil || sender == nil {
		return 0, 0
	}
	if limit <= 0 {
		limit = 20
	}
	if backoffBase <= 0 {
		backoffBase = defaultEmailBackoffBase
	}

	var jobs []domain.EmailJob
	_ = store.WithTx(ctx, func(tx repository.TxStore) error {
		claimed, err := tx.ClaimDueEmailJobs(ctx, limit)
		if err != nil {
			return err
		}
		jobs = claimed
		return nil
	})
	if len(jobs) == 0 {
		return 0, 0
	}

	sem := make(chan struct{}, defaultEmailConcurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex

	for _, job := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(j domain.EmailJob) {
			defer wg.Done()
			defer func() { <-sem }()

			sendCtx, cancel := context.WithTimeout(ctx, defaultEmailSendTimeout)
			sendErr := sender.SendTransactionalEmail(sendCtx, EmailDispatchMessage{
				ToEmail: j.ToEmail,
				ToName:  j.ToName,
				Subject: j.Subject,
				Text:    j.TextBody,
				HTML:    j.HTMLBody,
			})
			cancel()

			if sendErr == nil {
				_ = store.WithTx(ctx, func(tx repository.TxStore) error {
					return tx.MarkEmailJobSent(ctx, j.ID)
				})
				mu.Lock()
				sent++
				mu.Unlock()
				return
			}

			nextAttempts := j.Attempts + 1
			finalFailed := nextAttempts >= j.MaxAttempts
			shift := nextAttempts - 1
			if shift > 6 {
				shift = 6
			}
			nextAt := time.Now().UTC().Add(backoffBase * (1 << shift))

			if logger != nil {
				logger.Warn("transactional_email_attempt_failed",
					"job_id", j.ID,
					"user_id", j.UserID,
					"attempts", nextAttempts,
					"final_failed", finalFailed,
					"error", sendErr,
				)
			}

			_ = store.WithTx(ctx, func(tx repository.TxStore) error {
				return tx.MarkEmailJobFailedOrRetry(ctx, j.ID, nextAttempts, &nextAt, sendErr.Error(), finalFailed)
			})
			if finalFailed {
				mu.Lock()
				failed++
				mu.Unlock()
			}
		}(job)
	}
	wg.Wait()
	return sent, failed
}
