package scene

import (
	"image/color"
	"math"
)

func (c *canvas) fillRect(x, y, width, height float64, value color.NRGBA) {
	left, top := c.point(x, y)
	right, bottom := c.point(x+width, y+height)
	for py := top; py < bottom; py++ {
		for px := left; px < right; px++ {
			c.set(px, py, value)
		}
	}
}

func (c *canvas) fillCircle(cx, cy, radius float64, value color.NRGBA) {
	left, top := c.point(cx-radius, cy-radius)
	right, bottom := c.point(cx+radius, cy+radius)
	for py := top; py <= bottom; py++ {
		for px := left; px <= right; px++ {
			dx := (float64(px) / c.sx) - cx
			dy := (float64(py) / c.sy) - cy
			if dx*dx+dy*dy <= radius*radius {
				c.blend(px, py, value)
			}
		}
	}
}

func (c *canvas) fillEllipse(cx, cy, rx, ry float64, value color.NRGBA) {
	left, top := c.point(cx-rx, cy-ry)
	right, bottom := c.point(cx+rx, cy+ry)
	for py := top; py <= bottom; py++ {
		for px := left; px <= right; px++ {
			dx := (float64(px)/c.sx - cx) / rx
			dy := (float64(py)/c.sy - cy) / ry
			if dx*dx+dy*dy <= 1 {
				c.blend(px, py, value)
			}
		}
	}
}

type point struct {
	x float64
	y float64
}

func (c *canvas) fillPolygon(points []point, value color.NRGBA) {
	if len(points) < 3 {
		return
	}
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range points {
		minY = math.Min(minY, p.y)
		maxY = math.Max(maxY, p.y)
	}
	top, _ := c.point(0, minY)
	_, bottom := c.point(0, maxY)
	for py := top; py <= bottom; py++ {
		y := float64(py) / c.sy
		var xs []float64
		for i := range points {
			a, b := points[i], points[(i+1)%len(points)]
			if (a.y <= y && b.y > y) || (b.y <= y && a.y > y) {
				xs = append(xs, a.x+(y-a.y)*(b.x-a.x)/(b.y-a.y))
			}
		}
		if len(xs) < 2 {
			continue
		}
		minX, maxX := xs[0], xs[0]
		for _, x := range xs[1:] {
			minX = math.Min(minX, x)
			maxX = math.Max(maxX, x)
		}
		left, _ := c.point(minX, 0)
		right, _ := c.point(maxX, 0)
		for px := left; px <= right; px++ {
			c.set(px, py, value)
		}
	}
}

func (c *canvas) line(x1, y1, x2, y2 float64, value color.NRGBA) {
	startX, startY := c.point(x1, y1)
	endX, endY := c.point(x2, y2)
	dx := int(math.Abs(float64(endX - startX)))
	dy := -int(math.Abs(float64(endY - startY)))
	stepX, stepY := 1, 1
	if startX > endX {
		stepX = -1
	}
	if startY > endY {
		stepY = -1
	}
	err := dx + dy
	for {
		c.blend(startX, startY, value)
		if startX == endX && startY == endY {
			break
		}
		double := 2 * err
		if double >= dy {
			err += dy
			startX += stepX
		}
		if double <= dx {
			err += dx
			startY += stepY
		}
	}
}

func (c *canvas) thickLine(x1, y1, x2, y2, width float64, value color.NRGBA) {
	half := width / 2
	c.line(x1-half, y1, x2-half, y2, value)
	c.line(x1, y1-half, x2, y2-half, value)
	c.line(x1+half, y1, x2+half, y2, value)
	c.line(x1, y1+half, x2, y2+half, value)
}
