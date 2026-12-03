package taskmgr_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

type stubRunner struct {
	result string
	err    error
	delay  time.Duration
}

func (s *stubRunner) Run(ctx context.Context, req taskmgr.RunRequest) (string, error) {
	if s.delay > 0 {
		select {
		case <-time.After(s.delay):
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	if s.err != nil {
		return "", s.err
	}
	if s.result != "" {
		return s.result, nil
	}
	return "ok:" + req.Agent, nil
}

func TestManager_Enqueue_Foreground(t *testing.T) {
	mgr := taskmgr.New(&stubRunner{result: "done"})
	job, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Description: "test",
		Agent:       "explore",
		Prompt:      "look around",
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if job.Status != taskmgr.StatusDone {
		t.Errorf("status = %q, want done", job.Status)
	}
	if job.Result != "done" {
		t.Errorf("result = %q, want done", job.Result)
	}
}

func TestManager_Enqueue_Background(t *testing.T) {
	mgr := taskmgr.New(&stubRunner{result: "async", delay: 20 * time.Millisecond})
	job, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent:      "explore",
		Prompt:     "async task",
		Background: true,
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if !job.Background {
		t.Fatal("expected background job")
	}
	got, ok := mgr.Get(job.ID)
	if !ok {
		t.Fatal("job not found")
	}
	switch got.Status {
	case taskmgr.StatusPending, taskmgr.StatusRunning, taskmgr.StatusDone:
	default:
		t.Errorf("initial status = %q, want pending, running, or done", got.Status)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, ok := mgr.Get(job.ID)
		if ok && got.Status == taskmgr.StatusDone {
			if got.Result != "async" {
				t.Errorf("result = %q, want async", got.Result)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("background job did not complete in time")
}

func TestManager_Enqueue_BackgroundSurvivesParentCancel(t *testing.T) {
	mgr := taskmgr.New(&stubRunner{result: "survived", delay: 80 * time.Millisecond})
	parent, cancel := context.WithCancel(context.Background())
	job, err := mgr.Enqueue(parent, taskmgr.RunRequest{
		Agent:      "explore",
		Prompt:     "find-tests",
		Background: true,
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	// Simulate TUI finishing the spawning tool call / stream.
	cancel()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, ok := mgr.Get(job.ID)
		if !ok {
			t.Fatal("job disappeared")
		}
		switch got.Status {
		case taskmgr.StatusDone:
			if got.Result != "survived" {
				t.Errorf("result = %q, want survived", got.Result)
			}
			return
		case taskmgr.StatusFailed, taskmgr.StatusCancelled:
			t.Fatalf("background job aborted after parent cancel: status=%s err=%q", got.Status, got.Error)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("background job did not complete in time")
}

func TestManager_Enqueue_ForegroundHonorsArgCancel(t *testing.T) {
	mgr := taskmgr.New(&stubRunner{delay: 5 * time.Second})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := mgr.Enqueue(ctx, taskmgr.RunRequest{
			Agent:  "explore",
			Prompt: "long",
		})
		done <- err
	}()
	time.Sleep(30 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("foreground Enqueue: want error after arg cancel")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("foreground Enqueue did not return after arg cancel")
	}
}

func TestManager_Enqueue_RunnerError(t *testing.T) {
	boom := errors.New("runner failed")
	mgr := taskmgr.New(&stubRunner{err: boom})
	_, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "fail",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "runner failed") {
		t.Errorf("error = %v", err)
	}
}

func TestManager_Cancel(t *testing.T) {
	mgr := taskmgr.New(&stubRunner{delay: 5 * time.Second})
	job, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent:      "explore",
		Prompt:     "long",
		Background: true,
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	waitStatus(t, mgr, job.ID, taskmgr.StatusRunning, 2*time.Second)
	if !mgr.Abort(context.Background(), job.ID) {
		t.Fatal("Abort returned false")
	}
	deadline := time.Now().Add(2 * time.Second)
	var got taskmgr.Job
	for time.Now().Before(deadline) {
		var ok bool
		got, ok = mgr.Get(job.ID)
		if !ok {
			t.Fatal("job not found")
		}
		if got.Status == taskmgr.StatusCancelled || got.Status == taskmgr.StatusFailed {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Errorf("status = %q, want cancelled or failed after abort", got.Status)
}

func waitStatus(t *testing.T, mgr *taskmgr.Manager, id string, want taskmgr.Status, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		got, ok := mgr.Get(id)
		if ok && got.Status == want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("job %s never reached %s", id, want)
}

func TestManager_Cancel_Foreground(t *testing.T) {
	mgr := taskmgr.New(&stubRunner{delay: 5 * time.Second})
	type result struct {
		job *taskmgr.Job
		err error
	}
	done := make(chan result, 1)
	go func() {
		job, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
			Agent:  "explore",
			Prompt: "long-fg",
		})
		done <- result{job: job, err: err}
	}()

	deadline := time.Now().Add(2 * time.Second)
	var runningID string
	for time.Now().Before(deadline) {
		for _, j := range mgr.List() {
			if j.Status == taskmgr.StatusRunning {
				runningID = j.ID
				break
			}
		}
		if runningID != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if runningID == "" {
		t.Fatal("foreground job never started")
	}
	if !mgr.Abort(context.Background(), runningID) {
		t.Fatal("Cancel returned false for foreground job")
	}
	res := <-done
	if res.err == nil {
		t.Fatal("expected cancel error for foreground job")
	}
	got, ok := mgr.Get(runningID)
	if !ok {
		t.Fatal("job not found")
	}
	if got.Status != taskmgr.StatusCancelled {
		t.Errorf("status = %q, want cancelled", got.Status)
	}
}

func TestManager_Enqueue_NilContext(t *testing.T) {
	mgr := taskmgr.New(&stubRunner{result: "ok"})
	//nolint:staticcheck // intentionally testing nil context
	_, err := mgr.Enqueue(nil, taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "p",
	})
	if !errors.Is(err, taskmgr.ErrNilContext) {
		t.Fatalf("Enqueue nil ctx: %v, want ErrNilContext", err)
	}
}

func TestManager_Enqueue_LiveCtxNotReplacedByAttrs(t *testing.T) {
	mgr := taskmgr.New(&stubRunner{result: "ok"})
	mgr.SetLogAttrs(slog.String(logger.AttrSessionID, "s"))

	job, err := mgr.Enqueue(t.Context(), taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "p",
	})
	if err != nil {
		t.Fatalf("live ctx must not be replaced by log attrs: %v", err)
	}
	if job == nil || job.Status != taskmgr.StatusDone {
		t.Fatalf("job = %+v", job)
	}
}

func TestManager_Abort_LiveCtx(t *testing.T) {
	mgr := taskmgr.New(&stubRunner{delay: 5 * time.Second})

	job, err := mgr.Enqueue(t.Context(), taskmgr.RunRequest{
		Agent:      "explore",
		Prompt:     "long",
		Background: true,
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if !mgr.Abort(t.Context(), job.ID) {
		t.Fatal("Abort with live ctx returned false")
	}
	got, ok := mgr.Get(job.ID)
	if !ok {
		t.Fatal("job not found")
	}
	if got.Status != taskmgr.StatusCancelled {
		t.Fatalf("status = %q, want cancelled", got.Status)
	}
}

func TestManager_SetLogAttrs_ReachPersist(t *testing.T) {
	store := &attrRecordingStore{}
	mgr := taskmgr.New(&stubRunner{result: "ok"})
	mgr.SetSubtaskStore(store)
	mgr.SetLogAttrs(
		slog.String(logger.AttrSessionID, "sess-attrs"),
		slog.String(logger.AttrModel, "model-attrs"),
	)
	if _, err := mgr.Enqueue(t.Context(), taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "p",
	}); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if store.ctx == nil {
		t.Fatal("SaveSubtask was not called")
	}
	got := map[string]string{}
	for _, a := range logger.Attrs(store.ctx) {
		got[a.Key] = a.Value.String()
	}
	if got[logger.AttrSessionID] != "sess-attrs" {
		t.Errorf("session_id = %q", got[logger.AttrSessionID])
	}
	if got[logger.AttrModel] != "model-attrs" {
		t.Errorf("model = %q", got[logger.AttrModel])
	}
}

type attrRecordingStore struct {
	ctx context.Context
}

func (s *attrRecordingStore) SaveSubtask(ctx context.Context, _ *session.Subtask) error {
	s.ctx = ctx
	return nil
}
func (s *attrRecordingStore) LoadSubtask(context.Context, string) (*session.Subtask, error) {
	return nil, session.ErrNotFound
}
func (s *attrRecordingStore) ListSubtasks(context.Context, string) ([]*session.Subtask, error) {
	return nil, nil
}
func (s *attrRecordingStore) ListAllSubtasks(context.Context) ([]*session.Subtask, error) {
	return nil, nil
}

func TestManager_Enqueue_PassesDepth(t *testing.T) {
	var gotDepth int
	runner := &captureDepthRunner{onRun: func(req taskmgr.RunRequest) {
		gotDepth = req.Depth
	}}
	mgr := taskmgr.New(runner)
	if _, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "p",
		Depth:  2,
	}); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if gotDepth != 2 {
		t.Errorf("Depth = %d, want 2", gotDepth)
	}
}

type captureDepthRunner struct {
	onRun func(taskmgr.RunRequest)
}

func (c *captureDepthRunner) Run(_ context.Context, req taskmgr.RunRequest) (string, error) {
	if c.onRun != nil {
		c.onRun(req)
	}
	return "ok", nil
}

func TestManager_List_PreservesOrder(t *testing.T) {
	mgr := taskmgr.New(&stubRunner{result: "x"})
	for _, agent := range []string{"a", "b", "c"} {
		if _, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
			Agent:  agent,
			Prompt: "p",
		}); err != nil {
			t.Fatalf("Enqueue %s: %v", agent, err)
		}
	}
	jobs := mgr.List()
	if len(jobs) != 3 {
		t.Fatalf("len = %d, want 3", len(jobs))
	}
	if jobs[0].Agent != "a" || jobs[2].Agent != "c" {
		t.Errorf("order = %v %v %v", jobs[0].Agent, jobs[1].Agent, jobs[2].Agent)
	}
}

func TestManager_Events(t *testing.T) {
	mgr := taskmgr.New(&stubRunner{result: "ev"})
	events := mgr.Events()

	_, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "emit",
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	select {
	case ev := <-events:
		if ev.Kind == "started" {
			ev = drainUntil(events, "completed", time.Second)
		}
		if ev.Kind != "completed" {
			t.Errorf("kind = %q, want completed", ev.Kind)
		}
	case <-time.After(time.Second):
		t.Fatal("no event received")
	}
}

func drainUntil(events <-chan taskmgr.Event, want string, timeout time.Duration) taskmgr.Event {
	deadline := time.After(timeout)
	for {
		select {
		case ev := <-events:
			if ev.Kind == want {
				return ev
			}
		case <-deadline:
			return taskmgr.Event{Kind: "timeout"}
		}
	}
}

type stubSubtaskStore struct {
	items []*session.Subtask
}

func (s *stubSubtaskStore) SaveSubtask(_ context.Context, st *session.Subtask) error {
	for i, item := range s.items {
		if item.ID == st.ID {
			s.items[i] = st
			return nil
		}
	}
	s.items = append(s.items, st)
	return nil
}

func (s *stubSubtaskStore) LoadSubtask(_ context.Context, id string) (*session.Subtask, error) {
	for _, item := range s.items {
		if item.ID == id {
			return item, nil
		}
	}
	return nil, session.ErrNotFound
}

func (s *stubSubtaskStore) ListSubtasks(_ context.Context, parentID string) ([]*session.Subtask, error) {
	var out []*session.Subtask
	for _, item := range s.items {
		if item.ParentID == parentID || item.ParentID == "" {
			out = append(out, item)
		}
	}
	return out, nil
}

func (s *stubSubtaskStore) ListAllSubtasks(_ context.Context) ([]*session.Subtask, error) {
	out := make([]*session.Subtask, len(s.items))
	copy(out, s.items)
	return out, nil
}

func TestManager_Enqueue_UsesParentSession(t *testing.T) {
	mgr := taskmgr.New(&stubRunner{result: "ok"})
	mgr.SetParentSession("parent-1")

	_, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "p",
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	jobs := mgr.List()
	if len(jobs) != 1 || jobs[0].ParentID != "parent-1" {
		t.Fatalf("jobs = %+v", jobs)
	}
}

func TestManager_SyncSession_LoadsPersisted(t *testing.T) {
	store := &stubSubtaskStore{items: []*session.Subtask{{
		ID: "job-1", Agent: "explore", Description: "bg-test",
		Status: string(taskmgr.StatusDone), ParentID: "sess-1", Result: "ok",
	}}}
	mgr := taskmgr.New(&stubRunner{result: "x"})
	mgr.SetSubtaskStore(store)

	if err := mgr.SyncSession(context.Background(), "sess-1"); err != nil {
		t.Fatalf("SyncSession: %v", err)
	}
	jobs := mgr.List()
	if len(jobs) != 1 {
		t.Fatalf("len = %d, want 1", len(jobs))
	}
	if jobs[0].Agent != "explore" || jobs[0].Result != "ok" {
		t.Errorf("job = %+v", jobs[0])
	}
}

func TestManager_SyncSession_InterruptsStaleRunning(t *testing.T) {
	store := &stubSubtaskStore{items: []*session.Subtask{{
		ID: "job-2", Agent: "explore", Status: string(taskmgr.StatusRunning), ParentID: "sess-1",
	}}}
	mgr := taskmgr.New(&stubRunner{})
	mgr.SetSubtaskStore(store)
	if err := mgr.SyncSession(context.Background(), "sess-1"); err != nil {
		t.Fatalf("SyncSession: %v", err)
	}
	jobs := mgr.List()
	if jobs[0].Status != taskmgr.StatusCancelled {
		t.Errorf("status = %q, want cancelled", jobs[0].Status)
	}
}

func TestManager_SyncSession_LoadsOrphanSubtasks(t *testing.T) {
	store := &stubSubtaskStore{items: []*session.Subtask{{
		ID: "job-3", Agent: "explore", Description: "bg-test",
		Status: string(taskmgr.StatusFailed), Error: "context canceled", ParentID: "",
	}}}
	mgr := taskmgr.New(&stubRunner{})
	mgr.SetSubtaskStore(store)
	if err := mgr.SyncSession(context.Background(), "sess-1"); err != nil {
		t.Fatalf("SyncSession: %v", err)
	}
	jobs := mgr.List()
	if len(jobs) != 1 {
		t.Fatalf("len = %d, want 1", len(jobs))
	}
	if jobs[0].Status != taskmgr.StatusFailed {
		t.Errorf("status = %q, want failed", jobs[0].Status)
	}
	if jobs[0].ParentID != "sess-1" {
		t.Errorf("parent_id = %q, want sess-1", jobs[0].ParentID)
	}
}

func TestManager_SyncSession_StaleRunningWithErrorIsFailed(t *testing.T) {
	store := &stubSubtaskStore{items: []*session.Subtask{{
		ID: "job-4", Agent: "explore", Status: string(taskmgr.StatusRunning),
		Error: "context canceled", ParentID: "sess-1",
	}}}
	mgr := taskmgr.New(&stubRunner{})
	mgr.SetSubtaskStore(store)
	if err := mgr.SyncSession(context.Background(), "sess-1"); err != nil {
		t.Fatalf("SyncSession: %v", err)
	}
	jobs := mgr.List()
	if jobs[0].Status != taskmgr.StatusFailed {
		t.Errorf("status = %q, want failed", jobs[0].Status)
	}
}

type recordingSubtaskStore struct {
	saves []*session.Subtask
}

func (s *recordingSubtaskStore) SaveSubtask(ctx context.Context, st *session.Subtask) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	cp := *st
	s.saves = append(s.saves, &cp)
	return nil
}

func (s *recordingSubtaskStore) LoadSubtask(_ context.Context, _ string) (*session.Subtask, error) {
	return nil, session.ErrNotFound
}

func (s *recordingSubtaskStore) ListSubtasks(_ context.Context, _ string) ([]*session.Subtask, error) {
	return nil, nil
}

func (s *recordingSubtaskStore) ListAllSubtasks(_ context.Context) ([]*session.Subtask, error) {
	return nil, nil
}

func TestManager_Persist_IgnoresCanceledContext(t *testing.T) {
	store := &recordingSubtaskStore{}
	mgr := taskmgr.New(&stubRunner{result: "done"})
	mgr.SetSubtaskStore(store)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := mgr.Enqueue(ctx, taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "persist me",
	}); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	if len(store.saves) == 0 {
		t.Fatal("expected persisted saves")
	}
	last := store.saves[len(store.saves)-1]
	if last.Status != string(taskmgr.StatusDone) {
		t.Errorf("last status = %q, want done", last.Status)
	}
}

func TestManager_Persist_WithoutCancelKeepsLogAttrs(t *testing.T) {
	store := &attrRecordingStore{}
	mgr := taskmgr.New(&stubRunner{result: "done"})
	mgr.SetSubtaskStore(store)
	mgr.SetLogAttrs(slog.String(logger.AttrSessionID, "persist-sess"))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := mgr.Enqueue(ctx, taskmgr.RunRequest{Agent: "explore", Prompt: "p"}); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if store.ctx == nil {
		t.Fatal("SaveSubtask was not called")
	}
	if err := store.ctx.Err(); err != nil {
		t.Fatalf("persist ctx should be WithoutCancel of the argument: %v", err)
	}
	got := logger.Attrs(store.ctx)
	found := false
	for _, a := range got {
		if a.Key == logger.AttrSessionID && a.Value.String() == "persist-sess" {
			found = true
		}
	}
	if !found {
		t.Fatalf("persist ctx missing session_id attr: %v", got)
	}
}

type steerAwareRunner struct {
	started chan struct{}
}

func (s *steerAwareRunner) Run(ctx context.Context, req taskmgr.RunRequest) (string, error) {
	if s.started != nil {
		close(s.started)
	}
	steerCh := taskmgr.SteerChannelFromContext(ctx)
	select {
	case msg, ok := <-steerCh:
		if ok {
			return "steered:" + msg, nil
		}
		return req.Prompt, nil
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(2 * time.Second):
		return "done", nil
	}
}

func TestManager_Steer_RunningJob(t *testing.T) {
	runner := &steerAwareRunner{started: make(chan struct{})}
	mgr := taskmgr.New(runner)

	job, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent:      "explore",
		Prompt:     "initial",
		Background: true,
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	select {
	case <-runner.started:
	case <-time.After(time.Second):
		t.Fatal("runner did not start")
	}

	if err := mgr.Steer(context.Background(), job.ID, "follow up"); err != nil {
		t.Fatalf("Steer: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, ok := mgr.Get(job.ID)
		if ok && got.Status == taskmgr.StatusDone && got.Result == "steered:follow up" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	got, _ := mgr.Get(job.ID)
	t.Fatalf("job = %+v", got)
}

func TestManager_LiveTranscriptEvents(t *testing.T) {
	runner := &transcriptRunner{}
	mgr := taskmgr.New(runner)
	events := mgr.Events()

	_, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "go",
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	var sawLive bool
	deadline := time.After(2 * time.Second)
	for !sawLive {
		select {
		case ev := <-events:
			if ev.Kind == "live" && ev.Entry.Text == "bash" {
				sawLive = true
			}
		case <-deadline:
			t.Fatal("no live event received")
		}
	}
}

type transcriptRunner struct{}

func (transcriptRunner) Run(ctx context.Context, _ taskmgr.RunRequest) (string, error) {
	taskmgr.ReportTranscript(ctx, taskmgr.EntryToolInvoke, "bash")
	return "ok", nil
}

func TestManager_SyncSession_ListDoesNotBlockOnStoreIO(t *testing.T) {
	listed := make(chan struct{})
	release := make(chan struct{})
	store := &blockingSubtaskStore{
		listed:  listed,
		release: release,
		items: []*session.Subtask{{
			ID: "job-io", Agent: "explore", Status: string(taskmgr.StatusDone), ParentID: "sess-1",
		}},
	}
	mgr := taskmgr.New(&stubRunner{})
	mgr.SetSubtaskStore(store)

	done := make(chan error, 1)
	go func() {
		done <- mgr.SyncSession(t.Context(), "sess-1")
	}()

	select {
	case <-listed:
	case <-time.After(2 * time.Second):
		t.Fatal("ListSubtasks did not start")
	}

	got := make(chan []taskmgr.Job, 1)
	go func() { got <- mgr.List() }()
	select {
	case <-got:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("List blocked while SyncSession held the mutex over store I/O")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("SyncSession: %v", err)
	}
}

type blockingSubtaskStore struct {
	listed  chan struct{}
	release chan struct{}
	items   []*session.Subtask
}

func (s *blockingSubtaskStore) SaveSubtask(_ context.Context, _ *session.Subtask) error {
	return nil
}

func (s *blockingSubtaskStore) LoadSubtask(_ context.Context, _ string) (*session.Subtask, error) {
	return nil, session.ErrNotFound
}

func (s *blockingSubtaskStore) ListSubtasks(_ context.Context, _ string) ([]*session.Subtask, error) {
	close(s.listed)
	<-s.release
	return s.items, nil
}

func (s *blockingSubtaskStore) ListAllSubtasks(_ context.Context) ([]*session.Subtask, error) {
	return s.items, nil
}
