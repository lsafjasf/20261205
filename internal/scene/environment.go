package scene

import (
	"image/color"
	"math"
)

func drawSky(c *canvas, version string) {
	top := color.NRGBA{R: 12, G: 20, B: 45, A: 255}
	middle := color.NRGBA{R: 70, G: 59, B: 104, A: 255}
	horizon := color.NRGBA{R: 242, G: 154, B: 92, A: 255}
	if version == "v2" {
		top = color.NRGBA{R: 14, G: 27, B: 51, A: 255}
		middle = color.NRGBA{R: 53, G: 69, B: 108, A: 255}
		horizon = color.NRGBA{R: 224, G: 139, B: 83, A: 255}
	}
	horizonY := 620.0
	for py := 0; py < c.height; py++ {
		y := float64(py) / c.sy
		if y >= horizonY {
			break
		}
		t := y / horizonY
		var shade color.NRGBA
		if t < 0.55 {
			shade = mix(top, middle, t/0.55)
		} else {
			shade = mix(middle, horizon, (t-0.55)/0.45)
		}
		for px := 0; px < c.width; px++ {
			c.set(px, py, shade)
		}
	}
	stars := []point{
		{180, 90}, {390, 140}, {610, 72}, {820, 170}, {960, 115}, {1430, 90}, {1520, 180},
	}
	for index, star := range stars {
		radius := 2.0 + float64(index%2)
		c.fillCircle(star.x, star.y, radius, color.NRGBA{R: 255, G: 235, B: 197, A: 185})
	}
	drawSun(c, version)
	c.fillEllipse(760, 565, 420, 28, color.NRGBA{R: 246, G: 175, B: 117, A: 32})
}

func drawWater(c *canvas, version string) {
	horizonY := 620.0
	top := color.NRGBA{R: 55, G: 113, B: 120, A: 255}
	bottom := color.NRGBA{R: 6, G: 24, B: 31, A: 255}
	if version == "v2" {
		top = color.NRGBA{R: 48, G: 103, B: 118, A: 255}
		bottom = color.NRGBA{R: 5, G: 20, B: 30, A: 255}
	}
	for py := int(math.Round(horizonY * c.sy)); py < c.height; py++ {
		y := float64(py) / c.sy
		t := (y - horizonY) / (BaseHeight - horizonY)
		shade := mix(top, bottom, t)
		for px := 0; px < c.width; px++ {
			c.set(px, py, shade)
		}
	}
	c.fillRect(0, horizonY-6, BaseWidth, 10, color.NRGBA{R: 229, G: 162, B: 106, A: 55})

	sunX := 1180.0
	if version == "v2" {
		sunX = 1030.0
	}
	for y := horizonY + 20; y < 960; y += 18 {
		offset := math.Sin(y/27) * 24
		width := 40 + (y-horizonY)/6
		c.line(sunX-width+offset, y, sunX+width+offset, y,
			color.NRGBA{R: 255, G: 203, B: 142, A: 38})
	}
	for y := horizonY + 45; y < 970; y += 32 {
		for x := 80.0; x < 1520; x += 190 {
			wave := math.Sin((x+y)/53) * 30
			c.line(x+wave, y, x+wave+90, y+3, color.NRGBA{R: 153, G: 213, B: 205, A: 26})
		}
	}
}

func drawSun(c *canvas, version string) {
	cx, cy, radius := 1180.0, 270.0, 120.0
	if version == "v2" {
		cx, cy, radius = 1030.0, 230.0, 100.0
	}
	c.fillCircle(cx, cy, radius+95, color.NRGBA{R: 255, G: 181, B: 107, A: 15})
	c.fillCircle(cx, cy, radius+55, color.NRGBA{R: 255, G: 192, B: 123, A: 24})
	c.fillCircle(cx, cy, radius+20, color.NRGBA{R: 255, G: 207, B: 145, A: 42})
	c.fillCircle(cx, cy, radius, color.NRGBA{R: 255, G: 218, B: 160, A: 255})
	c.fillCircle(cx-18, cy-16, radius*0.72, color.NRGBA{R: 255, G: 232, B: 188, A: 210})
	if version == "v2" {
		c.fillEllipse(cx, cy+radius*0.58, radius*1.22, 11,
			color.NRGBA{R: 209, G: 124, B: 96, A: 105})
		c.fillEllipse(cx+40, cy+radius*0.78, radius*0.88, 8,
			color.NRGBA{R: 219, G: 137, B: 102, A: 82})
	}
}
