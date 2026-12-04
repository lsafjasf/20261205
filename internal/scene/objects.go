package scene

import (
	"image/color"
	"math"
)

func drawHarborV1(c *canvas) {
	drawMountains(c, "v1")
	drawRockyShore(c)
	drawLighthouse(c)
	drawTree(c, 480)
	drawBoat(c, 1050)
	drawBirds(c, 470, 260)
}

func drawHarborV2(c *canvas) {
	drawMountains(c, "v2")
	drawTree(c, 500)
	drawBoat(c, 780)
	drawTurbine(c)
	drawKite(c)
	drawBirds(c, 610, 225)
}

func drawMountains(c *canvas, version string) {
	deep := color.NRGBA{R: 44, G: 48, B: 74, A: 255}
	light := color.NRGBA{R: 84, G: 76, B: 102, A: 255}
	var ridge []point
	if version == "v1" {
		ridge = []point{
			{100, 620}, {190, 438}, {270, 492}, {365, 362}, {470, 505},
			{565, 415}, {650, 470}, {720, 448}, {760, 620},
		}
	} else {
		ridge = []point{
			{100, 620}, {180, 410}, {270, 476}, {365, 330}, {450, 470},
			{560, 392}, {660, 455}, {750, 350}, {800, 620},
		}
	}
	c.fillPolygon(ridge, deep)
	c.fillPolygon([]point{
		{ridge[3].x, ridge[3].y}, {ridge[4].x, ridge[4].y + 35}, {ridge[4].x + 35, ridge[4].y + 15},
		{ridge[3].x + 28, ridge[3].y + 8},
	}, light)
	for index := 1; index < len(ridge)-2; index++ {
		c.line(ridge[index].x, ridge[index].y, ridge[index].x+42, ridge[index].y+65,
			color.NRGBA{R: 110, G: 99, B: 123, A: 70})
	}
	c.fillEllipse(350, 615, 270, 25, color.NRGBA{R: 38, G: 51, B: 68, A: 150})
}

func drawRockyShore(c *canvas) {
	c.fillPolygon([]point{
		{1230, 810}, {1280, 742}, {1340, 770}, {1390, 738}, {1460, 780}, {1510, 810},
		{1510, 870}, {1230, 870},
	}, color.NRGBA{R: 26, G: 32, B: 38, A: 255})
	c.fillPolygon([]point{
		{1276, 775}, {1310, 753}, {1340, 776}, {1370, 748}, {1406, 776}, {1440, 760}, {1460, 800},
		{1276, 800},
	}, color.NRGBA{R: 55, G: 60, B: 65, A: 255})
}

func drawLighthouse(c *canvas) {
	white := color.NRGBA{R: 235, G: 231, B: 214, A: 255}
	red := color.NRGBA{R: 174, G: 55, B: 49, A: 255}
	c.fillCircle(1348, 420, 70, color.NRGBA{R: 255, G: 206, B: 140, A: 22})
	c.fillPolygon([]point{
		{1305, 800}, {1330, 455}, {1368, 455}, {1394, 800},
	}, red)
	for _, band := range [][2]float64{{470, 520}, {565, 615}, {660, 710}, {755, 800}} {
		y0, y1 := band[0], band[1]
		x0 := 1330.0 + (y0-455)/345*25
		x1 := 1368.0 - (y0-455)/345*26
		x2 := 1330.0 + (y1-455)/345*25
		x3 := 1368.0 - (y1-455)/345*26
		c.fillPolygon([]point{
			{x0, y0}, {x1, y0}, {x3, y1}, {x2, y1},
		}, white)
	}
	c.fillRect(1325, 447, 49, 12, color.NRGBA{R: 53, G: 52, B: 53, A: 255})
	c.fillRect(1336, 407, 27, 40, color.NRGBA{R: 59, G: 62, B: 65, A: 255})
	c.fillRect(1341, 414, 17, 22, color.NRGBA{R: 255, G: 219, B: 128, A: 230})
	c.fillPolygon([]point{{1332, 407}, {1349, 382}, {1368, 407}},
		color.NRGBA{R: 181, G: 59, B: 48, A: 255})
	c.fillCircle(1349, 452, 4, color.NRGBA{R: 255, G: 225, B: 126, A: 255})
	c.fillPolygon([]point{{1336, 430}, {1160, 552}, {1180, 575}}, color.NRGBA{R: 255, G: 226, B: 150, A: 18})
	c.fillPolygon([]point{{1364, 430}, {1540, 552}, {1520, 575}}, color.NRGBA{R: 255, G: 226, B: 150, A: 18})
}

func drawTree(c *canvas, baseY float64) {
	trunk := color.NRGBA{R: 50, G: 37, B: 31, A: 255}
	c.fillRect(318, baseY+140, 24, 890-(baseY+140), trunk)
	layers := []struct {
		tipY, baseTop, left, right float64
	}{
		{baseY - 30, baseY + 120, 238, 422},
		{baseY + 30, baseY + 190, 234, 426},
		{baseY + 95, baseY + 260, 230, 430},
	}
	for index, layer := range layers {
		shade := color.NRGBA{R: 31, G: 79, B: 57, A: 255}
		if index == 1 {
			shade = color.NRGBA{R: 38, G: 92, B: 65, A: 255}
		}
		if index == 2 {
			shade = color.NRGBA{R: 26, G: 69, B: 53, A: 255}
		}
		c.fillPolygon([]point{
			{330, layer.tipY}, {layer.left, layer.baseTop}, {layer.right, layer.baseTop},
		}, shade)
	}
}

func drawBoat(c *canvas, center float64) {
	white := color.NRGBA{R: 238, G: 236, B: 222, A: 255}
	shadow := color.NRGBA{R: 180, G: 187, B: 181, A: 255}
	hull := color.NRGBA{R: 72, G: 47, B: 38, A: 255}
	c.fillEllipse(center, 738, 150, 18, color.NRGBA{R: 8, G: 24, B: 30, A: 90})
	c.fillPolygon([]point{
		{center - 112, 685}, {center + 98, 685}, {center + 72, 723}, {center - 82, 723},
	}, hull)
	c.line(center, 505, center, 690, color.NRGBA{R: 63, G: 55, B: 49, A: 255})
	c.fillPolygon([]point{
		{center + 4, 508}, {center + 4, 685}, {center - 128, 685},
	}, white)
	c.fillPolygon([]point{
		{center + 10, 545}, {center + 108, 675}, {center + 10, 675},
	}, shadow)
	for y := 748.0; y < 800; y += 14 {
		offset := math.Sin(y/20) * 22
		c.line(center-75+offset, y, center+55+offset, y,
			color.NRGBA{R: 209, G: 223, B: 216, A: 24})
	}
}

func drawTurbine(c *canvas) {
	c.fillEllipse(1390, 632, 160, 22, color.NRGBA{R: 35, G: 54, B: 50, A: 130})
	c.fillRect(1387, 330, 7, 480, color.NRGBA{R: 211, G: 217, B: 210, A: 255})
	c.fillEllipse(1390, 330, 14, 10, color.NRGBA{R: 77, G: 86, B: 88, A: 255})
	blade := color.NRGBA{R: 225, G: 229, B: 219, A: 255}
	c.thickLine(1390, 330, 1390, 255, 5, blade)
	c.thickLine(1390, 330, 1338, 385, 5, blade)
	c.thickLine(1390, 330, 1442, 385, 5, blade)
	c.fillCircle(1390, 330, 5, color.NRGBA{R: 201, G: 86, B: 65, A: 255})
}

func drawKite(c *canvas) {
	orange := color.NRGBA{R: 231, G: 126, B: 48, A: 255}
	c.fillPolygon([]point{{510, 170}, {570, 235}, {510, 300}, {450, 235}}, orange)
	c.line(510, 170, 510, 300, color.NRGBA{R: 163, G: 81, B: 38, A: 170})
	c.line(450, 235, 570, 235, color.NRGBA{R: 255, G: 194, B: 111, A: 180})
	c.line(510, 300, 680, 330, color.NRGBA{R: 218, G: 204, B: 172, A: 175})
}

func drawBirds(c *canvas, centerX, centerY float64) {
	ink := color.NRGBA{R: 25, G: 28, B: 34, A: 190}
	positions := []point{
		{centerX - 45, centerY}, {centerX, centerY - 12}, {centerX + 55, centerY + 24},
	}
	for _, p := range positions {
		c.line(p.x-18, p.y-8, p.x, p.y+2, ink)
		c.line(p.x, p.y+2, p.x+17, p.y-10, ink)
	}
}
