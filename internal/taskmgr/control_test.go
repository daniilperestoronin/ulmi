package taskmgr_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

func TestCanControlJob_Parentage(t *testing.T) {
	t.Parallel()
	jobs := []taskmgr.Job{
		{ID: "root"},
		{ID: "child", ParentJobID: "root"},
		{ID: "other"},
	}
	cases := []struct {
		caller, target string
		want           bool
	}{
		{"", "child", true},
		{"root", "child", true},
		{"root", "root", true},
		{"child", "root", false},
		{"other", "child", false},
	}
	for _, tc := range cases {
		if got := taskmgr.CanControlJob(jobs, tc.caller, tc.target); got != tc.want {
			t.Errorf("CanControlJob(%q,%q)=%v want %v", tc.caller, tc.target, got, tc.want)
		}
	}
}

func TestFormatCancelFrame(t *testing.T) {
	t.Parallel()
	got := taskmgr.FormatCancelFrame("stop now")
	if !taskmgr.IsCancelFrame(got) {
		t.Fatalf("not a cancel frame: %q", got)
	}
	if !strings.Contains(got, "stop now") || !strings.Contains(got, "wrap-up") {
		t.Fatalf("frame = %q", got)
	}
}

func TestManager_Cancel_GracefulInjectsFrame(t *testing.T) {
	started := make(chan struct{})
	proceed := make(chan struct{})
	runner := &blockingSteerRunner{started: started, proceed: proceed}
	mgr := taskmgr.New(runner)
	mgr.SetCancelGrace(60) // avoid Abort during test

	job, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent: "explore", Prompt: "work", Background: true,
	})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not start")
	}

	if err := mgr.Cancel(context.Background(), job.ID, "enough"); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	close(proceed)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		got, ok := mgr.Get(job.ID)
		if ok && got.Status == taskmgr.StatusDone {
			found := false
			for _, e := range got.Transcript {
				if taskmgr.IsCancelFrame(e.Text) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("transcript missing cancel frame: %+v", got.Transcript)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("job did not complete")
}

// blockingSteerRunner waits until proceed is closed, draining grace cancel first.
type blockingSteerRunner struct {
	started chan struct{}
	proceed chan struct{}
}

func (r *blockingSteerRunner) Run(ctx context.Context, _ taskmgr.RunRequest) (string, error) {
	close(r.started)
	select {
	case <-r.proceed:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if reason, ok := taskmgr.TryGraceCancel(ctx); ok {
		return "wrap-up: " + reason, nil
	}
	return "done", nil
}
