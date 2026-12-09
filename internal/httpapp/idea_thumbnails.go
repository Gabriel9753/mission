package httpapp

import (
	"bytes"
	"net/http"
	"strconv"
	"time"
)

func ideaThumbnail(p planRequest) {
	serveIdeaThumbnail(p, false)
}

func ideaLinkThumbnail(p planRequest) {
	serveIdeaThumbnail(p, true)
}

func serveIdeaThumbnail(p planRequest, byLink bool) {
	id, err := strconv.ParseInt(p.r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		p.invalid("Wähle eine Idee aus.")
		return
	}
	read := p.store.IdeaThumbnail
	if byLink {
		read = p.store.IdeaLinkThumbnail
	}
	data, err := read(p.r.Context(), p.account, id)
	if err != nil {
		p.answer(nil, err)
		return
	}
	p.w.Header().Set("Content-Type", "image/jpeg")
	p.w.Header().Set("Cache-Control", "private, no-store")
	p.w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	http.ServeContent(p.w, p.r, "preview.jpg", time.Time{}, bytes.NewReader(data))
}
