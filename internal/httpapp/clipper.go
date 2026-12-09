package httpapp

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"mission/internal/auth"
	"mission/internal/store"
)

const invalidClipperSession = "Die Anmeldung im Browser-Clipper ist abgelaufen. Melde dich dort erneut an."

var chromeExtensionOrigin = regexp.MustCompile(`^chrome-extension://[a-p]{32}$`)
var clipperTitleEscapes = strings.NewReplacer(
	"\\", "\\\\", "`", "\\`", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]",
	"{", "\\{", "}", "\\}", "<", "\\<", ">", "\\>", "#", "\\#", "&", "\\&",
)

func (a *App) registerClipper(mux *http.ServeMux) {
	for _, route := range []struct {
		path string
		json bool
		work http.HandlerFunc
	}{
		{"/api/v1/clipper/login", true, a.limitAuth(a.clipperLogin)},
		{"/api/v1/clipper/ideas", true, a.clipperSave},
		{"/api/v1/clipper/logout", false, a.clipperLogout},
	} {
		handler := a.clipperRequest(route.work, route.json)
		mux.HandleFunc("POST "+route.path, handler)
		mux.HandleFunc("OPTIONS "+route.path, handler)
	}
}

func (a *App) clipperRequest(next http.HandlerFunc, wantJSON bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Add("Vary", "Origin")
		origin := r.Header.Get("Origin")
		switch {
		case chromeExtensionOrigin.MatchString(origin):
			w.Header().Set("Access-Control-Allow-Origin", origin)
		case origin != "" && origin != a.origin:
			writeError(w, http.StatusForbidden, "Die Anfrage stammt von einer anderen Website.")
			return
		}
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", http.MethodPost)
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !wantJSON || requiresJSON(w, r) {
			next(w, r)
		}
	}
}

func (a *App) clipperLogin(w http.ResponseWriter, r *http.Request) {
	username, hash, valid := a.verifyCredentials(w, r)
	if !valid {
		return
	}
	token, digest := auth.NewToken()
	account, err := a.accounts.SignInClipper(r.Context(), username, hash, digest)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		invalidLogin(w)
	case err != nil:
		failed(w, err)
	default:
		writeJSON(w, http.StatusOK, map[string]string{"token": token, "username": account.Username})
	}
}

func clipperDigest(r *http.Request) []byte {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return nil
	}
	return auth.TokenHash(token)
}

func (a *App) clipperSave(w http.ResponseWriter, r *http.Request) {
	digest := clipperDigest(r)
	if digest == nil {
		writeError(w, http.StatusUnauthorized, invalidClipperSession)
		return
	}
	var input struct {
		URL      string `json:"url"`
		Title    string `json:"title"`
		Markdown string `json:"markdown"`
		Key      string `json:"key"`
	}
	if !decodeLimit(w, r, &input, 6*store.IdeaBodyLimit+(8<<10)) {
		return
	}
	var key pgtype.UUID
	if key.Scan(input.Key) != nil || !key.Valid {
		writeError(w, http.StatusBadRequest, "Der Browser-Clipper hat ungültige Daten gesendet.")
		return
	}
	source := strings.TrimSpace(input.URL)
	if len(source) > 4096 || store.CaptureLink(source) == nil {
		writeError(w, http.StatusBadRequest, "Dieser Link kann nicht übernommen werden.")
		return
	}
	body := strings.TrimSpace(input.Markdown)
	if title := strings.Join(strings.Fields(input.Title), " "); body != "" && title != "" {
		body = "# " + clipperTitleEscapes.Replace(store.ClipText(title, 512)) + "\n\n" + body
	}
	if len(body)+len(source)+2 > store.IdeaBodyLimit || !validIdeaBody(body) {
		writeError(w, http.StatusBadRequest, "Diese Idee ist zu lang oder enthält ungültige Zeichen.")
		return
	}
	planner := store.Planner{DB: a.accounts.DB}
	id, err := planner.ClipIdea(r.Context(), digest, key, body, source)
	switch {
	case errors.Is(err, store.ErrClipperSession):
		writeError(w, http.StatusUnauthorized, invalidClipperSession)
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "Der aktuelle Stand hat sich geändert. Lade die Ansicht neu.")
	case err != nil:
		failed(w, err)
	default:
		writeJSON(w, http.StatusOK, map[string]int64{"id": id})
	}
}

func (a *App) clipperLogout(w http.ResponseWriter, r *http.Request) {
	if digest := clipperDigest(r); digest != nil {
		if err := a.accounts.DeleteClipperSession(r.Context(), digest); err != nil {
			failed(w, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
