package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/term"

	"mission/internal/auth"
	"mission/internal/httpapp"
	"mission/internal/library"
	"mission/internal/store"
	"mission/web"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("mission", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		args = []string{"serve"}
	}
	usage := "mission serve | mission create-admin <benutzername> | mission reset-password <benutzername> | mission reset-admin-password | mission link-oidc <benutzername> <authentik-uuid>"
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Println(usage)
		return nil
	case "serve", "reset-admin-password":
		if len(args) != 1 {
			return errors.New(usage)
		}
	case "create-admin", "reset-password":
		if len(args) != 2 {
			return errors.New(usage)
		}
	case "link-oidc":
		if len(args) != 3 {
			return errors.New(usage)
		}
	default:
		return errors.New(usage)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	db, err := pgxpool.New(startup, os.Getenv("DATABASE_URL"))
	if err != nil {
		return errors.New("invalid PostgreSQL connection configuration")
	}
	defer db.Close()
	if err := store.Migrate(startup, db); err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}
	accounts := store.Accounts{DB: db}
	if args[0] == "serve" {
		if err := bootstrapAdmin(startup, accounts); err != nil {
			return err
		}
		cancel()
		return serve(ctx, accounts)
	}
	cancel()
	if args[0] == "reset-admin-password" {
		return resetAdminPassword(ctx, accounts)
	}
	username, err := auth.Username(args[1])
	if err != nil {
		return err
	}
	if args[0] == "link-oidc" {
		return linkOIDC(ctx, accounts, username, args[2])
	}
	password, err := readPassword()
	if err != nil {
		return err
	}
	defer clear(password)

	command, cancelCommand := context.WithTimeout(ctx, 10*time.Second)
	defer cancelCommand()
	hash := auth.HashPassword(string(password))
	if args[0] == "create-admin" {
		err = accounts.CreateAdmin(command, username, hash)
	} else {
		err = accounts.ResetPassword(command, username, hash)
	}
	if err != nil {
		return err
	}
	fmt.Printf("Konto %q aktualisiert.\n", username)
	return nil
}

func configuredAdmin() (username, password string, err error) {
	name := os.Getenv("MISSION_ADMIN_USERNAME")
	if name == "" {
		name = "admin"
	}
	username, err = auth.Username(name)
	if err != nil {
		return "", "", fmt.Errorf("MISSION_ADMIN_USERNAME: %w", err)
	}
	password = os.Getenv("MISSION_ADMIN_PASSWORD")
	if password == "" {
		return "", "", errors.New("Setze MISSION_ADMIN_PASSWORD in der .env")
	}
	if err := auth.ValidatePassword(password); err != nil {
		return "", "", fmt.Errorf("MISSION_ADMIN_PASSWORD: %w", err)
	}
	return username, password, nil
}

func bootstrapAdmin(ctx context.Context, accounts store.Accounts) error {
	if os.Getenv("MISSION_ADMIN_PASSWORD") == "" {
		return nil
	}
	exists, err := accounts.HasAdmin(ctx)
	if err != nil || exists {
		return err
	}
	username, password, err := configuredAdmin()
	if err != nil {
		return err
	}
	if err := accounts.CreateAdmin(ctx, username, auth.HashPassword(password)); err != nil {
		if errors.Is(err, store.ErrAdminExists) {
			return nil
		}
		return fmt.Errorf("initial admin: %w", err)
	}
	slog.Info("Erstes Admin-Konto angelegt", "username", username)
	return nil
}

func resetAdminPassword(ctx context.Context, accounts store.Accounts) error {
	username, password, err := configuredAdmin()
	if err != nil {
		return err
	}
	command, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := accounts.ResetAdminPassword(command, username, auth.HashPassword(password)); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("Aktives Admin-Konto %q nicht gefunden", username)
		}
		return err
	}
	fmt.Printf("Passwort für Admin-Konto %q aktualisiert.\n", username)
	return nil
}

func serve(ctx context.Context, accounts store.Accounts) error {
	origin := os.Getenv("MISSION_ORIGIN")
	if origin == "" {
		origin = "http://localhost:8080"
	}
	parsed, err := httpapp.ParseOrigin(origin)
	if err != nil {
		return err
	}
	login, err := configuredOIDC(parsed)
	if err != nil {
		return err
	}
	assets := web.Assets()
	if _, err := fs.Stat(assets, "index.html"); err != nil {
		return errors.New("frontend missing: run npm ci and npm run build in web before building Mission")
	}
	address := os.Getenv("MISSION_ADDR")
	if address == "" {
		address = ":8080"
	}
	mail, err := httpapp.NewMailer(os.Getenv("MISSION_SMTP_ADDR"), os.Getenv("MISSION_SMTP_FROM"), os.Getenv("MISSION_SMTP_MODE"), os.Getenv("MISSION_SMTP_USER"), os.Getenv("MISSION_SMTP_PASSWORD"))
	if err != nil {
		return err
	}
	go mail.RunReminders(ctx, accounts, parsed)
	var databaseUI *url.URL
	if raw := os.Getenv("MISSION_DATABASE_UI"); raw != "" {
		databaseUI, err = httpapp.ParseOrigin(raw)
		if err != nil {
			return errors.New("MISSION_DATABASE_UI must be an HTTP(S) origin")
		}
	}
	knowledge := library.New(store.Planner{DB: accounts.DB})
	if target := os.Getenv("MISSION_OLLAMA_URL"); target != "" {
		origin, err := httpapp.ParseOrigin(target)
		if err != nil {
			return errors.New("MISSION_OLLAMA_URL must be an HTTP(S) origin")
		}
		knowledge.SetOllama(origin)
	}
	knowledge.Run(ctx)
	go func() {
		planner := store.Planner{DB: accounts.DB}
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			if err := planner.PurgeRemovedEntries(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("Abgelaufene Buchungen konnten nicht entfernt werden", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	server := &http.Server{
		Addr: address, Handler: httpapp.New(accounts, parsed, assets, mail, databaseUI, knowledge, login),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: time.Minute,
	}
	done := make(chan error, 1)
	go func() {
		slog.Info("Mission gestartet", "address", address, "origin", parsed)
		done <- server.ListenAndServe()
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func configuredOIDC(origin *url.URL) (*httpapp.OIDC, error) {
	return httpapp.NewOIDC(origin, os.Getenv("MISSION_OIDC_ISSUER"), os.Getenv("MISSION_OIDC_CLIENT_ID"),
		os.Getenv("MISSION_OIDC_CLIENT_SECRET"), os.Getenv("MISSION_OIDC_REDIRECT_URL"))
}

func linkOIDC(ctx context.Context, accounts store.Accounts, username, subject string) error {
	origin, err := httpapp.ParseOrigin(os.Getenv("MISSION_ORIGIN"))
	if err != nil {
		return err
	}
	login, err := configuredOIDC(origin)
	if err != nil {
		return err
	}
	if login == nil {
		return errors.New("OIDC ist für Mission noch nicht konfiguriert")
	}
	var uuid pgtype.UUID
	if err := uuid.Scan(subject); err != nil || !uuid.Valid {
		return errors.New("Gib die UUID des Authentik-Kontos an")
	}
	command, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := accounts.LinkOIDC(command, username, login.Issuer(), uuid.String()); err != nil {
		return err
	}
	fmt.Printf("Authentik-Konto mit %q verknüpft.\n", username)
	return nil
}

func readPassword() ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return nil, errors.New("ein interaktives Terminal ist für die Passworteingabe erforderlich")
	}
	fmt.Fprint(os.Stderr, "Passwort: ")
	first, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return nil, err
	}
	if err := auth.ValidatePassword(string(first)); err != nil {
		clear(first)
		return nil, err
	}
	fmt.Fprint(os.Stderr, "Passwort wiederholen: ")
	second, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	defer clear(second)
	if err != nil {
		clear(first)
		return nil, err
	}
	if !bytes.Equal(first, second) {
		clear(first)
		return nil, errors.New("die Passwörter stimmen nicht überein")
	}
	return first, nil
}
