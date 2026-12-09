package store

import (
	"context"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
)

var ideaURL = regexp.MustCompile(`(?i)https?://(?:\[[0-9a-f:.]+\])?[^\s<>"\[\]\\]*`)

func ideaURLs(body string) []string {
	seen := make(map[string]bool)
	var urls []string
	add := func(address string) {
		if !seen[address] {
			seen[address] = true
			urls = append(urls, address)
		}
	}
	for line := range strings.SplitSeq(body, "\n") {
		if link := CaptureLink(strings.TrimSpace(line)); link != nil {
			add(link.String())
			continue
		}
		for _, raw := range ideaURL.FindAllString(line, -1) {
			raw = strings.TrimRight(raw, ".,;!?")
			extraClosing := strings.Count(raw, ")") - strings.Count(raw, "(")
			for extraClosing > 0 && strings.HasSuffix(raw, ")") {
				raw = strings.TrimRight(raw[:len(raw)-1], ".,;!?")
				extraClosing--
			}
			if link := CaptureLink(raw); link != nil {
				add(link.String())
			}
		}
	}
	return urls
}

// Only new URLs enter the processing queue. Reordered links keep their source text and preview.
const replaceIdeaLinks = `WITH desired AS (
	SELECT url, ordinality::integer AS position FROM unnest($2::text[]) WITH ORDINALITY AS sources(url, ordinality)
), removed AS (
	DELETE FROM idea_links l WHERE l.idea_id=$1 AND NOT EXISTS (SELECT 1 FROM desired d WHERE d.url=l.url)
), reordered AS (
	UPDATE idea_links l SET position=d.position FROM desired d
	WHERE l.idea_id=$1 AND l.url=d.url AND l.position<>d.position
)
INSERT INTO idea_links (idea_id,url,position)
SELECT $1,d.url,d.position FROM desired d WHERE NOT EXISTS (SELECT 1 FROM idea_links l WHERE l.idea_id=$1 AND l.url=d.url)`

func updateIdeaLinks(ctx context.Context, tx pgx.Tx, id int64, body string) error {
	_, err := tx.Exec(ctx, replaceIdeaLinks, id, ideaURLs(body))
	return err
}

func backfillIdeaLinks(ctx context.Context, tx pgx.Tx) error {
	type storedIdea struct {
		ID   int64
		Body string
	}
	var lastID int64
	for {
		rows, err := tx.Query(ctx, `SELECT id,body FROM ideas i WHERE id>$1 AND (
			body ~* 'https?://' OR EXISTS (SELECT 1 FROM idea_links l WHERE l.idea_id=i.id)
		) ORDER BY id LIMIT 128`, lastID)
		if err != nil {
			return err
		}
		ideas, err := pgx.CollectRows(rows, pgx.RowToStructByPos[storedIdea])
		if err != nil || len(ideas) == 0 {
			return err
		}
		var batch pgx.Batch
		for _, idea := range ideas {
			batch.Queue(replaceIdeaLinks, idea.ID, ideaURLs(idea.Body))
		}
		if err := tx.SendBatch(ctx, &batch).Close(); err != nil {
			return err
		}
		lastID = ideas[len(ideas)-1].ID
	}
}

func (s Planner) IdeaThumbnail(ctx context.Context, account, ideaID int64) ([]byte, error) {
	return s.ideaThumbnail(ctx, account, ideaID, false)
}

func (s Planner) IdeaLinkThumbnail(ctx context.Context, account, linkID int64) ([]byte, error) {
	return s.ideaThumbnail(ctx, account, linkID, true)
}

func (s Planner) ideaThumbnail(ctx context.Context, account, id int64, byLink bool) ([]byte, error) {
	var data []byte
	err := s.DB.QueryRow(ctx, `SELECT l.thumbnail FROM idea_links l JOIN accessible_ideas access ON access.idea_id=l.idea_id
		WHERE access.account_id=$1 AND (NOT $3 AND l.idea_id=$2 OR $3 AND l.id=$2) AND l.thumbnail IS NOT NULL
		ORDER BY l.position,l.id LIMIT 1`, account, id, byLink).Scan(&data)
	return data, err
}
