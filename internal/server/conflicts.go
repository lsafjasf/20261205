package server

import (
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"time"

	"crossdevicesync/internal/session"
	"crossdevicesync/internal/store"
)

const conflictPage = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>会话 {{.SessionID}} 的冲突页</title>
<style>
body { font-family: -apple-system, "Segoe UI", sans-serif; margin: 2rem; color: #1f2937; }
table { border-collapse: collapse; width: 100%; }
th, td { border: 1px solid #d1d5db; padding: .5rem .75rem; vertical-align: top; text-align: left; }
th { background: #f3f4f6; }
.unresolved { color: #b45309; font-weight: 600; }
.resolved { color: #047857; }
code { background: #f3f4f6; padding: .1rem .3rem; border-radius: 4px; }
form { display: inline; }
button { margin-right: .4rem; }
</style>
</head>
<body>
<h1>会话冲突页</h1>
<p>会话 ID：<code>{{.SessionID}}</code>，共 {{len .Conflicts}} 项冲突。未解决项不会被任何设备静默覆盖。</p>
<table>
<thead><tr><th>类型</th><th>对象</th><th>旧设备 / 本地值</th><th>新设备 / 远端值</th><th>基线值</th><th>状态</th><th>操作</th></tr></thead>
<tbody>
{{range .Conflicts}}
<tr>
<td>{{.Kind}}</td>
<td><code>{{.EntityPath}}</code></td>
<td>{{.LocalValue}}</td>
<td>{{.RemoteValue}}</td>
<td>{{.BaseValue}}</td>
<td>{{if eq (printf "%s" .Resolution) "unresolved"}}<span class="unresolved">未解决</span>{{else}}<span class="resolved">{{.Resolution}}</span>{{end}}</td>
<td>{{if eq (printf "%s" .Resolution) "unresolved"}}
<form method="post" action="/sessions/{{$.SessionID}}/conflicts/{{.ID}}/resolve">
<input type="hidden" name="resolution" value="local">
<button type="submit">保留本地</button>
</form>
<form method="post" action="/sessions/{{$.SessionID}}/conflicts/{{.ID}}/resolve">
<input type="hidden" name="resolution" value="remote">
<button type="submit">采用远端</button>
</form>
{{else}}—{{end}}</td>
</tr>
{{end}}
</tbody>
</table>
</body>
</html>`

var conflictPageTmpl = template.Must(template.New("conflicts").Parse(conflictPage))

type conflictPageData struct {
	SessionID string
	Conflicts []session.Conflict
}

func (s *Server) conflicts(w http.ResponseWriter, r *http.Request) {
	sessionID := r.PathValue("id")
	conflicts, err := s.store.ListConflicts(sessionID)
	if err != nil {
		s.mapStoreError(w, err)
		return
	}
	if prefersHTML(r) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = conflictPageTmpl.Execute(w, conflictPageData{SessionID: sessionID, Conflicts: conflicts})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sessionId": sessionID,
		"conflicts": conflicts,
	})
}

type resolveRequest struct {
	Resolution session.Resolution `json:"resolution"`
}

func (s *Server) resolveConflict(w http.ResponseWriter, r *http.Request) {
	sessionID := r.PathValue("id")
	conflictID := r.PathValue("conflictId")

	var req resolveRequest
	if prefersHTML(r) {
		if err := r.ParseForm(); err == nil && r.FormValue("resolution") != "" {
			req.Resolution = session.Resolution(r.FormValue("resolution"))
		}
	} else if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Resolution != session.ResolutionLocal && req.Resolution != session.ResolutionRemote {
		writeError(w, http.StatusBadRequest, errors.New("resolution must be 'local' or 'remote'"))
		return
	}

	updated, err := s.store.ResolveConflict(sessionID, conflictID, req.Resolution)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	deviceID := r.Header.Get("X-Device-Id")
	if deviceID != "" {
		_ = s.store.RecordOperation(store.Operation{
			EntryID:   "resolve:" + conflictID + ":" + string(req.Resolution),
			DeviceID:  deviceID,
			SessionID: sessionID,
			Action:    "resolve_conflict",
			Detail:    string(req.Resolution),
			At:        time.Now().UTC(),
		})
	}

	if prefersHTML(r) {
		http.Redirect(w, r, "/sessions/"+sessionID+"/conflicts", http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": updated})
}

func prefersHTML(r *http.Request) bool {
	accept := r.Header.Get("Accept")
	if len(accept) >= 9 && accept[:9] == "text/html" {
		return true
	}
	if r.Header.Get("Content-Type") == "application/x-www-form-urlencoded" {
		return true
	}
	return false
}
