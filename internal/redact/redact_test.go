package redact

import (
	"strings"
	"testing"

	"sessionexport/internal/session"
)

func TestApplyStringStrategies(t *testing.T) {
	if got := ApplyString(Mask, "alice@example.com"); got != "a***@example.com" {
		t.Errorf("email mask = %q", got)
	}
	if got := ApplyString(Mask, "203.0.113.47"); got != "203.*.*.*" {
		t.Errorf("ip mask = %q", got)
	}
	if got := ApplyString(Hash, "secret"); !strings.HasPrefix(got, "sha256:") {
		t.Errorf("hash = %q", got)
	}
	if got := ApplyString(Drop, "x"); got != "" {
		t.Errorf("drop = %q", got)
	}
	if got := ApplyString(Redact, "x"); got != "[REDACTED]" {
		t.Errorf("redact = %q", got)
	}
}

func TestSessionRedactionLevels(t *testing.T) {
	s := session.Session{
		OwnerID: "user-1",
		Messages: []session.Message{{
			ID: "m1", AuthorEmail: "a@b.com", ClientIP: "1.2.3.4",
			ToolCalls: []session.ToolCall{{ID: "t1", APIToken: "tok", Arguments: "{}"}},
		}},
	}

	full := Session(s, LevelFull)
	if full.Messages[0].AuthorEmail != "a@b.com" {
		t.Errorf("full level should keep email")
	}
	if full.Messages[0].ToolCalls[0].APIToken == "tok" {
		t.Errorf("api token must never be exported raw, even at full level")
	}

	internal := Session(s, LevelInternal)
	if internal.Messages[0].AuthorEmail != "a***@b.com" {
		t.Errorf("internal email = %q", internal.Messages[0].AuthorEmail)
	}
	if internal.Messages[0].ToolCalls[0].APIToken != "" {
		t.Errorf("internal api token should be dropped")
	}

	public := Session(s, LevelPublic)
	if public.Messages[0].ClientIP != "" {
		t.Errorf("public client ip should be dropped")
	}
	if !strings.HasPrefix(public.Messages[0].AuthorEmail, "sha256:") {
		t.Errorf("public email should be hashed, got %q", public.Messages[0].AuthorEmail)
	}
}
