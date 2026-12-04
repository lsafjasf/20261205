package lifecycle

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"attachmentlifecycle/internal/model"
)

// ObjectStore keeps upload temp files, promoted blobs, and index metadata.
// The attachment ID is server-generated, so it is safe to use in paths.
type ObjectStore struct {
	root string
}

func NewObjectStore(root string) *ObjectStore {
	return &ObjectStore{root: root}
}

func (o *ObjectStore) objectKey(kind, id string) string {
	switch kind {
	case "temp":
		return "tmp/" + id + ".upload"
	case "blob":
		return "blobs/" + id
	case "index":
		return "indexes/" + id + ".json"
	default:
		return kind
	}
}

// TempObject, BlobObject and IndexObject are the stable object names shown by
// the replay page.
func (o *ObjectStore) TempObject(id string) string  { return o.objectKey("temp", id) }
func (o *ObjectStore) BlobObject(id string) string  { return o.objectKey("blob", id) }
func (o *ObjectStore) IndexObject(id string) string { return o.objectKey("index", id) }

func (o *ObjectStore) path(key string) string {
	return filepath.Join(o.root, filepath.FromSlash(key))
}

// CreateTemp writes the uploaded bytes, or allocates a placeholder of the
// declared size when the API only sent metadata.
func (o *ObjectStore) CreateTemp(id string, size int64, content []byte) error {
	path := o.path(o.TempObject(id))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create temp object directory: %w", err)
	}
	if len(content) > 0 {
		if err := os.WriteFile(path, content, 0o600); err != nil {
			return fmt.Errorf("write temp object: %w", err)
		}
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create temp object: %w", err)
	}
	defer f.Close()
	if size > 0 {
		if err := f.Truncate(size); err != nil {
			return fmt.Errorf("allocate temp object: %w", err)
		}
	}
	return nil
}

// Promote moves a completed upload from the temporary namespace to blobs.
func (o *ObjectStore) Promote(id string) error {
	src := o.path(o.TempObject(id))
	dst := o.path(o.BlobObject(id))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("create blob directory: %w", err)
	}
	if err := os.Rename(src, dst); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("promote temp object: %w", err)
	}
	return nil
}

// WriteIndex persists deterministic index metadata for a parsed attachment.
func (o *ObjectStore) WriteIndex(att model.Attachment, pages int) error {
	path := o.path(o.IndexObject(att.ID))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create index directory: %w", err)
	}
	doc := struct {
		AttachmentID string `json:"attachment_id"`
		Filename     string `json:"filename"`
		Pages        int    `json:"pages"`
	}{
		AttachmentID: att.ID,
		Filename:     att.Filename,
		Pages:        pages,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal index object: %w", err)
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return fmt.Errorf("write index object: %w", err)
	}
	return nil
}

// RemoveAll deletes every object namespace for an attachment.
func (o *ObjectStore) RemoveAll(id string) error {
	var joined error
	for _, key := range []string{o.TempObject(id), o.BlobObject(id), o.IndexObject(id)} {
		if err := os.Remove(o.path(key)); err != nil && !errors.Is(err, os.ErrNotExist) {
			joined = errors.Join(joined, fmt.Errorf("remove %s: %w", key, err))
		}
	}
	return joined
}

func (o *ObjectStore) Exists(key string) bool {
	_, err := os.Stat(o.path(key))
	return err == nil
}
