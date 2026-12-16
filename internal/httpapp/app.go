package httpapp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/time/rate"

	"mission/internal/auth"
	"mission/internal/library"
	"mission/internal/store"
)

const sessionCookie = "mission_session"
const sessionLifetime = 30 * 24 * time.Hour

type App struct {
	accounts  store.Accounts
	origin    string
	secure    bool
	authLimit *rate.Limiter
	authSlots chan struct{}
	mail      *Mailer
	library   *library.Service
}

func New(accounts store.Accounts, origin *url.URL, assets fs.FS, mail *Mailer, databaseUI *url.URL, knowledge *library.Service, login *OIDC) http.Handler {
	app := &App{
		accounts: accounts, origin: origin.String(), secure: origin.Scheme == "https",
		authLimit: rate.NewLimiter(1, 12), authSlots: make(chan struct{}, 2), mail: mail, library: knowledge,
	}
	api := http.NewServeMux()
	api.HandleFunc("GET /api/v1/session", app.session)
	api.HandleFunc("POST /api/v1/session", app.limitAuth(app.login))
	api.HandleFunc("GET /api/v1/auth/oidc", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"enabled": login != nil})
	})
	api.HandleFunc("POST /api/v1/logout", app.logout)
	api.HandleFunc("POST /api/v1/preferences", app.preferences)
	api.HandleFunc("POST /api/v1/invitations", app.invite)
	api.HandleFunc("POST /api/v1/invitations/accept", app.limitAuth(app.accept))
	app.registerProfiles(api)
	app.registerPlanner(api)
	api.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "Dieser API-Endpunkt existiert nicht.")
	})

	mux := http.NewServeMux()
	mux.Handle("/api/", app.protect(api))
	app.registerClipper(mux)
	if login != nil {
		mux.HandleFunc("GET /auth/oidc/start", login.start)
		mux.HandleFunc("GET "+oidcCallbackPath, app.oidcCallback(login))
	}
	if databaseUI != nil {
		mux.Handle(databasePath, app.databaseTools(databaseUI, origin.Host))
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := accounts.DB.Ping(r.Context()); err != nil {
			writeError(w, http.StatusServiceUnavailable, "PostgreSQL ist nicht erreichbar.")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	files := http.FileServerFS(assets)
	mux.Handle("GET /assets/", files)
	serveShell := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, assets, "index.html")
	}
	mux.HandleFunc("GET /{$}", serveShell)
	mux.HandleFunc("GET /erfassen", serveShell)
	mux.HandleFunc("POST /teilen", serveShareTarget(assets))
	for _, name := range []string{"manifest.webmanifest", "sw.js"} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache")
			if name == "manifest.webmanifest" {
				w.Header().Set("Content-Type", "application/manifest+json")
			}
			http.ServeFileFS(w, r, assets, name)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; media-src 'self' https://deephouse-radio.com https://ice.bassdrive.net https://stream.zeno.fm https://*.surfernetwork.com; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		mux.ServeHTTP(w, r)
	})
}

func (a *App) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodPost {
			origin := r.Header.Get("Origin")
			site := r.Header.Get("Sec-Fetch-Site")
			if (origin != "" && origin != a.origin) || site == "cross-site" {
				writeError(w, http.StatusForbidden, "Die Anfrage stammt von einer anderen Website.")
				return
			}
			if !requiresJSON(w, r) {
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func requiresJSON(w http.ResponseWriter, r *http.Request) bool {
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Die API erwartet JSON.")
		return false
	}
	return true
}

func (a *App) limitAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case a.authSlots <- struct{}{}:
			defer func() { <-a.authSlots }()
		default:
			w.Header().Set("Retry-After", "2")
			writeError(w, http.StatusTooManyRequests, "Zu viele Anfragen. Versuche es gleich erneut.")
			return
		}
		if !a.authLimit.Allow() {
			w.Header().Set("Retry-After", "2")
			writeError(w, http.StatusTooManyRequests, "Zu viele Anfragen. Versuche es gleich erneut.")
			return
		}
		next(w, r)
	}
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Token    string `json:"token,omitempty"`
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	username, hash, valid := a.verifyCredentials(w, r)
	if !valid {
		return
	}
	token, digest := auth.NewToken()
	account, err := a.accounts.SignIn(r.Context(), username, hash, digest)
	if errors.Is(err, pgx.ErrNoRows) {
		invalidLogin(w)
		return
	}
	if err != nil {
		failed(w, err)
		return
	}
	a.setCookie(w, token, int(sessionLifetime.Seconds()))
	writeJSON(w, http.StatusOK, account)
}

func (a *App) verifyCredentials(w http.ResponseWriter, r *http.Request) (string, []byte, bool) {
	var input credentials
	if !decode(w, r, &input) {
		return "", nil, false
	}
	username, err := auth.Username(input.Username)
	if err != nil || auth.ValidatePassword(input.Password) != nil {
		invalidLogin(w)
		return "", nil, false
	}
	ctx := r.Context()
	hash, err := a.accounts.PasswordHash(ctx, username)
	if errors.Is(err, pgx.ErrNoRows) {
		// Unknown accounts take approximately the same work as a wrong password.
		_ = auth.VerifyPassword(input.Password, make([]byte, 48))
		invalidLogin(w)
		return "", nil, false
	}
	if err != nil {
		failed(w, err)
		return "", nil, false
	}
	if !auth.VerifyPassword(input.Password, hash) {
		invalidLogin(w)
		return "", nil, false
	}
	return username, hash, true
}

func (a *App) session(w http.ResponseWriter, r *http.Request) {
	if account, ok := a.requireAccount(w, r); ok {
		writeJSON(w, http.StatusOK, account)
	}
}

func (a *App) preferences(w http.ResponseWriter, r *http.Request) {
	account, ok := a.requireAccount(w, r)
	if !ok {
		return
	}
	var input store.Preferences
	if !decode(w, r, &input) {
		return
	}
	if input.Timezone != nil {
		zone := strings.TrimSpace(*input.Timezone)
		_, err := time.LoadLocation(zone)
		if err != nil || (zone != "UTC" && !strings.Contains(zone, "/")) || len(zone) > 100 {
			writeError(w, http.StatusBadRequest, "Wähle eine gültige Zeitzone wie Europe/Berlin oder UTC.")
			return
		}
		input.Timezone = &zone
	}
	for _, option := range []struct {
		value   *string
		allowed []string
		message string
	}{
		{input.Theme, []string{"dark", "light", "sepia", "system"}, "Wähle ein verfügbares Erscheinungsbild."},
		{input.Language, []string{"de", "en"}, "Wähle Deutsch oder Englisch."},
		{input.Palette, []string{"mint", "amber", "lavender", "ocean", "rose", "pine", "indigo", "copper"}, "Wähle eine verfügbare Farbpalette."},
		{input.Font, []string{"inter", "mono", "serif", "atkinson"}, "Wähle eine verfügbare Schrift."},
		{input.FocusStation, []string{"lofi-dusk", "lofi-study", "lofi-rain", "lofi-tape", "deep-house", "liquid-dnb", "gaming-chilled", "brown", "pink", "white", "live-deep-house", "live-bassdrive", "live-lofi"}, "Wähle einen verfügbaren Sender."},
	} {
		if option.value != nil && !slices.Contains(option.allowed, *option.value) {
			writeError(w, http.StatusBadRequest, option.message)
			return
		}
	}
	if input.FocusVolume != nil && (*input.FocusVolume < 0 || *input.FocusVolume > 100) {
		writeError(w, http.StatusBadRequest, "Die Lautstärke muss zwischen 0 und 100 liegen.")
		return
	}
	if input.FocusModules != nil && !store.ValidFocusModules(*input.FocusModules) {
		writeError(w, http.StatusBadRequest, "Jedes Fokusmodul muss genau einmal in der Liste stehen.")
		return
	}
	if input.ShareCollectionID != nil && *input.ShareCollectionID < 0 {
		writeError(w, http.StatusBadRequest, "Wähle eine gültige Collection.")
		return
	}
	updated, err := a.accounts.SetPreferences(r.Context(), account.ID, input)
	if errors.Is(err, store.ErrUnavailableCollection) {
		writeError(w, http.StatusBadRequest, "Diese Collection ist nicht verfügbar.")
		return
	}
	if err != nil {
		failed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if digest := sessionHash(r); digest != nil {
		if err := a.accounts.DeleteSession(r.Context(), digest); err != nil {
			failed(w, err)
			return
		}
	}
	a.setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) invite(w http.ResponseWriter, r *http.Request) {
	account, ok := a.requireAccount(w, r)
	if !ok {
		return
	}
	if !account.Admin {
		writeError(w, http.StatusForbidden, "Nur Administratoren können Einladungen erstellen.")
		return
	}
	if !decode(w, r, &struct{}{}) {
		return
	}
	token, digest := auth.NewToken()
	if err := a.accounts.CreateInvite(r.Context(), account.ID, digest); err != nil {
		failed(w, err)
		return
	}
	link := a.origin + "/#/einladung/" + token
	writeJSON(w, http.StatusCreated, map[string]string{"url": link})
}

func (a *App) accept(w http.ResponseWriter, r *http.Request) {
	var input credentials
	if !decode(w, r, &input) {
		return
	}
	inviteHash := auth.TokenHash(input.Token)
	if inviteHash == nil {
		writeError(w, http.StatusGone, "Diese Einladung ist ungültig, abgelaufen oder bereits verwendet.")
		return
	}
	username, err := auth.Username(input.Username)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := auth.ValidatePassword(input.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	token, digest := auth.NewToken()
	account, err := a.accounts.AcceptInvite(r.Context(), username, inviteHash, auth.HashPassword(input.Password), digest)
	switch {
	case errors.Is(err, store.ErrInvalidInvite):
		writeError(w, http.StatusGone, "Diese Einladung ist ungültig, abgelaufen oder bereits verwendet.")
	case errors.Is(err, store.ErrUsernameTaken):
		writeError(w, http.StatusConflict, "Dieser Benutzername ist bereits vergeben.")
	case errors.Is(err, store.ErrEmailUsed):
		writeError(w, http.StatusConflict, "Für diese E-Mail-Adresse besteht bereits ein Konto.")
	case err != nil:
		failed(w, err)
	default:
		// Retire any previous session carried by this browser before replacing it.
		if previous := sessionHash(r); previous != nil {
			if err := a.accounts.DeleteSession(r.Context(), previous); err != nil {
				slog.Warn("could not retire previous session", "error", err)
			}
		}
		a.setCookie(w, token, int(sessionLifetime.Seconds()))
		writeJSON(w, http.StatusCreated, account)
	}
}

func (a *App) requireAccount(w http.ResponseWriter, r *http.Request) (store.Account, bool) {
	if digest := sessionHash(r); digest != nil {
		account, err := a.accounts.SessionAccount(r.Context(), digest)
		if err == nil {
			return account, true
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			failed(w, err)
			return store.Account{}, false
		}
	}
	writeError(w, http.StatusUnauthorized, "Bitte melde dich an.")
	return store.Account{}, false
}

func sessionHash(r *http.Request) []byte {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil
	}
	return auth.TokenHash(cookie.Value)
}

func (a *App) setCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode,
	})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	return decodeLimit(w, r, dst, 8<<10)
}

func decodeLimit(w http.ResponseWriter, r *http.Request, dst any, max int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, max))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "Die Anfrage enthält keine gültigen Daten.")
		return false
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "Die Anfrage enthält keine gültigen Daten.")
		return false
	}
	return true
}

func invalidLogin(w http.ResponseWriter) {
	writeError(w, http.StatusUnauthorized, "Benutzername oder Passwort ist falsch.")
}

func failed(w http.ResponseWriter, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		writeError(w, http.StatusGatewayTimeout, "Der Server braucht zu lange. Bitte lade die Ansicht erneut.")
		return
	}
	slog.Error("request failed", "error", err)
	writeError(w, http.StatusInternalServerError, "Die Anfrage konnte nicht verarbeitet werden.")
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func ParseOrigin(raw string) (*url.URL, error) {
	origin, err := url.Parse(strings.TrimSuffix(raw, "/"))
	if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") ||
		origin.Hostname() == "" || origin.User != nil || origin.Path != "" ||
		origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" || strings.Contains(raw, "#") {
		return nil, errors.New("MISSION_ORIGIN must be an HTTP(S) origin, for example http://localhost:8080")
	}
	origin.Host = strings.ToLower(origin.Host)
	if origin.Scheme == "https" && origin.Port() == "443" {
		origin.Host = strings.TrimSuffix(origin.Host, ":443")
	}
	if origin.Scheme == "http" && origin.Port() == "80" {
		origin.Host = strings.TrimSuffix(origin.Host, ":80")
	}
	return origin, nil
}
