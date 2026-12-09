package httpapp

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"mission/internal/store"
)

type Mailer struct {
	address, host, from, mode, user, password string
}

func NewMailer(address, from, mode, user, password string) (*Mailer, error) {
	if address == "" {
		return nil, nil
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" {
		return nil, errors.New("MISSION_SMTP_ADDR benötigt Host und Port")
	}
	from, err = emailAddress(from)
	if err != nil {
		return nil, errors.New("Ungültige MISSION_SMTP_FROM-Adresse")
	}
	if mode == "" {
		mode = "starttls"
	}
	if mode != "starttls" && mode != "tls" && mode != "plain" || mode == "plain" && (user != "" || password != "") {
		return nil, errors.New("SMTP benötigt starttls, tls oder plain ohne Anmeldedaten")
	}
	return &Mailer{address, host, from, mode, user, password}, nil
}

func emailAddress(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	addr, err := mail.ParseAddress(value)
	if err != nil || addr.Address != value || len(value) > 254 || strings.ContainsAny(value, "\r\n") {
		return "", errors.New("Gib eine gültige E-Mail-Adresse ein.")
	}
	return strings.ToLower(value), nil
}

func (m *Mailer) Send(ctx context.Context, to, subject, content string) error {
	tlsConfig := &tls.Config{ServerName: m.host, MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	var connection net.Conn
	var err error
	if m.mode == "tls" {
		connection, err = (&tls.Dialer{NetDialer: dialer, Config: tlsConfig}).DialContext(ctx, "tcp", m.address)
	} else {
		connection, err = dialer.DialContext(ctx, "tcp", m.address)
	}
	if err != nil {
		return err
	}
	defer connection.Close()
	closeOnCancel := context.AfterFunc(ctx, func() { _ = connection.Close() })
	defer closeOnCancel()
	if err := connection.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
		return err
	}
	client, err := smtp.NewClient(connection, m.host)
	if err != nil {
		return err
	}
	defer client.Close()
	if m.mode == "starttls" {
		if err = client.StartTLS(tlsConfig); err != nil {
			return err
		}
	}
	if m.user != "" {
		if err = client.Auth(smtp.PlainAuth("", m.user, m.password, m.host)); err != nil {
			return err
		}
	}
	if err = client.Mail(m.from); err != nil {
		return err
	}
	if err = client.Rcpt(to); err != nil {
		return err
	}
	data, err := client.Data()
	if err != nil {
		return err
	}
	var message bytes.Buffer
	fmt.Fprintf(&message, "From: <%s>\r\nTo: <%s>\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", m.from, to, mime.QEncoding.Encode("UTF-8", subject), time.Now().Format(time.RFC1123Z))
	body := quotedprintable.NewWriter(&message)
	_, _ = body.Write([]byte(content))
	_ = body.Close()
	if _, err = data.Write(message.Bytes()); err != nil {
		return err
	}
	return data.Close()
}

func (m *Mailer) RunReminders(ctx context.Context, accounts store.Accounts, origin *url.URL) {
	if m == nil {
		return
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		for i := 0; i < 20 && ctx.Err() == nil; i++ {
			err := m.sendReminder(ctx, accounts, origin.String())
			if err != nil {
				if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
					slog.Warn("Mission-Wochenmail konnte nicht verarbeitet werden")
				}
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (m *Mailer) sendReminder(parent context.Context, accounts store.Accounts, origin string) error {
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	id, email, lease, err := accounts.ClaimReminder(ctx)
	if err != nil {
		return err
	}
	if err := m.Send(ctx, email, "Deine Woche in Mission", "Zeit für einen kurzen Wochenrückblick.\n\n"+origin+"/#/rueckblick\n\nWochenmail verwalten: "+origin+"/#/konto\n"); err != nil {
		return err
	}
	return accounts.FinishReminder(ctx, id, lease)
}
