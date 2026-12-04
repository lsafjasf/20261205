package mockscan

import (
	"context"
	"testing"

	"multimodal-upload/internal/model"
)

func TestScanCorruptionKeepsErrorLocation(t *testing.T) {
	data := []byte("prefix-" + string(CorruptionMarker) + "tail-bytes")
	out := Scan(context.Background(), "png", model.KindImage, data)
	if out.OK || !out.Permanent {
		t.Fatal("损坏文件应为永久性失败")
	}
	if out.ErrorCode != "FILE_CORRUPT" || out.ErrorAt == nil {
		t.Fatalf("期望损坏位置，得到 %+v", out)
	}
	if out.ErrorAt.Offset != 7 || out.ErrorAt.Marker != string(CorruptionMarker) {
		t.Fatalf("错误位置不正确: %+v", out.ErrorAt)
	}
}

func TestScanFailureIsRetryable(t *testing.T) {
	data := []byte(string(ScanFailMarker) + "payload")
	out := Scan(context.Background(), "wav", model.KindAudio, data)
	if out.OK || out.Permanent {
		t.Fatal("扫描失败应是可重试的非永久错误")
	}
	if out.ErrorCode != "SCAN_FAILED" {
		t.Fatalf("期望 SCAN_FAILED，得到 %s", out.ErrorCode)
	}
}

func TestParseRetriesThenSucceeds(t *testing.T) {
	data := []byte(string(ParseRetryMarker) + "content")
	att := &model.Attachment{ID: "a1", Kind: model.KindDocument, Format: "pdf"}

	first := Parse(att, data)
	if first.OK || first.ErrorCode != "PARSE_RETRYABLE" || first.ErrorAt == nil {
		t.Fatalf("首次解析应可重试失败，得到 %+v", first)
	}

	second := Parse(att, data)
	if !second.OK || second.Result["source"] != "local-mock" {
		t.Fatalf("第二次解析应成功，得到 %+v", second)
	}
	if att.Attempts != 2 {
		t.Fatalf("尝试次数应为 2，得到 %d", att.Attempts)
	}
}

func TestRecognizeImageUsesStdlib(t *testing.T) {
	// Minimal 1x1 PNG generated via stdlib in validate test header is not
	// decodable alone; use a real base64-decoded PNG fixture instead.
	png := mustPNG(t)
	profile := Recognize("png", model.KindImage, png)
	if profile.Dimensions != "1x1" {
		t.Fatalf("期望本地识别尺寸 1x1，得到 %q notes=%v", profile.Dimensions, profile.Notes)
	}
}
