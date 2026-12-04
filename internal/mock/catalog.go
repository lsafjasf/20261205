// Package mock is the local, deterministic recognition provider. It supplies
// image versions and recognition regions without any external model call.
package mock

import (
	"fmt"
	"sort"

	"imageannotation/internal/domain"
)

type Image struct {
	ID       string                `json:"id"`
	Title    string                `json:"title"`
	Versions []domain.ImageVersion `json:"versions"`
}

type Catalog struct {
	Images []Image `json:"images"`
}

func NewCatalog() Catalog {
	return Catalog{Images: []Image{
		{
			ID:    "harbor",
			Title: "黄昏港湾",
			Versions: []domain.ImageVersion{
				{Name: "v1", Label: "初版 · 黄昏港湾", Width: 1600, Height: 1000,
					Note: "首发原图：落日、远山、帆船、松树与灯塔"},
				{Name: "v2", Label: "修订版 · 黄昏港湾", Width: 1600, Height: 1000,
					Note: "构图更新：夕阳左移，新增风机与风筝"},
			},
		},
	}}
}

func (c Catalog) Image(imageID string) (Image, error) {
	for _, image := range c.Images {
		if image.ID == imageID {
			return image, nil
		}
	}
	return Image{}, fmt.Errorf("未知图片 %q", imageID)
}

func (c Catalog) Version(imageID, version string) (domain.ImageVersion, error) {
	image, err := c.Image(imageID)
	if err != nil {
		return domain.ImageVersion{}, err
	}
	for _, candidate := range image.Versions {
		if candidate.Name == version {
			return candidate, nil
		}
	}
	return domain.ImageVersion{}, fmt.Errorf("图片 %q 没有版本 %q", imageID, version)
}

func (c Catalog) DefaultVersion(imageID string) (string, error) {
	image, err := c.Image(imageID)
	if err != nil {
		return "", err
	}
	if len(image.Versions) == 0 {
		return "", fmt.Errorf("图片 %q 没有可用版本", imageID)
	}
	return image.Versions[0].Name, nil
}

func (c Catalog) Validate() error {
	for _, image := range c.Images {
		if image.ID == "" || len(image.Versions) == 0 {
			return fmt.Errorf("图片 %q 缺少 id 或版本", image.ID)
		}
		for _, version := range image.Versions {
			regions := c.RegionsForRun(image.ID, version.Name, 2)
			seen := make(map[string]bool, len(regions))
			for _, region := range regions {
				if seen[region.ID] {
					return fmt.Errorf("%s/%s 区域 id %q 重复", image.ID, version.Name, region.ID)
				}
				seen[region.ID] = true
				if err := region.BBox.Validate(version.Width, version.Height); err != nil {
					return fmt.Errorf("%s/%s/%s: %w", image.ID, version.Name, region.ID, err)
				}
			}
		}
	}
	return nil
}

func (c Catalog) RegionIDs(imageID, version string, run int) ([]string, error) {
	regions := c.RegionsForRun(imageID, version, run)
	ids := make([]string, 0, len(regions))
	for _, region := range regions {
		ids = append(ids, region.ID)
	}
	sort.Strings(ids)
	return ids, nil
}
