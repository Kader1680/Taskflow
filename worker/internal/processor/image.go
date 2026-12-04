package processor

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
)

type imageResizePayload struct {
	ImageBase64 string `json:"image_base64"`
	Format      string `json:"format"` // "png" or "jpeg"
	Width       int    `json:"width"`
	Height      int    `json:"height"`
}

type imageResizeResult struct {
	ImageBase64    string `json:"image_base64"`
	Format         string `json:"format"`
	OriginalWidth  int    `json:"original_width"`
	OriginalHeight int    `json:"original_height"`
	OutputWidth    int    `json:"output_width"`
	OutputHeight   int    `json:"output_height"`
}

// ProcessImageResize decodes a base64-encoded image, resizes it with
// nearest-neighbor sampling (no external imaging library -- see the
// project README for why), and returns the result re-encoded.
func ProcessImageResize(ctx context.Context, rawPayload json.RawMessage) (json.RawMessage, error) {
	var p imageResizePayload
	if err := json.Unmarshal(rawPayload, &p); err != nil {
		return nil, fmt.Errorf("invalid payload: %w", err)
	}
	if p.Width <= 0 || p.Height <= 0 {
		return nil, fmt.Errorf("width and height must be positive, got %dx%d", p.Width, p.Height)
	}
	if p.Width > 8000 || p.Height > 8000 {
		return nil, fmt.Errorf("width/height exceeds maximum of 8000px")
	}

	raw, err := base64.StdEncoding.DecodeString(p.ImageBase64)
	if err != nil {
		return nil, fmt.Errorf("decoding base64 image: %w", err)
	}

	src, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decoding image: %w", err)
	}

	bounds := src.Bounds()
	dst := resizeNearestNeighbor(src, p.Width, p.Height)

	outFormat := p.Format
	if outFormat == "" {
		outFormat = format
	}

	var buf bytes.Buffer
	switch outFormat {
	case "jpeg", "jpg":
		if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 85}); err != nil {
			return nil, fmt.Errorf("encoding jpeg: %w", err)
		}
	default:
		outFormat = "png"
		if err := png.Encode(&buf, dst); err != nil {
			return nil, fmt.Errorf("encoding png: %w", err)
		}
	}

	result := imageResizeResult{
		ImageBase64:    base64.StdEncoding.EncodeToString(buf.Bytes()),
		Format:         outFormat,
		OriginalWidth:  bounds.Dx(),
		OriginalHeight: bounds.Dy(),
		OutputWidth:    p.Width,
		OutputHeight:   p.Height,
	}
	return json.Marshal(result)
}

func resizeNearestNeighbor(src image.Image, newW, newH int) *image.RGBA {
	bounds := src.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))

	for y := 0; y < newH; y++ {
		srcY := bounds.Min.Y + y*srcH/newH
		for x := 0; x < newW; x++ {
			srcX := bounds.Min.X + x*srcW/newW
			dst.Set(x, y, toRGBA(src.At(srcX, srcY)))
		}
	}
	return dst
}

func toRGBA(c color.Color) color.RGBA {
	r, g, b, a := c.RGBA()
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
}
