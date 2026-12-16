package library

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var redditID = regexp.MustCompile(`^[a-zA-Z0-9]+$`)

// Use Reddit's public embed metadata when a post has no readable article.
// Never render the provider's markup or forward private query parameters.
func redditPreview(ctx context.Context, client *http.Client, link *url.URL) (extractedSource, bool) {
	if link == nil {
		return extractedSource{}, false
	}
	path := link.Path
	switch strings.ToLower(link.Hostname()) {
	case "redd.it":
		id := strings.Trim(path, "/")
		if !redditID.MatchString(id) {
			return extractedSource{}, false
		}
		path = "/comments/" + id + "/"
	case "www.reddit.com", "old.reddit.com", "new.reddit.com", "m.reddit.com", "reddit.com":
		if !strings.Contains(path, "/comments/") && !strings.Contains(path, "/s/") {
			return extractedSource{}, false
		}
	default:
		return extractedSource{}, false
	}
	target := url.URL{Scheme: "https", Host: "www.reddit.com", Path: path}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.reddit.com/oembed?url="+url.QueryEscape(target.String()), nil)
	if err != nil {
		return extractedSource{}, false
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mission/1.0 (link preview)")
	resp, err := client.Do(req)
	if err != nil {
		return extractedSource{}, false
	}
	defer resp.Body.Close()
	var data struct {
		Title, HTML string
		Thumbnail   string `json:"thumbnail_url"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&data) != nil {
		return extractedSource{}, false
	}
	doc, err := html.Parse(strings.NewReader(data.HTML))
	if err != nil {
		return extractedSource{}, false
	}
	title := plainText(data.Title, 240)
	text := nodeText(doc, 1024)
	if title == "" {
		title = plainText(text, 240)
	}
	if title == "" {
		return extractedSource{}, false
	}
	if text == "" {
		text = title
	}
	return extractedSource{Title: title, Description: plainText(text, 400), Text: text, ThumbnailURL: data.Thumbnail}, true
}
