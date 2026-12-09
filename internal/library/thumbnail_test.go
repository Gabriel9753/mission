package library

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"testing"
)

func TestLinkThumbnailResolutionAndResize(t *testing.T) {
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewGray(image.Rect(0, 0, 900, 600))); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case "https://articles.example/article":
			final, err := url.Parse("https://articles.example/2026/article/")
			if err != nil {
				t.Fatal(err)
			}
			ret := response(`<title>Title</title><meta name="twitter:image" content="/fallback.png">
				<meta property="og:image" content="../cover.png"><main>Short excerpt.</main>`)
			ret.Request = &http.Request{URL: final}
			return ret, nil
		case "https://articles.example/2026/cover.png":
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(raw.Bytes()))}, nil
		default:
			t.Fatalf("unexpected resource: %s", req.URL)
			return nil, nil
		}
	})}
	source, _ := readWebSource(context.Background(), client, "https://articles.example/article")
	data := readThumbnail(context.Background(), client, source.ThumbnailURL)
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != 640 || config.Height != 426 {
		t.Fatalf("invalid thumbnail %+v, %v", config, err)
	}
}

func TestRejectsNonImageAndTinyThumbnail(t *testing.T) {
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range [][]byte{raw.Bytes(), []byte("<svg></svg>"), []byte("not an image")} {
		if preview := prepareThumbnail(invalid); preview != nil {
			t.Fatal("invalid image accepted")
		}
	}
}
