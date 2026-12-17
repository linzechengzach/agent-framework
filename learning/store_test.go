package learning

import (
	"bytes"
	"context"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/linzechengzach/agent-framework/identity"
)

func TestFeedbackIsolationAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stats.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	r, err := s.Append(ctx, Record{Scope: identity.Scope{OwnerID: "one", AgentID: "a", ConversationID: "thread"}, Action: "help", Policy: "v1", Bucket: "known", Tools: []string{"check"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Tools[0] = "changed"
	bad := r.Scope
	bad.OwnerID = "two"
	if s.Feedback(ctx, bad, r.ID, 1) == nil || s.Feedback(ctx, r.Scope, r.ID, math.NaN()) == nil {
		t.Fatal("invalid feedback accepted")
	}
	var wg sync.WaitGroup
	var wins atomic.Int32
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.Feedback(ctx, r.Scope, r.ID, 0.75) == nil {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal(wins.Load())
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Stats(r.Key())["help"]; got.Count != 1 || got.Mean != 0.75 {
		t.Fatal(got)
	}
	for _, key := range []Key{{"two", "a", "v1", "known"}, {"one", "b", "v1", "known"}, {"one", "a", "v2", "known"}, {"one", "a", "v1", "other"}} {
		if len(s.Stats(key)) != 0 {
			t.Fatal("stats leaked", key)
		}
	}
	var b bytes.Buffer
	if err = s.Export(&b, bad); err != nil || b.Len() != 0 {
		t.Fatal("export leaked")
	}
	if err = s.Export(&b, r.Scope); err != nil || !strings.Contains(b.String(), "check") {
		t.Fatal(err, b.String())
	}
}

func TestCancelledWritesDoNotCount(t *testing.T) {
	s := New()
	ctx, cancel := context.WithCancel(context.Background())
	r, err := s.Append(ctx, Record{Scope: identity.Scope{OwnerID: "o", AgentID: "a", ConversationID: "c"}, Action: "ask", Policy: "p", Bucket: "b"})
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if s.Feedback(ctx, r.Scope, r.ID, 1) == nil || len(s.Stats(r.Key())) != 0 || s.Records(r.Scope)[0].Score != nil {
		t.Fatal("cancelled feedback committed")
	}
}
