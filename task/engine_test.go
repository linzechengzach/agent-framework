package task

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/linzechengzach/agent-framework/identity"
)

var scope = identity.Scope{OwnerID: "owner", AgentID: "a", ConversationID: "c"}

func wait(t *testing.T, e *Engine, id string, want Status) Snapshot {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	s, err := e.Wait(ctx, scope.OwnerID, id)
	if err != nil || s.Status != want {
		t.Fatalf("got %+v %v, want %s", s, err, want)
	}
	return s
}

func TestApprovalReleasesWorker(t *testing.T) {
	e := New(1)
	defer e.Close()
	id, _ := e.Submit(scope, Options{}, func(ctx context.Context, in Input) (Outcome, error) {
		if in.ID == "" {
			return Outcome{Question: "Continue?", ApproverID: "reviewer"}, nil
		}
		return Outcome{Result: in.Answer}, nil
	})
	q := wait(t, e, id, Awaiting).Request
	other, _ := e.Submit(scope, Options{}, func(context.Context, Input) (Outcome, error) { return Outcome{}, nil })
	wait(t, e, other, Completed)
	if e.Respond("stranger", id, q.ID, "yes") == nil || e.Respond("reviewer", id, "stale", "yes") == nil {
		t.Fatal("unauthorized input")
	}
	if err := e.Respond("reviewer", id, q.ID, "no"); err != nil {
		t.Fatal(err)
	}
	if e.Respond("reviewer", id, q.ID, "yes") == nil {
		t.Fatal("duplicate input")
	}
	if wait(t, e, id, Completed).Result != "no" {
		t.Fatal("lost answer")
	}
}

func TestCancelDelayed(t *testing.T) {
	e := New(1)
	defer e.Close()
	var n atomic.Int32
	id, _ := e.Submit(scope, Options{}, func(context.Context, Input) (Outcome, error) {
		n.Add(1)
		return Outcome{Delay: 100 * time.Millisecond}, nil
	})
	deadline := time.Now().Add(time.Second)
	for {
		if s, _ := e.Get("owner", id); s.Status == Waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("not waiting")
		}
		time.Sleep(time.Millisecond)
	}
	if e.Cancel("x", id) == nil {
		t.Fatal("wrong owner")
	}
	e.Cancel("owner", id)
	time.Sleep(130 * time.Millisecond)
	wait(t, e, id, Cancelled)
	if n.Load() != 1 {
		t.Fatal("resumed after cancellation")
	}
}

func TestDedupScope(t *testing.T) {
	e := New(2)
	defer e.Close()
	submit := func(s identity.Scope) string {
		id, err := e.Submit(s, Options{Key: "same"}, func(context.Context, Input) (Outcome, error) { return Outcome{}, nil })
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	id := submit(scope)
	if id != submit(scope) {
		t.Fatal("duplicate")
	}
	for _, s := range []identity.Scope{{OwnerID: "other", AgentID: "a", ConversationID: "c"}, {OwnerID: "owner", AgentID: "b", ConversationID: "c"}, {OwnerID: "owner", AgentID: "a", ConversationID: "other"}} {
		if id == submit(s) {
			t.Fatal("scope collision")
		}
	}
	if _, err := e.Get("other", id); err == nil {
		t.Fatal("unexpected access")
	}
}

func TestRetryTimeoutPanic(t *testing.T) {
	e := New(1)
	defer e.Close()
	var n int
	id, _ := e.Submit(scope, Options{MaxRetries: 1}, func(ctx context.Context, in Input) (Outcome, error) {
		n++
		if n == 1 {
			return Outcome{}, errors.New("retry")
		}
		return Outcome{Result: ID(ctx)}, nil
	})
	if s := wait(t, e, id, Completed); s.Retries != 1 || s.Result != id {
		t.Fatal(s)
	}
	id, _ = e.Submit(scope, Options{Timeout: 30 * time.Millisecond}, func(ctx context.Context, in Input) (Outcome, error) { <-ctx.Done(); return Outcome{}, ctx.Err() })
	wait(t, e, id, Timeout)
	id, _ = e.Submit(scope, Options{}, func(context.Context, Input) (Outcome, error) { panic("boom") })
	wait(t, e, id, Failed)
}
