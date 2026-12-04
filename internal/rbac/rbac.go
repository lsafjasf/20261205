package rbac

import (
	"multimodal-upload/internal/model"
)

// Role describes what one caller is allowed to upload.
type Role struct {
	Name       string
	Label      string
	Allowed    map[model.MediaKind]bool
	MaxBatch   int
	CanRetry   bool
	CanListAll bool
}

// Policy is the static, local authorization table for the upload page.
type Policy struct {
	roles map[string]Role
}

// NewPolicy builds the default role table.
func NewPolicy() *Policy {
	imageAudio := map[model.MediaKind]bool{
		model.KindImage: true,
		model.KindAudio: true,
	}
	all := map[model.MediaKind]bool{
		model.KindImage:    true,
		model.KindAudio:    true,
		model.KindDocument: true,
	}
	return &Policy{roles: map[string]Role{
		"viewer": {
			Name: "viewer", Label: "只读访客",
			Allowed: map[model.MediaKind]bool{}, MaxBatch: 0,
			CanRetry: false, CanListAll: false,
		},
		"uploader": {
			Name: "uploader", Label: "上传者",
			Allowed: imageAudio, MaxBatch: 20,
			CanRetry: true, CanListAll: false,
		},
		"admin": {
			Name: "admin", Label: "管理员",
			Allowed: all, MaxBatch: 50,
			CanRetry: true, CanListAll: true,
		},
	}}
}

// Resolve returns the role for a caller. Unknown roles map to viewer.
func (p *Policy) Resolve(name string) (Role, bool) {
	if role, ok := p.roles[name]; ok {
		return role, true
	}
	role, _ := p.roles["viewer"]
	return role, false
}

// CanUpload reports whether the role may upload the given media kind.
func (p *Policy) CanUpload(role Role, kind model.MediaKind) bool {
	return role.Allowed[kind]
}

// Roles returns all roles for the capability endpoint.
func (p *Policy) Roles() []Role {
	names := []string{"viewer", "uploader", "admin"}
	out := make([]Role, 0, len(names))
	for _, name := range names {
		out = append(out, p.roles[name])
	}
	return out
}
