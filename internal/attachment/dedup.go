package attachment

import "sync"

// DedupRecord is the archived result of a dedup decision.
type DedupRecord struct {
	Hash        string `json:"hash"`
	KeptID      string `json:"keptId"`
	KeptMessage string `json:"keptMessage"`
	DuplicateID string `json:"duplicateId"`
	Reason      string `json:"reason"`
	At          string `json:"at"`
}

// DedupTable keeps the first attachment seen for each content hash. Repeated
// content never enters the shared stream twice, so duplicate attachments can
// not create duplicate context even after a retry.
type DedupTable struct {
	mu    sync.RWMutex
	first map[string]dedupOwner
}

type dedupOwner struct {
	attachmentID string
	messageID    string
}

// NewDedupTable creates an empty table.
func NewDedupTable() *DedupTable {
	return &DedupTable{first: make(map[string]dedupOwner)}
}

// Lookup returns the owner of an already-seen hash, or empty strings when the
// content is new.
func (d *DedupTable) Lookup(hash string) (attachmentID, messageID string) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	owner, ok := d.first[hash]
	if !ok {
		return "", ""
	}
	return owner.attachmentID, owner.messageID
}

// Remember records the first owner of a content hash.
func (d *DedupTable) Remember(hash, attachmentID, messageID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.first[hash]; ok {
		return
	}
	d.first[hash] = dedupOwner{attachmentID: attachmentID, messageID: messageID}
}
