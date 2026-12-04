package session

import "testing"

func TestApplyResolutionRemoteOverwritesParagraph(t *testing.T) {
	sess := baseSession()
	sess.Messages[0].Paragraphs[0].Text = "local provisional"
	conflict := &Conflict{
		Kind:        ConflictParagraph,
		EntityPath:  "message/m1/paragraph/p1",
		RemoteValue: "text:remote chosen",
	}

	ApplyResolution(sess, conflict, ResolutionRemote, testTime())

	if sess.Messages[0].Paragraphs[0].Text != "remote chosen" {
		t.Fatalf("remote resolution not applied, got %q", sess.Messages[0].Paragraphs[0].Text)
	}
	if sess.Messages[0].Paragraphs[0].Deleted {
		t.Fatal("paragraph should not be marked deleted")
	}
}

func TestApplyResolutionLocalKeepsProvisionalValue(t *testing.T) {
	sess := baseSession()
	sess.Messages[0].Paragraphs[0].Text = "local provisional"
	conflict := &Conflict{
		Kind:        ConflictParagraph,
		EntityPath:  "message/m1/paragraph/p1",
		RemoteValue: "text:remote chosen",
	}

	ApplyResolution(sess, conflict, ResolutionLocal, testTime())

	if sess.Messages[0].Paragraphs[0].Text != "local provisional" {
		t.Fatalf("local resolution must keep provisional value, got %q", sess.Messages[0].Paragraphs[0].Text)
	}
}

func TestApplyResolutionRemoteToolStatus(t *testing.T) {
	sess := baseSession()
	sess.ToolSteps[0].Status = "completed"
	conflict := &Conflict{
		Kind:        ConflictToolStatus,
		EntityPath:  "tool/t1/status",
		RemoteValue: "failed",
	}

	ApplyResolution(sess, conflict, ResolutionRemote, testTime())

	if sess.ToolSteps[0].Status != "failed" {
		t.Fatalf("expected failed status, got %s", sess.ToolSteps[0].Status)
	}
}
