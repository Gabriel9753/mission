package httpapp

import (
	"strconv"
	"strings"

	"mission/internal/auth"
)

func ideaCollectionScope(p planRequest) (int64, bool) {
	raw := p.r.URL.Query().Get("collection")
	switch raw {
	case "", "all":
		return -1, true
	case "inbox":
		return 0, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		p.invalid("Wähle eine gültige Collection.")
		return 0, false
	}
	return id, true
}

func ideaCollectionsRead(p planRequest) {
	collections, err := p.store.IdeaCollections(p.r.Context(), p.account)
	p.answer(collections, err)
}

func validCollectionText(title, description string) bool {
	return validTitle(title, 120) && !strings.ContainsRune(title, 0) && len(description) <= 1600 && !strings.ContainsRune(description, 0)
}

func ideaCollectionsWrite(p planRequest) {
	var input struct {
		ID          int64  `json:"id"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Action      string `json:"action"`
		State       bool   `json:"state"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	if input.Action == "save" {
		input.Title = strings.TrimSpace(input.Title)
		input.Description = strings.TrimSpace(input.Description)
		if input.ID < 0 || !validCollectionText(input.Title, input.Description) {
			p.invalid("Gib der Collection einen Namen und eine kurze Beschreibung.")
			return
		}
		id, err := p.store.SaveIdeaCollection(p.r.Context(), p.account, input.ID, input.Title, input.Description)
		p.answer(map[string]int64{"id": id}, err)
		return
	}
	if input.ID < 1 || input.Action != "pin" && input.Action != "archive" && input.Action != "delete" {
		p.invalid("Wähle eine gültige Collection.")
		return
	}
	p.answer(nil, p.store.SetIdeaCollection(p.r.Context(), p.account, input.ID, input.Action, input.State))
}

func ideaMove(p planRequest) {
	var input struct {
		ID           int64  `json:"id"`
		CollectionID *int64 `json:"collectionId"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	if input.ID < 1 || input.CollectionID != nil && *input.CollectionID < 1 {
		p.invalid("Wähle eine gültige Collection.")
		return
	}
	p.answer(nil, p.store.MoveIdea(p.r.Context(), p.account, input.ID, input.CollectionID))
}

func ideaCollectionMembersRead(p planRequest) {
	id, err := strconv.ParseInt(p.r.URL.Query().Get("id"), 10, 64)
	if err != nil || id < 1 {
		p.invalid("Wähle eine gültige Collection.")
		return
	}
	members, err := p.store.IdeaCollectionMembers(p.r.Context(), p.account, id, p.r.URL.Query().Get("available") == "1")
	p.answer(members, err)
}

func ideaCollectionMemberSave(p planRequest) {
	var input struct {
		CollectionID int64  `json:"collectionId"`
		Username     string `json:"username"`
		CanAdd       bool   `json:"canAdd"`
		CanEdit      bool   `json:"canEdit"`
		Remove       bool   `json:"remove"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	if input.CollectionID < 1 {
		p.invalid("Wähle eine gültige Collection.")
		return
	}
	username, err := auth.Username(input.Username)
	if err != nil {
		p.invalid(err.Error())
		return
	}
	p.answer(nil, p.store.SetIdeaCollectionMember(p.r.Context(), p.account, input.CollectionID, username, input.CanAdd, input.CanEdit, input.Remove))
}
