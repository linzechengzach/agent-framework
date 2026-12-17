// Package task schedules resumable in-process jobs. Waiting jobs occupy no worker.
package task

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/linzechengzach/agent-framework/event"
	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/interaction"
)

type Status string

const (
	Pending   Status = "pending"
	Running   Status = "running"
	Waiting   Status = "waiting"
	Awaiting  Status = "awaiting_input"
	Completed Status = "completed"
	Failed    Status = "failed"
	Cancelled Status = "cancelled"
	Timeout   Status = "timeout"
)

func (s Status) Terminal() bool {
	return s == Completed || s == Failed || s == Cancelled || s == Timeout
}

type Snapshot struct {
	ID                      string
	Scope                   identity.Scope
	Status                  Status
	Request                 interaction.Request
	Result, Error, Progress string
	Retries                 int
}

type Input struct{ ID, Answer string }
type Outcome struct {
	Result               string
	Delay                time.Duration
	Question, ApproverID string
}

type Step func(context.Context, Input) (Outcome, error)
type Options struct {
	Key        string
	Timeout    time.Duration
	MaxRetries int
	RetryDelay time.Duration
}

type key struct {
	scope identity.Scope
	token string
}

type job struct {
	Snapshot
	step    Step
	opts    Options
	ctx     context.Context
	cancel  context.CancelFunc
	input   Input
	timer   *time.Timer
	changed chan struct{}
	events  []event.Event
}

type Engine struct {
	mu      sync.Mutex
	ready   *sync.Cond
	jobs    map[string]*job
	keys    map[key]string
	queue   []*job
	closed  bool
	workers sync.WaitGroup
}

func New(workers int) *Engine {
	e := &Engine{jobs: map[string]*job{}, keys: map[key]string{}}
	e.ready = sync.NewCond(&e.mu)
	for i := 0; i < max(1, workers); i++ {
		e.workers.Add(1)
		go e.worker()
	}
	return e
}

func id() string { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func (j *job) change(s Status) {
	j.Status = s
	if s.Terminal() {
		j.cancel()
		if j.timer != nil {
			j.timer.Stop()
		}
		j.Request = interaction.Request{}
		j.step = nil
	}
	j.events = append(j.events, event.Event{Sequence: len(j.events) + 1, At: time.Now(), Scope: j.Scope, TaskID: j.ID, Status: string(s), Progress: j.Progress})
	close(j.changed)
	j.changed = make(chan struct{})
}

func (e *Engine) enqueue(j *job) { j.change(Pending); e.queue = append(e.queue, j); e.ready.Signal() }

// Submit deduplicates explicit keys within a scope for the lifetime of the engine.
// Jobs outlive the submitting request. Use Cancel or a deadline to stop one.
func (e *Engine) Submit(s identity.Scope, o Options, fn Step) (string, error) {
	if err := s.Validate(); err != nil {
		return "", err
	}
	if fn == nil || o.Timeout < 0 || o.MaxRetries < 0 || o.RetryDelay < 0 {
		return "", errors.New("invalid job")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return "", errors.New("engine closed")
	}
	k := key{s, o.Key}
	if o.Key != "" && e.keys[k] != "" {
		return e.keys[k], nil
	}
	j := &job{Snapshot: Snapshot{ID: id(), Scope: s}, opts: o, step: fn, changed: make(chan struct{})}
	if o.Timeout > 0 {
		j.ctx, j.cancel = context.WithTimeout(context.Background(), o.Timeout)
	} else {
		j.ctx, j.cancel = context.WithCancel(context.Background())
	}
	e.jobs[j.ID] = j
	if o.Key != "" {
		e.keys[k] = j.ID
	}
	context.AfterFunc(j.ctx, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if !j.Status.Terminal() {
			j.change(Timeout)
		}
	})
	e.enqueue(j)
	return j.ID, nil
}

type idKey struct{}

func ID(ctx context.Context) string { v, _ := ctx.Value(idKey{}).(string); return v }

type reportKey struct{}

func Report(ctx context.Context, text string) error {
	f, ok := ctx.Value(reportKey{}).(func(string) error)
	if !ok {
		return errors.New("no running task")
	}
	return f(text)
}

func run(ctx context.Context, fn Step, in Input) (out Outcome, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("task panic: %v", r)
		}
	}()
	return fn(ctx, in)
}

func (e *Engine) worker() {
	defer e.workers.Done()
	for {
		e.mu.Lock()
		for len(e.queue) == 0 && !e.closed {
			e.ready.Wait()
		}
		if e.closed {
			e.mu.Unlock()
			return
		}
		j := e.queue[0]
		e.queue[0] = nil
		e.queue = e.queue[1:]
		if j.Status != Pending || j.ctx.Err() != nil {
			e.mu.Unlock()
			continue
		}
		j.change(Running)
		fn, in := j.step, j.input
		ctx := context.WithValue(context.WithValue(j.ctx, idKey{}, j.ID), reportKey{}, func(text string) error {
			e.mu.Lock()
			defer e.mu.Unlock()
			if j.Status != Running {
				return errors.New("task inactive")
			}
			j.Progress = text
			j.change(Running)
			return nil
		})
		e.mu.Unlock()
		out, err := run(ctx, fn, in)
		e.mu.Lock()
		if j.Status == Running {
			switch {
			case j.ctx.Err() != nil:
				j.change(Timeout)
			case err != nil && j.Retries < j.opts.MaxRetries:
				j.Retries++
				e.delay(j, j.opts.RetryDelay)
			case err != nil:
				j.Error = err.Error()
				j.change(Failed)
			case out.Question != "":
				approver := out.ApproverID
				if approver == "" {
					approver = j.Scope.OwnerID
				}
				j.input = Input{}
				j.Request = interaction.Request{ID: id(), ApproverID: approver, Question: out.Question}
				j.change(Awaiting)
			case out.Delay > 0:
				j.input = Input{}
				e.delay(j, out.Delay)
			default:
				j.Result = out.Result
				j.change(Completed)
			}
		}
		e.mu.Unlock()
	}
}

func (e *Engine) delay(j *job, d time.Duration) {
	j.change(Waiting)
	j.timer = time.AfterFunc(d, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if j.Status == Waiting && j.ctx.Err() == nil {
			e.enqueue(j)
		}
	})
}

var ErrUnknown = errors.New("unknown task or access denied")

func (e *Engine) Respond(actor, taskID, requestID, answer string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	j := e.jobs[taskID]
	if j == nil || j.Status != Awaiting || j.ctx.Err() != nil || j.Request.ID != requestID || j.Request.ApproverID != actor {
		return ErrUnknown
	}
	j.input = Input{requestID, answer}
	j.Request = interaction.Request{}
	e.enqueue(j)
	return nil
}

func (e *Engine) Cancel(owner, id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	j := e.jobs[id]
	if j == nil || j.Scope.OwnerID != owner {
		return ErrUnknown
	}
	if !j.Status.Terminal() {
		j.change(Cancelled)
	}
	return nil
}

func (e *Engine) Get(owner, id string) (Snapshot, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	j := e.jobs[id]
	if j == nil || j.Scope.OwnerID != owner {
		return Snapshot{}, ErrUnknown
	}
	return j.Snapshot, nil
}

func (e *Engine) Events(owner, id string) ([]event.Event, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	j := e.jobs[id]
	if j == nil || j.Scope.OwnerID != owner {
		return nil, ErrUnknown
	}
	return append([]event.Event(nil), j.events...), nil
}

// Wait returns on termination or when human input is required.
func (e *Engine) Wait(ctx context.Context, owner, id string) (Snapshot, error) {
	for {
		e.mu.Lock()
		j := e.jobs[id]
		if j == nil || j.Scope.OwnerID != owner {
			e.mu.Unlock()
			return Snapshot{}, ErrUnknown
		}
		s, ch := j.Snapshot, j.changed
		e.mu.Unlock()
		if s.Status.Terminal() || s.Status == Awaiting {
			return s, nil
		}
		select {
		case <-ctx.Done():
			return Snapshot{}, ctx.Err()
		case <-ch:
		}
	}
}

func (e *Engine) Close() {
	e.mu.Lock()
	e.closed = true
	for _, j := range e.jobs {
		if !j.Status.Terminal() {
			j.change(Cancelled)
		}
	}
	e.ready.Broadcast()
	e.mu.Unlock()
	e.workers.Wait()
}
