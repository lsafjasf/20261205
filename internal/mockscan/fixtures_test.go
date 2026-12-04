package mockscan

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func mustPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("生成 PNG fixture 失败: %v", err)
	}
	return buf.Bytes()
}
