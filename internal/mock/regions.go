package mock

import (
	"fmt"

	"imageannotation/internal/domain"
)

type seededRegion struct {
	base       domain.Region
	altLabel   string
	altText    string
	lateRegion bool
}

func makeRegion(id, label, text string, confidence float64, bbox domain.BBox) domain.Region {
	return domain.Region{
		ID:         id,
		Label:      label,
		Text:       text,
		BBox:       bbox,
		Confidence: confidence,
		Status:     domain.StatusPending,
	}
}

func harborV1() []seededRegion {
	return []seededRegion{
		{base: makeRegion("sun", "落日", "画面右上方的落日，周围有柔和光晕。", 0.97,
			domain.BBox{X: 1030, Y: 120, Width: 300, Height: 300}),
			altText: "落日，光晕边缘比首轮更收敛。"},
		{base: makeRegion("mountains", "远山", "左侧海岸山脉的剪影，山脊线清晰。", 0.91,
			domain.BBox{X: 100, Y: 320, Width: 620, Height: 300})},
		{base: makeRegion("sailboat", "帆船", "水面中央的白色帆船，船身朝向右方。", 0.88,
			domain.BBox{X: 900, Y: 480, Width: 330, Height: 250}),
			altText: "白色帆船，帆面受光更明显。"},
		{base: makeRegion("tree", "岸边松树", "左侧前景的松树，树冠覆盖画面左缘。", 0.93,
			domain.BBox{X: 230, Y: 450, Width: 200, Height: 440})},
		{base: makeRegion("lighthouse", "灯塔", "右侧礁石上的灯塔，红白相间的塔身。", 0.90,
			domain.BBox{X: 1250, Y: 390, Width: 200, Height: 420})},
		{base: makeRegion("birds", "飞鸟", "山脊上方的飞鸟群，第一轮识别未检出。", 0.72,
			domain.BBox{X: 400, Y: 220, Width: 230, Height: 110}),
			lateRegion: true},
	}
}

func harborV2() []seededRegion {
	return []seededRegion{
		{base: makeRegion("sun", "夕阳", "偏左的夕阳，云层遮挡了下缘。", 0.95,
			domain.BBox{X: 880, Y: 110, Width: 300, Height: 300}),
			altText: "夕阳，左侧薄云让轮廓更柔和。"},
		{base: makeRegion("mountains", "山脊", "远处的山脊与海平面相接。", 0.89,
			domain.BBox{X: 100, Y: 300, Width: 680, Height: 320})},
		{base: makeRegion("sailboat", "白帆船", "左侧水域的帆船，帆面向上展开。", 0.92,
			domain.BBox{X: 640, Y: 480, Width: 320, Height: 250}),
			altText: "白帆船，船帆展开角度更大。"},
		{base: makeRegion("tree", "松树", "前景松树，枝叶有明显摆动。", 0.85,
			domain.BBox{X: 230, Y: 470, Width: 200, Height: 420})},
		{base: makeRegion("turbine", "风力发电机", "右侧山丘上的风力发电机，叶片静止。", 0.87,
			domain.BBox{X: 1300, Y: 250, Width: 180, Height: 560}),
			altText: "风力发电机，转子轮廓在第二轮可辨。"},
		{base: makeRegion("kite", "风筝", "天空中橙色的菱形风筝，连线向右下延伸。", 0.78,
			domain.BBox{X: 450, Y: 170, Width: 230, Height: 160})},
		{base: makeRegion("birds", "飞鸟", "山脊上方的飞鸟群，第一轮识别未检出。", 0.71,
			domain.BBox{X: 540, Y: 180, Width: 160, Height: 110}),
			lateRegion: true},
	}
}

func (c Catalog) RegionsForRun(imageID, version string, run int) []domain.Region {
	if run < 1 {
		run = 1
	}
	var seeds []seededRegion
	switch {
	case imageID == "harbor" && version == "v1":
		seeds = harborV1()
	case imageID == "harbor" && version == "v2":
		seeds = harborV2()
	default:
		return nil
	}
	regions := make([]domain.Region, 0, len(seeds))
	for _, seed := range seeds {
		if seed.lateRegion && run < 2 {
			continue
		}
		region := seed.base
		region.Status = domain.StatusPending
		if run >= 2 && seed.altLabel != "" {
			region.Label = seed.altLabel
		}
		if run >= 2 && seed.altText != "" {
			region.Text = seed.altText
		}
		regions = append(regions, region)
	}
	return regions
}

func (c Catalog) Recognize(imageID, version string, run int) ([]domain.Region, error) {
	if _, err := c.Version(imageID, version); err != nil {
		return nil, err
	}
	regions := c.RegionsForRun(imageID, version, run)
	if len(regions) == 0 {
		return nil, fmt.Errorf("mock 没有为 %s/%s 提供识别结果", imageID, version)
	}
	return regions, nil
}
