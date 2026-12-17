package memory

import (
	"context"
	"testing"

	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/model"
)

func TestIsolation(t *testing.T) {
	dir := t.TempDir()
	file, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, store := range []Store{New(), file} {
		ctx := context.Background()
		s := identity.Scope{OwnerID: "one", AgentID: "a", ConversationID: "../session"}
		if err = store.SetNote(ctx, s, "memo"); err != nil {
			t.Fatal(err)
		}
		if err = store.Append(ctx, s, model.Text("user", "private")); err != nil {
			t.Fatal(err)
		}
		if store == file {
			store, err = Open(dir)
			if err != nil {
				t.Fatal(err)
			}
		}
		h, n, err := store.Read(ctx, s)
		if err != nil || len(h) != 1 || n != "memo" {
			t.Fatal(err, h, n)
		}
		s.ConversationID = "other"
		h, n, err = store.Read(ctx, s)
		if err != nil || len(h) != 0 || n != "memo" {
			t.Fatal(err, h, n)
		}
		s.ConversationID = "../session"
		for _, s := range []identity.Scope{{OwnerID: "two", AgentID: "a", ConversationID: s.ConversationID}, {OwnerID: "one", AgentID: "b", ConversationID: s.ConversationID}} {
			h, n, err = store.Read(ctx, s)
			if err != nil || len(h) != 0 || n != "" {
				t.Fatal(err, h, n)
			}
		}
	}
}
