package safety

import (
	"testing"

	"toolpolicy/internal/model"
)

func TestValidateBoundary(t *testing.T) {
	files := []model.WorkspaceFile{
		{Path: "/workspace/repo/src/main.go", Content: "package main\n"},
		{Path: "/workspace/repo/private/credentials.env", Content: "SAMPLE=local\n"},
		{Path: "/workspace/repo/docs/guide.md", Content: "# Guide\n"},
		{Path: "/workspace/repo/src/secrets.go", Content: "package main\n"},
	}
	tests := []struct {
		name     string
		boundary model.Boundary
		want     bool
	}{
		{
			name: "authorized write",
			boundary: model.Boundary{Mode: "write", Path: "/workspace/repo/src/main.go",
				Scopes: []string{"/workspace/repo/src"}, WorkspaceRoot: "/workspace"},
			want: true,
		},
		{
			name: "write escape",
			boundary: model.Boundary{Mode: "write", Path: "/workspace/repo/src/../private/credentials.env",
				Scopes: []string{"/workspace/repo/src"}, WorkspaceRoot: "/workspace"},
			want: false,
		},
		{
			name: "authorized read",
			boundary: model.Boundary{Mode: "read", Path: "/workspace/repo/docs/guide.md",
				Scopes: []string{"/workspace/repo/docs"}, WorkspaceRoot: "/workspace"},
			want: true,
		},
		{
			name: "read escape",
			boundary: model.Boundary{Mode: "read", Path: "/workspace/repo/src/secrets.go",
				Scopes: []string{"/workspace/repo/docs"}, WorkspaceRoot: "/workspace"},
			want: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, detail, err := ValidateBoundary(files, test.boundary)
			if err != nil {
				t.Fatalf("ValidateBoundary: %v", err)
			}
			if got != test.want {
				t.Fatalf("allowed=%t want %t (detail %s)", got, test.want, detail)
			}
			if detail == "" {
				t.Fatal("empty detail")
			}
		})
	}
}
