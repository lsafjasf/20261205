// Package client is a thin net/http client that simulates one device
// participating in cross-device session sync.
package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"crossdevicesync/internal/server"
	"crossdevicesync/internal/session"
)

// Client represents one physical device. It tracks the base revision of the
// session so the server can perform a three-way merge.
type Client struct {
	BaseURL      string
	DeviceID     string
	HTTPClient   *http.Client
	BaseRevision int64
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return http.DefaultClient
}

func (c *Client) do(method, path string, body any) ([]byte, int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.BaseURL+path, reader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("X-Device-Id", c.DeviceID)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode >= 300 {
		return raw, resp.StatusCode, fmt.Errorf("client: %s %s -> %d: %s", method, path, resp.StatusCode, string(raw))
	}
	return raw, resp.StatusCode, nil
}

// CreateSession registers a new session and remembers its revision.
func (c *Client) CreateSession(sess *session.Session) (*session.Session, error) {
	raw, _, err := c.do(http.MethodPost, "/sessions", sess)
	if err != nil {
		return nil, err
	}
	var created session.Session
	if err := json.Unmarshal(raw, &created); err != nil {
		return nil, err
	}
	c.BaseRevision = created.Revision
	return &created, nil
}

// GetSession pulls the latest session without advancing the base revision.
func (c *Client) GetSession(id string) (*session.Session, error) {
	raw, _, err := c.do(http.MethodGet, "/sessions/"+id, nil)
	if err != nil {
		return nil, err
	}
	var sess session.Session
	if err := json.Unmarshal(raw, &sess); err != nil {
		return nil, err
	}
	return &sess, nil
}

// Sync uploads the device's local edits. The returned merged session becomes
// the device's new local state and base revision.
func (c *Client) Sync(local *session.Session) (*server.SyncResponse, error) {
	raw, _, err := c.do(http.MethodPost, "/sessions/"+local.ID+"/sync", server.SyncRequest{
		Local:        local,
		BaseRevision: c.BaseRevision,
	})
	if err != nil {
		return nil, err
	}
	var resp server.SyncResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	c.BaseRevision = resp.Session.Revision
	return &resp, nil
}

// ResolveConflict reports a human decision from the conflict page.
func (c *Client) ResolveConflict(sessionID, conflictID string, resolution session.Resolution) error {
	_, _, err := c.do(http.MethodPost,
		fmt.Sprintf("/sessions/%s/conflicts/%s/resolve", sessionID, conflictID),
		map[string]string{"resolution": string(resolution)})
	return err
}

// DeviceLog reads this device's last sync time and deduplicated log.
func (c *Client) DeviceLog() (map[string]any, error) {
	raw, _, err := c.do(http.MethodGet, "/devices/"+c.DeviceID, nil)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Conflicts reads the conflict page data as JSON.
func (c *Client) Conflicts(sessionID string) ([]session.Conflict, error) {
	raw, _, err := c.do(http.MethodGet, "/sessions/"+sessionID+"/conflicts", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Conflicts []session.Conflict `json:"conflicts"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out.Conflicts, nil
}
