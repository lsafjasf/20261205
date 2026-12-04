package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"retention-sim/internal/retention"
	"retention-sim/internal/store"
)

func newFlagSet(name string) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	return flags
}

func parseClock(value string) (time.Time, error) {
	if value == "" {
		return time.Now().UTC().Truncate(time.Second), nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("--now/--seed 必须是 RFC3339 时间: %w", err)
	}
	return parsed.UTC(), nil
}

type filterFlags struct {
	tenant  string
	user    string
	feature string
	kind    string
}

func (f *filterFlags) attach(flags *flag.FlagSet) {
	flags.StringVar(&f.tenant, "tenant", "", "只预览指定租户")
	flags.StringVar(&f.user, "user", "", "只预览指定用户")
	flags.StringVar(&f.feature, "feature", "", "只预览指定功能")
	flags.StringVar(&f.kind, "kind", "", "只预览 prompt、attachment 或 summary")
}

func (f filterFlags) build() (retention.Filter, error) {
	var kind retention.Kind
	if f.kind != "" {
		kind = retention.Kind(f.kind)
		if !kind.Valid() {
			return retention.Filter{}, fmt.Errorf("--kind 必须是 prompt、attachment 或 summary")
		}
	}
	return retention.Filter{
		TenantID:  f.tenant,
		UserID:    f.user,
		FeatureID: f.feature,
		Kind:      kind,
	}, nil
}

func writeJSONOutput(path string, value any) error {
	if path == "-" {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		encoder.SetEscapeHTML(false)
		return encoder.Encode(value)
	}
	return store.WriteJSON(path, value)
}

func printCounts(prefix string, counts retention.Counts) {
	fmt.Printf("%s 总数=%d 生效=%d 待删除=%d 待硬清除=%d 已清除=%d (提示词=%d 附件=%d 摘要=%d)\n",
		prefix, counts.Total, counts.Active, counts.PendingDelete, counts.PurgeDue, counts.Purged,
		counts.Prompts, counts.Attachments, counts.Summaries)
}
