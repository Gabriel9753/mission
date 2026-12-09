package httpapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"mission/internal/auth"
	"mission/internal/store"
)

func (a *App) registerProfiles(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/account/mail", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := a.requireAccount(w, r); ok {
			writeJSON(w, 200, map[string]bool{"available": a.mail != nil})
		}
	})
	mux.HandleFunc("POST /api/v1/account/profile", a.profile)
	mux.HandleFunc("GET /api/v1/account/avatar", a.avatar)
	mux.HandleFunc("POST /api/v1/account/avatar", a.saveAvatar)
	mux.HandleFunc("POST /api/v1/account/password", a.limitAuth(a.changePassword))
	mux.HandleFunc("POST /api/v1/account/email", a.limitAuth(a.email))
	mux.HandleFunc("POST /api/v1/account/reminder", a.reminder)
	mux.HandleFunc("POST /api/v1/email/verify", a.limitAuth(func(w http.ResponseWriter, r *http.Request) { a.useLink(w, r, "verify") }))
	mux.HandleFunc("POST /api/v1/password/request", a.limitAuth(a.requestReset))
	mux.HandleFunc("POST /api/v1/password/reset", a.limitAuth(func(w http.ResponseWriter, r *http.Request) { a.useLink(w, r, "reset") }))
	mux.HandleFunc("GET /api/v1/admin/accounts", a.listAccounts)
	mux.HandleFunc("POST /api/v1/admin/accounts", a.limitAuth(a.manageAccount))
	mux.HandleFunc("POST /api/v1/admin/accounts/revoke-sessions", a.revokeAccountSessions)
}

func (a *App) mailReady(w http.ResponseWriter) bool {
	if a.mail != nil {
		return true
	}
	writeError(w, 503, "Mailversand ist für diese Mission-Instanz noch nicht eingerichtet.")
	return false
}

func (a *App) sendMail(w http.ResponseWriter, r *http.Request, to, subject, body string) bool {
	if err := a.mail.Send(r.Context(), to, subject, body); err != nil {
		slog.Warn("Mission konnte eine Mail nicht zustellen")
		writeError(w, 502, "Die Nachricht konnte nicht an den Mailserver übergeben werden.")
		return false
	}
	return true
}

func profileFields(w http.ResponseWriter, username, display string) (string, string, bool) {
	username, err := auth.Username(username)
	display = strings.TrimSpace(display)
	if err != nil {
		writeError(w, 400, err.Error())
		return "", "", false
	}
	if utf8.RuneCountInString(display) > 80 || strings.ContainsAny(display, "\r\n\x00") {
		writeError(w, 400, "Gib einen Anzeigenamen mit höchstens 80 Zeichen ein.")
		return "", "", false
	}
	return username, display, true
}

func profileProblem(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrUsernameTaken):
		writeError(w, 409, "Dieser Benutzername ist bereits vergeben.")
	case errors.Is(err, store.ErrEmailUsed):
		writeError(w, 409, "Diese E-Mail-Adresse ist bereits mit einem Konto verbunden.")
	case errors.Is(err, store.ErrAdminChange):
		writeError(w, 409, "Ändere dein eigenes Passwort im Profil. Deine Adminrechte bleiben aktiv.")
	case errors.Is(err, store.ErrEmailRequired):
		writeError(w, 400, "Bestätige zuerst deine E-Mail-Adresse.")
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, 404, "Dieser Eintrag wurde nicht gefunden.")
	default:
		failed(w, err)
	}
}

func (a *App) profile(w http.ResponseWriter, r *http.Request) {
	account, ok := a.requireAccount(w, r)
	if !ok {
		return
	}
	var input struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
	}
	if !decode(w, r, &input) {
		return
	}
	username, display, ok := profileFields(w, input.Username, input.DisplayName)
	if !ok {
		return
	}
	updated, err := a.accounts.UpdateProfile(r.Context(), account.ID, username, display)
	if err != nil {
		profileProblem(w, err)
		return
	}
	writeJSON(w, 200, updated)
}

func (a *App) avatar(w http.ResponseWriter, r *http.Request) {
	account, ok := a.requireAccount(w, r)
	if !ok {
		return
	}
	data, err := a.accounts.ReadAvatar(r.Context(), account.ID)
	if err != nil {
		profileProblem(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(data)
}

func (a *App) saveAvatar(w http.ResponseWriter, r *http.Request) {
	account, ok := a.requireAccount(w, r)
	if !ok {
		return
	}
	var input struct {
		Image string `json:"image"`
	}
	if !decodeLimit(w, r, &input, 3<<20) {
		return
	}
	var data []byte
	if input.Image != "" {
		raw, err := base64.StdEncoding.DecodeString(input.Image)
		if err != nil || len(raw) > 2<<20 {
			writeError(w, 400, "Wähle ein PNG- oder JPEG-Bild mit höchstens 2 MB.")
			return
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 4096 || config.Height > 4096 || format != "png" && format != "jpeg" {
			writeError(w, 400, "Das Bild muss ein gültiges PNG oder JPEG mit höchstens 4096 × 4096 Pixeln sein.")
			return
		}
		source, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			writeError(w, 400, "Das Bild konnte nicht gelesen werden.")
			return
		}
		bounds := source.Bounds()
		side := min(bounds.Dx(), bounds.Dy())
		size := min(256, side)
		x0 := bounds.Min.X + (bounds.Dx()-side)/2
		y0 := bounds.Min.Y + (bounds.Dy()-side)/2
		avatar := image.NewNRGBA(image.Rect(0, 0, size, size))
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				avatar.Set(x, y, source.At(x0+(2*x+1)*side/(2*size), y0+(2*y+1)*side/(2*size)))
			}
		}
		var buffer bytes.Buffer
		if err = png.Encode(&buffer, avatar); err != nil {
			failed(w, err)
			return
		}
		data = buffer.Bytes()
	}
	updated, err := a.accounts.UpdateAvatar(r.Context(), account.ID, data)
	if err != nil {
		profileProblem(w, err)
		return
	}
	writeJSON(w, 200, updated)
}

func (a *App) currentPassword(w http.ResponseWriter, r *http.Request, account store.Account, password string) []byte {
	hash, err := a.accounts.PasswordHash(r.Context(), account.Username)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		failed(w, err)
		return nil
	}
	if len(password) > 1024 || !auth.VerifyPassword(password, hash) {
		writeError(w, 400, "Das aktuelle Passwort ist falsch.")
		return nil
	}
	return hash
}

func (a *App) changePassword(w http.ResponseWriter, r *http.Request) {
	account, ok := a.requireAccount(w, r)
	if !ok {
		return
	}
	var input struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if !decode(w, r, &input) {
		return
	}
	if err := auth.ValidatePassword(input.Password); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	hash := a.currentPassword(w, r, account, input.Current)
	if hash == nil {
		return
	}
	if err := a.accounts.ChangePassword(r.Context(), account.ID, hash, auth.HashPassword(input.Password), sessionHash(r)); err != nil {
		profileProblem(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a *App) email(w http.ResponseWriter, r *http.Request) {
	account, ok := a.requireAccount(w, r)
	if !ok {
		return
	}
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Remove   bool   `json:"remove"`
	}
	if !decode(w, r, &input) {
		return
	}
	if a.currentPassword(w, r, account, input.Password) == nil {
		return
	}
	if input.Remove {
		updated, err := a.accounts.RemoveEmail(r.Context(), account.ID)
		if err != nil {
			profileProblem(w, err)
			return
		}
		writeJSON(w, 200, updated)
		return
	}
	if !a.mailReady(w) {
		return
	}
	address, err := emailAddress(input.Email)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if account.Email != nil && *account.Email == address {
		writeJSON(w, 200, account)
		return
	}
	token, digest := auth.NewToken()
	if err := a.accounts.BeginVerifyEmail(r.Context(), account.ID, address, digest); err != nil {
		profileProblem(w, err)
		return
	}
	if !a.sendMail(w, r, address, "E-Mail-Adresse für Mission bestätigen", "Bestätige deine E-Mail-Adresse innerhalb von 24 Stunden.\n\n"+a.origin+"/#/email-bestaetigen/"+token+"\n") {
		return
	}
	account.PendingEmail = &address
	writeJSON(w, 200, account)
}

func (a *App) reminder(w http.ResponseWriter, r *http.Request) {
	account, ok := a.requireAccount(w, r)
	if !ok {
		return
	}
	var input struct {
		Enabled bool `json:"enabled"`
	}
	if !decode(w, r, &input) || input.Enabled && !a.mailReady(w) {
		return
	}
	updated, err := a.accounts.SetReminder(r.Context(), account.ID, input.Enabled)
	if err != nil {
		profileProblem(w, err)
		return
	}
	writeJSON(w, 200, updated)
}

func (a *App) requestReset(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email string `json:"email"`
	}
	if !decode(w, r, &input) || !a.mailReady(w) {
		return
	}
	address, err := emailAddress(input.Email)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	token, digest := auth.NewToken()
	if err = a.accounts.BeginReset(r.Context(), address, digest); err == nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
			defer cancel()
			if err := a.mail.Send(ctx, address, "Passwort für Mission zurücksetzen", "Dieser Link ist 30 Minuten gültig.\n\n"+a.origin+"/#/passwort-neu/"+token+"\n"); err != nil {
				slog.Warn("Mission konnte eine Mail nicht zustellen")
			}
		}()
	} else if !errors.Is(err, pgx.ErrNoRows) {
		failed(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a *App) useLink(w http.ResponseWriter, r *http.Request, purpose string) {
	var input struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decode(w, r, &input) {
		return
	}
	digest := auth.TokenHash(input.Token)
	if digest == nil {
		writeError(w, 410, "Der Link ist ungültig oder abgelaufen.")
		return
	}
	var password []byte
	if purpose == "reset" {
		if err := auth.ValidatePassword(input.Password); err != nil {
			writeError(w, 400, err.Error())
			return
		}
		password = auth.HashPassword(input.Password)
	}
	if err := a.accounts.UseLink(r.Context(), digest, purpose, password); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, 410, "Der Link ist ungültig oder abgelaufen.")
			return
		}
		profileProblem(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a *App) requireAdmin(w http.ResponseWriter, r *http.Request) (store.Account, bool) {
	account, ok := a.requireAccount(w, r)
	if ok && !account.Admin {
		writeError(w, 403, "Diese Aktion braucht Adminrechte.")
		return account, false
	}
	return account, ok
}

func (a *App) listAccounts(w http.ResponseWriter, r *http.Request) {
	admin, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	users, err := a.accounts.ListManaged(r.Context(), admin.ID)
	if err != nil {
		failed(w, err)
		return
	}
	writeJSON(w, 200, users)
}

func (a *App) manageAccount(w http.ResponseWriter, r *http.Request) {
	admin, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	var input struct {
		ID          int64  `json:"id"`
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Admin       bool   `json:"admin"`
		Disabled    bool   `json:"disabled"`
		Password    string `json:"password"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.ID < 0 {
		writeError(w, 400, "Wähle ein gültiges Konto.")
		return
	}
	if input.ID == 0 && (input.Password == "" || input.Disabled) {
		writeError(w, 400, "Ein neues Konto braucht ein Passwort und wird aktiv angelegt.")
		return
	}
	username, name, ok := profileFields(w, input.Username, input.DisplayName)
	if !ok {
		return
	}
	var hash []byte
	if input.Password != "" {
		if err := auth.ValidatePassword(input.Password); err != nil {
			writeError(w, 400, err.Error())
			return
		}
		hash = auth.HashPassword(input.Password)
	}
	if input.ID == 0 {
		if err := a.accounts.CreateManaged(r.Context(), admin.ID, username, name, input.Admin, hash); err != nil {
			profileProblem(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := a.accounts.UpdateManaged(r.Context(), admin.ID, input.ID, username, name, input.Admin, input.Disabled, hash); err != nil {
		profileProblem(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a *App) revokeAccountSessions(w http.ResponseWriter, r *http.Request) {
	admin, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	var input struct {
		ID int64 `json:"id"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.ID <= 0 {
		writeError(w, 400, "Wähle ein gültiges Konto.")
		return
	}
	if err := a.accounts.RevokeManagedSessions(r.Context(), admin.ID, input.ID, sessionHash(r)); err != nil {
		profileProblem(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
