package smtpnotifier

import (
	"bufio"
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider"
)

func startFakeSMTPServer(t *testing.T) (string, int, *[]string, *sync.Mutex) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen fake smtp: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	var mu sync.Mutex
	var received []string

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				_, _ = c.Write([]byte("220 localhost ESMTP FakeSMTP\r\n"))
				inData := false
				var body strings.Builder
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if inData {
						if line == ".\r\n" || line == ".\n" {
							mu.Lock()
							received = append(received, body.String())
							mu.Unlock()
							inData = false
							_, _ = c.Write([]byte("250 OK\r\n"))
						} else {
							body.WriteString(line)
						}
						continue
					}
					upper := strings.ToUpper(strings.TrimSpace(line))
					switch {
					case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
						_, _ = c.Write([]byte("250-localhost\r\n250 OK\r\n"))
					case strings.HasPrefix(upper, "MAIL FROM:"), strings.HasPrefix(upper, "RCPT TO:"):
						_, _ = c.Write([]byte("250 OK\r\n"))
					case upper == "DATA":
						inData = true
						_, _ = c.Write([]byte("354 Start mail input\r\n"))
					case upper == "QUIT":
						_, _ = c.Write([]byte("221 Bye\r\n"))
						return
					default:
						_, _ = c.Write([]byte("250 OK\r\n"))
					}
				}
			}(conn)
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	return host, port, &received, &mu
}

func TestSMTPNotifier_SendEmail(t *testing.T) {
	host, port, received, mu := startFakeSMTPServer(t)
	n, err := NewNotifier(Config{
		Host:      host,
		Port:      port,
		FromEmail: "noreply@paysplit.local",
		FromName:  "PaySplit",
		Timeout:   2 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewNotifier: %v", err)
	}

	err = n.SendEmail(context.Background(), provider.EmailMessage{
		ToEmail: "ada@example.com",
		ToName:  "Ada Obi",
		Subject: "Salary received",
		Text:    "Your salary of NGN 100,000.00 arrived.",
		HTML:    "<p>Your salary of NGN 100,000.00 arrived.</p>",
	})
	if err != nil {
		t.Fatalf("SendEmail: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(*received) != 1 {
		t.Fatalf("expected 1 received email, got %d", len(*received))
	}
	if !strings.Contains((*received)[0], "Subject: Salary received") {
		t.Fatalf("unexpected email payload: %s", (*received)[0])
	}
}
