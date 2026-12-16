package library

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"

	"mission/internal/store"
)

const unableToRead = "Die Quelle konnte nicht gelesen werden."
const noPDFText = "Das PDF enthält keinen auslesbaren Text."
const noPageText = "Auf der Seite wurde kein zusammenfassbarer Haupttext gefunden."

var deniedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
}
var globalIPv6 = netip.MustParsePrefix("2000::/3")

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !globalIPv6.Contains(ip) {
		return false
	}
	for _, network := range deniedNetworks {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}

func sourceURL(raw string) (*url.URL, error) {
	link := store.CaptureLink(raw)
	if link == nil || (link.Port() != "" && !(link.Scheme == "http" && link.Port() == "80") && !(link.Scheme == "https" && link.Port() == "443")) ||
		strings.Contains(link.Hostname(), "%") {
		return nil, errors.New(unableToRead)
	}
	return link, nil
}

func publicWebClient() *http.Client {
	dialer := net.Dialer{Timeout: 4 * time.Second}
	return &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(address)
				if err != nil {
					return nil, err
				}
				ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
				if err != nil {
					return nil, err
				}
				// Validate every DNS answer, then connect to the validated address.
				for _, ip := range ips {
					if !publicIP(ip) {
						return nil, errors.New(unableToRead)
					}
				}
				var last error = errors.New(unableToRead)
				for _, ip := range ips {
					conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
					if err == nil {
						return conn, nil
					}
					last = err
				}
				return nil, last
			},
			IdleConnTimeout: 20 * time.Second, MaxIdleConns: 12, MaxResponseHeaderBytes: 64 << 10,
			TLSHandshakeTimeout: 5 * time.Second,
		},
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New(unableToRead)
			}
			_, err := sourceURL(r.URL.String())
			r.Header.Del("Referer")
			return err
		},
	}
}

var arxivID = regexp.MustCompile(`^(?:[0-9]{4}\.[0-9]{4,5}|[a-z][a-zA-Z.\-]*/[0-9]{7})(?:v[0-9]+)?$`)

func arxivAbstract(link *url.URL) (string, bool) {
	switch strings.ToLower(strings.TrimSuffix(link.Hostname(), ".")) {
	case "arxiv.org", "www.arxiv.org", "export.arxiv.org":
		section, id, _ := strings.Cut(strings.TrimPrefix(link.Path, "/"), "/")
		id = strings.TrimSuffix(id, ".pdf")
		if (section == "abs" || section == "pdf" || section == "html") && arxivID.MatchString(id) {
			return "https://arxiv.org/abs/" + id, true
		}
	}
	return "", false
}

type extractedSource struct{ Title, Description, Text, VideoURL, ThumbnailURL string }

var videoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

func youtubeVideo(link *url.URL) string {
	var id string
	switch strings.ToLower(strings.TrimSuffix(link.Hostname(), ".")) {
	case "youtu.be", "www.youtu.be":
		id = strings.Trim(link.Path, "/")
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtube-nocookie.com", "www.youtube-nocookie.com":
		path := strings.Split(strings.Trim(link.Path, "/"), "/")
		switch {
		case len(path) == 1 && path[0] == "watch":
			id = link.Query().Get("v")
		case len(path) == 2 && (path[0] == "shorts" || path[0] == "live" || path[0] == "embed"):
			id = path[1]
		}
	}
	if !videoID.MatchString(id) {
		return ""
	}
	return "https://www.youtube.com/watch?v=" + id
}

func readVideoPreview(ctx context.Context, client *http.Client, video string) extractedSource {
	result := extractedSource{Title: "YouTube", VideoURL: video}
	params := url.Values{"url": {video}, "format": {"json"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.youtube.com/oembed?"+params.Encode(), nil)
	if err != nil {
		return result
	}
	resp, err := client.Do(req)
	if err != nil {
		return result
	}
	defer resp.Body.Close()
	var data struct {
		Title     string
		Author    string `json:"author_name"`
		Thumbnail string `json:"thumbnail_url"`
	}
	if resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 32<<10)).Decode(&data) == nil {
		if title := plainText(data.Title, 240); title != "" {
			result.Title = title
		}
		result.Description = plainText(data.Author, 180)
		result.ThumbnailURL = data.Thumbnail
	}
	return result
}

func readWebSource(ctx context.Context, client *http.Client, address string) (extractedSource, error) {
	var final *url.URL
	result, err := readPageSource(ctx, client, address, &final)
	if err != nil && ctx.Err() == nil {
		if preview, ok := redditPreview(ctx, client, final); ok {
			return preview, nil
		}
	}
	return result, err
}

func readPageSource(ctx context.Context, client *http.Client, address string, final **url.URL) (extractedSource, error) {
	link, err := sourceURL(address)
	if err != nil {
		return extractedSource{}, err
	}
	*final = link
	if video := youtubeVideo(link); video != "" {
		return readVideoPreview(ctx, client, video), nil
	}
	paperURL, paper := arxivAbstract(link)
	if paper {
		address = paperURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return extractedSource{}, errors.New(unableToRead)
	}
	req.Header.Set("User-Agent", "Mission/1.0 (link preview)")
	req.Header.Set("Accept", "text/html, application/pdf, text/plain;q=0.9")
	req.Header.Set("Accept-Language", "de,en;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return extractedSource{}, errors.New(unableToRead)
	}
	defer resp.Body.Close()
	if resp.Request != nil {
		*final = resp.Request.URL
		if video := youtubeVideo(resp.Request.URL); video != "" {
			resp.Body.Close()
			return readVideoPreview(ctx, client, video), nil
		}
	}
	if resp.StatusCode != http.StatusOK {
		return extractedSource{}, errors.New(unableToRead)
	}
	const pagesLimit = 2 << 20
	kind := resp.Header.Get("Content-Type")
	limit := int64(pagesLimit)
	if strings.Contains(kind, "application/pdf") || strings.HasSuffix(strings.ToLower(link.Path), ".pdf") {
		limit = store.IdeaFileLimit
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) == 0 {
		return extractedSource{}, errors.New(unableToRead)
	}
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		if int64(len(data)) > limit {
			return extractedSource{}, errors.New("Die verlinkte PDF-Datei ist zu groß.")
		}
		text, err := extractPDF(ctx, data)
		return extractedSource{Title: link.Hostname(), Text: text}, err
	}
	if strings.HasPrefix(kind, "text/plain") {
		text := plainText(string(data), 32000)
		if text == "" {
			return extractedSource{Title: link.Hostname()}, errors.New(noPageText)
		}
		return extractedSource{Title: link.Hostname(), Text: text}, nil
	}
	if !strings.Contains(kind, "html") && !strings.Contains(http.DetectContentType(data), "html") {
		return extractedSource{}, errors.New(unableToRead)
	}
	reader, err := charset.NewReader(bytes.NewReader(data), kind)
	if err != nil {
		return extractedSource{}, errors.New(unableToRead)
	}
	result, err := parsePage(reader, paper)
	base := req.URL
	if resp.Request != nil {
		base = resp.Request.URL
	}
	if result.ThumbnailURL != "" {
		ref, cause := url.Parse(result.ThumbnailURL)
		if cause == nil {
			result.ThumbnailURL = base.ResolveReference(ref).String()
		} else {
			result.ThumbnailURL = ""
		}
	}
	return result, err
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func nodeText(root *html.Node, limit int) string {
	if root == nil {
		return ""
	}
	var text strings.Builder
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if text.Len() >= limit*2 {
			return
		}
		if n.Type == html.ElementNode && pageChrome(n) {
			return
		}
		if n.Type == html.TextNode {
			if word := strings.TrimSpace(n.Data); word != "" {
				text.WriteString(word)
				text.WriteByte(' ')
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(root)
	return plainText(text.String(), limit)
}

var boilerplate = regexp.MustCompile(`(?i)(^|[\s_-])(cookie|cookies|consent|sidebar|breadcrumb|breadcrumbs|related|popup|paywall|newsletter|comments|advertisement|masthead)([\s_-]|$)`)

func pageChrome(n *html.Node) bool {
	switch n.Data {
	case "script", "style", "input", "nav", "footer", "aside", "svg", "form", "iframe", "noscript", "dialog", "button", "template":
		return true
	}
	switch attr(n, "role") {
	case "navigation", "banner", "contentinfo", "dialog", "complementary":
		return true
	}
	return attr(n, "aria-hidden") == "true" || boilerplate.MatchString(attr(n, "id")+" "+attr(n, "class"))
}

func structuredArticle(raw string) string {
	var payload any
	if json.Unmarshal([]byte(raw), &payload) != nil {
		return ""
	}
	var body string
	var visit func(any)
	visit = func(node any) {
		switch value := node.(type) {
		case []any:
			for _, child := range value {
				visit(child)
			}
		case map[string]any:
			if text, ok := value["articleBody"].(string); ok && len(text) > len(body) {
				body = text
			}
			visit(value["@graph"])
			visit(value["mainEntity"])
		}
	}
	visit(payload)
	return plainText(body, 32000)
}

func plainText(text string, limit int) string {
	text = strings.ReplaceAll(strings.ToValidUTF8(text, ""), "\x00", "")
	return store.ClipText(strings.Join(strings.Fields(text), " "), limit)
}

func parsePage(reader io.Reader, paper bool) (extractedSource, error) {
	root, err := html.Parse(reader)
	if err != nil {
		return extractedSource{}, errors.New(unableToRead)
	}
	var result extractedSource
	var body, main, abstract *html.Node
	var articleText, structuredText string
	var socialImage, secureImage, alternateImage string
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "meta":
				label := attr(n, "property")
				if label == "" {
					label = attr(n, "name")
				}
				label = strings.ToLower(label)
				content := attr(n, "content")
				switch label {
				case "citation_title", "og:title":
					if content != "" {
						result.Title = content
					}
				case "description", "og:description":
					if content != "" {
						result.Description = content
					}
				case "og:image", "og:image:url":
					if socialImage == "" {
						socialImage = strings.TrimSpace(content)
					}
				case "og:image:secure_url":
					if secureImage == "" {
						secureImage = strings.TrimSpace(content)
					}
				case "twitter:image", "twitter:image:src":
					if alternateImage == "" {
						alternateImage = strings.TrimSpace(content)
					}
				}
			case "title":
				if result.Title == "" {
					result.Title = nodeText(n, 240)
				}
			case "body":
				body = n
			case "article":
				if candidate := nodeText(n, 32000); len(candidate) > len(articleText) {
					articleText = candidate
				}
			case "main":
				main = n
			case "script":
				if strings.EqualFold(attr(n, "type"), "application/ld+json") && n.FirstChild != nil {
					if candidate := structuredArticle(n.FirstChild.Data); len(candidate) > len(structuredText) {
						structuredText = candidate
					}
				}
			case "blockquote":
				if paper && strings.Contains(" "+attr(n, "class")+" ", " abstract ") {
					abstract = n
				}
			}
			if pageChrome(n) {
				return
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(root)
	result.ThumbnailURL = secureImage
	if result.ThumbnailURL == "" {
		result.ThumbnailURL = socialImage
	}
	if result.ThumbnailURL == "" {
		result.ThumbnailURL = alternateImage
	}
	result.Title = plainText(strings.TrimPrefix(result.Title, "[arXiv]"), 240)
	result.Description = plainText(result.Description, 500)
	switch {
	case abstract != nil:
		result.Text = strings.TrimSpace(strings.TrimPrefix(nodeText(abstract, 16000), "Abstract:"))
		result.Description = store.ClipText(result.Text, 500)
	case paper && result.Description != "":
		result.Text = result.Description
	case len(structuredText) >= 100:
		result.Text = structuredText
	case len(articleText) >= 60:
		result.Text = articleText
	default:
		result.Text = nodeText(main, 32000)
		if len(strings.Fields(result.Text)) < 16 {
			result.Text = nodeText(body, 32000)
		}
		title := strings.TrimSpace(strings.TrimPrefix(result.Text, result.Title))
		if len(strings.Fields(title)) < 18 || title == result.Description {
			result.Text = ""
		}
	}
	if result.Description == "" {
		result.Description = store.ClipText(result.Text, 260)
	}
	if result.Text == "" {
		return result, errors.New(noPageText)
	}
	return result, nil
}

type clippedOutput struct{ bytes.Buffer }

func (c *clippedOutput) Write(data []byte) (int, error) {
	if left := 64000 - c.Len(); left > 0 {
		_, _ = c.Buffer.Write(data[:min(left, len(data))])
	}
	return len(data), nil
}

func extractPDF(ctx context.Context, data []byte) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pdftotext", "-f", "1", "-l", "30", "-enc", "UTF-8", "-nopgbrk", "-q", "-", "-")
	cmd.Stdin = bytes.NewReader(data)
	var out clippedOutput
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("Das PDF konnte nicht gelesen werden.")
	}
	text := plainText(out.String(), 32000)
	if text == "" {
		return "", errors.New(noPDFText)
	}
	return text, nil
}
