package taskmgr

import (
	"context"
	"testing"
)

func TestReportProgress_InvokesFunc(t *testing.T) {
	var gotPhase, gotDetail string
	ctx := WithProgress(context.Background(), func(phase, detail string) {
		gotPhase = phase
		gotDetail = detail
	})
	ReportProgress(ctx, "implementing", "round 1/2")
	if gotPhase != "implementing" || gotDetail != "round 1/2" {
		t.Errorf("got %q %q", gotPhase, gotDetail)
	}
}

func TestReportProgress_NilSafe(_ *testing.T) {
	ReportProgress(context.Background(), "x", "y")
}
