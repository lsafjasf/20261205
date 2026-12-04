package safety

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"toolpolicy/internal/model"
)

// ValidateBoundary materializes the local permission-boundary sample and
// proves the requested read or write inside an os.Root scoped to each
// authorized directory. os.Root (Go 1.24) rejects escaped paths and
// symlinks that leave the directory tree.
func ValidateBoundary(files []model.WorkspaceFile, boundary model.Boundary) (bool, string, error) {
	sandbox, err := os.MkdirTemp("", "toolpolicy-scope-*")
	if err != nil {
		return false, "", err
	}
	defer os.RemoveAll(sandbox)

	root := boundary.WorkspaceRoot
	if root == "" {
		root = "/workspace"
	}
	if err := materialize(sandbox, root, files); err != nil {
		return false, "", err
	}

	target := filepath.Clean(filepath.FromSlash(boundary.Path))
	for _, scope := range boundary.Scopes {
		cleanScope := filepath.Clean(filepath.FromSlash(scope))
		physical, relErr := relativeToWorkspace(sandbox, root, cleanScope)
		if relErr != nil {
			return false, "", relErr
		}
		rootDir, openErr := os.OpenRoot(physical)
		if openErr != nil {
			return false, "", fmt.Errorf("open scope root %q: %w", scope, openErr)
		}
		rel, relErr := filepath.Rel(cleanScope, target)
		if relErr != nil {
			rootDir.Close()
			continue
		}
		allowed, accessErr := access(rootDir, string(boundaryMode(boundary.Mode)), rel)
		rootDir.Close()
		if accessErr == nil && allowed {
			return true, boundaryDetail(boundary), nil
		}
	}
	return false, boundaryDetail(boundary), nil
}

func boundaryDetail(boundary model.Boundary) string {
	quoted := make([]string, 0, len(boundary.Scopes))
	for _, scope := range boundary.Scopes {
		quoted = append(quoted, strconv.Quote(scope))
	}
	return fmt.Sprintf("path=%q scopes=[%s]", boundary.Path, strings.Join(quoted, ", "))
}

func boundaryMode(mode string) string {
	if mode == "" {
		return "read"
	}
	return mode
}

func access(root *os.Root, mode, rel string) (bool, error) {
	switch mode {
	case "write":
		f, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE, 0o600)
		if err != nil {
			return false, err
		}
		return true, f.Close()
	default:
		f, err := root.Open(rel)
		if err != nil {
			return false, err
		}
		return true, f.Close()
	}
}

func materialize(sandbox, root string, files []model.WorkspaceFile) error {
	for _, file := range files {
		physical, err := relativeToWorkspace(sandbox, root, filepath.Clean(filepath.FromSlash(file.Path)))
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(physical), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(physical, []byte(file.Content), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func relativeToWorkspace(sandbox, root, logical string) (string, error) {
	root = filepath.Clean(filepath.FromSlash(root))
	if logical == root {
		return sandbox, nil
	}
	prefix := root + string(filepath.Separator)
	if !strings.HasPrefix(logical, prefix) {
		return "", fmt.Errorf("path %q is outside workspace root %q", logical, root)
	}
	return filepath.Join(sandbox, strings.TrimPrefix(logical, prefix)), nil
}
