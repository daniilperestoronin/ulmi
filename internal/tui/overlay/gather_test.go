package overlay

import "testing"

func TestEditorFrom_SkipsWhileStreaming(t *testing.T) {
	t.Parallel()
	out := EditorFrom(true, "seed", 80, 24)
	if out.Editor != nil {
		t.Fatal("streaming must not open the editor")
	}
}

func TestMCPFrom_UnconfiguredNotice(t *testing.T) {
	t.Parallel()
	out := MCPFrom(nil, nil, false, 80, 24)
	if out.Notice == "" || out.MCP != nil {
		t.Fatalf("out=%+v", out)
	}
}

func TestModelsFrom_NilRegistry(t *testing.T) {
	t.Parallel()
	out := ModelsFrom(nil, "m", 80, 24)
	if out.Models == nil {
		t.Fatal("nil registry still opens an empty picker")
	}
}

func TestRetryErr_Relayout(t *testing.T) {
	t.Parallel()
	out := RetryErr("boom", 80)
	if out.Retry == nil || !out.Relayout {
		t.Fatalf("out=%+v", out)
	}
}

func TestSkillBlock_Nil(t *testing.T) {
	t.Parallel()
	if SkillBlock(nil) != "" {
		t.Fatal("nil catalog must be empty")
	}
}

func TestGatherComposer_PlainText(t *testing.T) {
	t.Parallel()
	in := GatherComposer(ComposerGatherInput{Value: "hello"})
	if in.Value != "hello" || len(in.Slash) != 0 || len(in.At) != 0 {
		t.Fatalf("in=%+v", in)
	}
}

func TestMCPFromManager_Nil(t *testing.T) {
	t.Parallel()
	out := MCPFromManager(nil, 80, 24)
	if out.Notice == "" || out.MCP != nil {
		t.Fatalf("out=%+v", out)
	}
}

func TestGatherComposerMgr_NilMgr(t *testing.T) {
	t.Parallel()
	in := GatherComposerMgr(ComposerGatherInput{Value: "hello"}, nil)
	if in.Value != "hello" {
		t.Fatalf("in=%+v", in)
	}
}
