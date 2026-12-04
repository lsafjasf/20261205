// Package domain contains the shared data model. Coordinates are always
// expressed in pixels of the original image, never in screen pixels.
package domain

import (
	"errors"
	"fmt"
	"time"
)

// BBox is a rectangle in original-image pixel coordinates.
type BBox struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Validate checks that the rectangle is non-empty and fully inside the image.
func (b BBox) Validate(imageWidth, imageHeight int) error {
	if imageWidth <= 0 || imageHeight <= 0 {
		return errors.New("图片尺寸无效")
	}
	if b.X < 0 || b.Y < 0 {
		return fmt.Errorf("区域起点 (%d,%d) 不能为负数", b.X, b.Y)
	}
	if b.Width <= 0 || b.Height <= 0 {
		return fmt.Errorf("区域宽高必须为正数，当前 (%d,%d)", b.Width, b.Height)
	}
	if b.X+b.Width > imageWidth || b.Y+b.Height > imageHeight {
		return fmt.Errorf("区域 (%d,%d %d×%d) 超出原图 %d×%d",
			b.X, b.Y, b.Width, b.Height, imageWidth, imageHeight)
	}
	return nil
}

// RegionStatus describes a region's human-review state.
type RegionStatus string

const (
	StatusPending   RegionStatus = "pending"
	StatusConfirmed RegionStatus = "confirmed"
	StatusDeleted   RegionStatus = "deleted"
)

// Region is one recognition result or one frozen manual region.
type Region struct {
	ID               string       `json:"id"`
	Label            string       `json:"label"`
	Text             string       `json:"text"`
	BBox             BBox         `json:"bbox"`
	Confidence       float64      `json:"confidence"`
	Status           RegionStatus `json:"status"`
	TextSupplemented bool         `json:"textSupplemented,omitempty"`
}

// ManualRecord is the durable human decision. Region is a snapshot taken at
// the moment of the manual action; confirmed snapshots are never overwritten
// by a later recognition run.
type ManualRecord struct {
	ImageID      string     `json:"imageId"`
	ImageVersion string     `json:"imageVersion"`
	RegionID     string     `json:"regionId"`
	Confirmed    bool       `json:"confirmed"`
	Deleted      bool       `json:"deleted"`
	TextOverride *string    `json:"textOverride,omitempty"`
	Region       Region     `json:"region"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	ConfirmedAt  *time.Time `json:"confirmedAt,omitempty"`
}

// ImageVersion is one immutable image version listed by the local mock.
type ImageVersion struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Note   string `json:"note"`
}

// ImageInfo is the workspace header shown by the annotation page.
type ImageInfo struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Version      string `json:"version"`
	VersionLabel string `json:"versionLabel"`
	VersionNote  string `json:"versionNote"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	ImageURL     string `json:"imageUrl"`
}

type Stats struct {
	Total        int `json:"total"`
	Pending      int `json:"pending"`
	Confirmed    int `json:"confirmed"`
	Deleted      int `json:"deleted"`
	Supplemented int `json:"supplemented"`
}

type RecognitionMeta struct {
	Run             int `json:"run"`
	Detected        int `json:"detected"`
	PreservedManual int `json:"preservedManual"`
}

type Workspace struct {
	Image       ImageInfo       `json:"image"`
	Regions     []Region        `json:"regions"`
	Stats       Stats           `json:"stats"`
	Recognition RecognitionMeta `json:"recognition"`
}

type OperationResult struct {
	Workspace Workspace `json:"workspace"`
	Notice    string    `json:"notice"`
}

type ManualReference struct {
	RegionID  string       `json:"regionId"`
	Label     string       `json:"label"`
	Text      string       `json:"text"`
	BBox      BBox         `json:"bbox"`
	Status    RegionStatus `json:"status"`
	Confirmed bool         `json:"confirmed"`
	Deleted   bool         `json:"deleted"`
	UpdatedAt time.Time    `json:"updatedAt"`
}

type InvalidationRecord struct {
	ID            string            `json:"id"`
	ImageID       string            `json:"imageId"`
	OldVersion    string            `json:"oldVersion"`
	NewVersion    string            `json:"newVersion"`
	Reason        string            `json:"reason"`
	InvalidatedAt time.Time         `json:"invalidatedAt"`
	References    []ManualReference `json:"references"`
}
