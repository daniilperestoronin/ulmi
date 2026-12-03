package taskmgr

import (
	"context"
	"errors"
	"testing"
)

func TestFinalizeJobAfterRun(t *testing.T) {
	t.Parallel()

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	tests := []struct {
		name   string
		status Status
		ctx    context.Context
		err    error
		want   Status
		kind   string
	}{
		{
			name:   "already cancelled stays cancelled",
			status: StatusCancelled,
			ctx:    t.Context(),
			err:    context.Canceled,
			want:   StatusCancelled,
			kind:   "",
		},
		{
			name:   "ctx cancel is cancelled not failed",
			status: StatusRunning,
			ctx:    canceled,
			err:    context.Canceled,
			want:   StatusCancelled,
			kind:   "cancelled",
		},
		{
			name:   "runner error is failed",
			status: StatusRunning,
			ctx:    t.Context(),
			err:    errors.New("boom"),
			want:   StatusFailed,
			kind:   "failed",
		},
		{
			name:   "success is done",
			status: StatusRunning,
			ctx:    t.Context(),
			err:    nil,
			want:   StatusDone,
			kind:   "completed",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			j := &Job{Status: tc.status}
			kind, _ := finalizeJobAfterRun(tc.ctx, j, "ok", tc.err)
			if j.Status != tc.want {
				t.Fatalf("status = %q, want %q", j.Status, tc.want)
			}
			if kind != tc.kind {
				t.Fatalf("kind = %q, want %q", kind, tc.kind)
			}
		})
	}
}
