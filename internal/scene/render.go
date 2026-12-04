// Package scene renders the local mock's original images with the Go standard
// library only. Region coordinates in the mock refer to these pixel dimensions.
package scene

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
)

const (
	BaseWidth  = 1600
	BaseHeight = 1000
)

func Render(imageID, version string, width, height int) (*image.RGBA, error) {
	if imageID != "harbor" {
		return nil, fmt.Errorf("未知图片 %q", imageID)
	}
	if version != "v1" && version != "v2" {
		return nil, fmt.Errorf("图片 %q 没有版本 %q", imageID, version)
	}
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("图片尺寸无效: %d×%d", width, height)
	}
	canvas := newCanvas(width, height)
	drawSky(canvas, version)
	drawWater(canvas, version)
	if version == "v1" {
		drawHarborV1(canvas)
	} else {
		drawHarborV2(canvas)
	}
	return canvas.img, nil
}

func EncodePNG(img image.Image) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buffer, img); err != nil {
		return nil, fmt.Errorf("编码 PNG: %w", err)
	}
	return buffer.Bytes(), nil
}

type canvas struct {
	img    *image.RGBA
	width  int
	height int
	sx     float64
	sy     float64
}

func newCanvas(width, height int) *canvas {
	return &canvas{
		img:    image.NewRGBA(image.Rect(0, 0, width, height)),
		width:  width,
		height: height,
		sx:     float64(width) / BaseWidth,
		sy:     float64(height) / BaseHeight,
	}
}

func (c *canvas) point(x, y float64) (int, int) {
	return int(math.Round(x * c.sx)), int(math.Round(y * c.sy))
}

func (c *canvas) set(x, y int, value color.NRGBA) {
	if x < 0 || y < 0 || x >= c.width || y >= c.height {
		return
	}
	c.img.SetRGBA(x, y, color.RGBA{R: value.R, G: value.G, B: value.B, A: value.A})
}

func (c *canvas) blend(x, y int, value color.NRGBA) {
	if x < 0 || y < 0 || x >= c.width || y >= c.height || value.A == 0 {
		return
	}
	if value.A == 0xff {
		c.img.SetRGBA(x, y, color.RGBA{R: value.R, G: value.G, B: value.B, A: value.A})
		return
	}
	dst := c.img.RGBAAt(x, y)
	alpha := float64(value.A) / 255
	c.img.SetRGBA(x, y, color.RGBA{
		R: uint8(float64(value.R)*alpha + float64(dst.R)*(1-alpha)),
		G: uint8(float64(value.G)*alpha + float64(dst.G)*(1-alpha)),
		B: uint8(float64(value.B)*alpha + float64(dst.B)*(1-alpha)),
		A: 0xff,
	})
}

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	t = math.Max(0, math.Min(1, t))
	return color.NRGBA{
		R: uint8(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		G: uint8(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		B: uint8(float64(a.B) + (float64(b.B)-float64(a.B))*t),
		A: 0xff,
	}
}
