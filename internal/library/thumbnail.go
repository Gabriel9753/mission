package library

import (
	"bytes"
	"context"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

func readThumbnail(ctx context.Context, client *http.Client, address string) []byte {
	const downloadLimit = 4 << 20
	if address == "" || len(address) > 4096 {
		return nil
	}
	link, err := sourceURL(address)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link.String(), nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept", "image/jpeg, image/png, image/webp, image/gif")
	req.Header.Set("User-Agent", "Mission/1.0 (link preview)")
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > downloadLimit {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, downloadLimit+1))
	if err != nil || len(raw) > downloadLimit {
		return nil
	}
	return prepareThumbnail(raw)
}

func prepareThumbnail(raw []byte) []byte {
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || config.Width < 24 || config.Height < 24 || config.Width > 8192 || config.Height > 8192 ||
		config.Width*config.Height > 12_000_000 {
		return nil
	}
	switch format {
	case "jpeg", "png", "webp", "gif":
	default:
		return nil
	}
	source, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width > 640 {
		width, height = 640, max(1, height*640/width)
	}
	if height > 480 {
		width, height = max(1, width*480/height), 480
	}
	thumbnail := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(thumbnail, thumbnail.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(thumbnail, thumbnail.Bounds(), source, bounds, draw.Over, nil)
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, thumbnail, &jpeg.Options{Quality: 83}); err != nil || buffer.Len() > 512<<10 {
		return nil
	}
	return buffer.Bytes()
}
