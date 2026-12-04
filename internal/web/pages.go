package web

import (
	"embed"
	"fmt"
	"html/template"
	"io"
	"strings"
	"time"

	"attachmentlifecycle/internal/model"
)

//go:embed templates/*.html assets/*.css
var assets embed.FS

type pageData struct {
	Replay   model.ReplayDoc
	CSS      template.CSS
	TempKey  string
	BlobKey  string
	IndexKey string
	HasTemp  bool
	HasBlob  bool
	HasIndex bool
}

type listItem struct {
	Attachment     model.Attachment
	LiveReferences int
}

type listData struct {
	Attachments []listItem
	Quota       model.QuotaSummary
	CSS         template.CSS
}

func newTemplates() (*template.Template, template.CSS, error) {
	css, err := assets.ReadFile("assets/style.css")
	if err != nil {
		return nil, "", err
	}
	funcs := template.FuncMap{
		"fmtTime":      formatTime,
		"fmtBytes":     formatBytes,
		"stateLabel":   stateLabel,
		"outcomeClass": outcomeClass,
		"refList":      referenceList,
	}
	tpl, err := template.New("pages").Funcs(funcs).ParseFS(assets, "templates/*.html")
	if err != nil {
		return nil, "", err
	}
	return tpl, template.CSS(css), nil
}

// RenderList writes the lifecycle index page.
func (s *Server) RenderList(w io.Writer) error {
	attachments := s.svc.ListAttachments()
	items := make([]listItem, 0, len(attachments))
	for _, att := range attachments {
		items = append(items, listItem{
			Attachment:     att,
			LiveReferences: len(s.svc.LiveReferences(att.ID)),
		})
	}
	return s.tpl.ExecuteTemplate(w, "list.html", listData{
		Attachments: items,
		Quota:       s.svc.QuotaSummary(),
		CSS:         s.css,
	})
}

// RenderLifecycle writes a page entirely from one replay snapshot. This is
// also used by the demo command to persist artifacts/lifecycle-demo/lifecycle.html.
func (s *Server) RenderLifecycle(w io.Writer, id string, generatedAt time.Time) error {
	replay, err := s.svc.Replay(id, generatedAt)
	if err != nil {
		return err
	}
	return s.RenderReplay(w, replay)
}

// RenderReplay writes a lifecycle page using only the supplied snapshot.
// This is the same representation persisted as lifecycle-replay.json.
func (s *Server) RenderReplay(w io.Writer, replay model.ReplayDoc) error {
	att := replay.Replay.Attachment
	tempKey, blobKey, indexKey := replayObjectKeys(att.ID)
	hasTemp, hasBlob, hasIndex := replayObjectPresence(replay.Replay)
	data := pageData{
		Replay:   replay,
		CSS:      s.css,
		TempKey:  tempKey,
		BlobKey:  blobKey,
		IndexKey: indexKey,
		HasTemp:  hasTemp,
		HasBlob:  hasBlob,
		HasIndex: hasIndex,
	}
	return s.tpl.ExecuteTemplate(w, "lifecycle.html", data)
}

func replayObjectKeys(id string) (temp, blob, index string) {
	return "tmp/" + id + ".upload", "blobs/" + id, "indexes/" + id + ".json"
}

func replayObjectPresence(body model.ReplayBody) (hasTemp, hasBlob, hasIndex bool) {
	hasTemp = body.Attachment.State == model.StateUploading
	hasBlob = body.Attachment.State == model.StateParsing ||
		body.Attachment.State == model.StateIndexing ||
		body.Attachment.State == model.StateReferencing ||
		body.Attachment.State == model.StateReferenced ||
		body.Attachment.State == model.StatePendingCleanup
	hasIndex = body.Attachment.State == model.StateIndexing ||
		body.Attachment.State == model.StateReferencing ||
		body.Attachment.State == model.StateReferenced ||
		(body.Attachment.State == model.StatePendingCleanup && body.Attachment.FailureReason == "")
	return hasTemp, hasBlob, hasIndex
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.UTC().Format("2006-01-02 15:04:05 UTC")
}

func formatBytes(n int64) string {
	const (
		kb = 1024
		mb = 1024 * 1024
		gb = 1024 * 1024 * 1024
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.1f GB", float64(n)/gb)
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/mb)
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/kb)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func stateLabel(state model.State) string {
	words := strings.Split(string(state), "_")
	for i, word := range words {
		if word == "" {
			continue
		}
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}

func outcomeClass(outcome string) string {
	if outcome == "kept" {
		return "badge-kept"
	}
	return "badge-delete"
}

func referenceList(refs []model.Reference) string {
	labels := make([]string, 0, len(refs))
	for _, ref := range refs {
		labels = append(labels, ref.Kind+":"+ref.SourceID)
	}
	return strings.Join(labels, ", ")
}
