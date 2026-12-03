package thinkparse_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm/thinkparse"
)

const (
	thinkOpen  = "<" + "think" + ">"
	thinkClose = "<" + "/think" + ">"
)

func TestStrip_RemovesThinkBlocks(t *testing.T) {
	t.Parallel()
	t.Helper()
	in := "before\n" + thinkOpen + "\nreason\n" + thinkClose + "\nafter"
	got := thinkparse.Strip(in)
	want := "before\n\nafter"
	if got != want {
		t.Errorf("Strip: want %q, got %q", want, got)
	}
}

func TestSplitter_Push_SingleChunk(t *testing.T) {
	t.Parallel()
	t.Helper()
	var s thinkparse.Splitter
	thinking, text := s.Push(thinkOpen + "\nstep 1\n" + thinkClose + "Answer")
	if thinking != "\nstep 1\n" {
		t.Errorf("thinking: want %q, got %q", "\nstep 1\n", thinking)
	}
	if text != "Answer" {
		t.Errorf("text: want Answer, got %q", text)
	}
}

func TestSplitter_Push_SplitAcrossChunks(t *testing.T) {
	t.Parallel()
	t.Helper()
	var s thinkparse.Splitter
	chunk1 := "prefix " + thinkOpen + "\nrea"
	chunk2 := "son\n" + thinkClose + "suffix"

	th1, tx1 := s.Push(chunk1)
	if th1 != "\nrea" || tx1 != "prefix " {
		t.Fatalf("chunk1: thinking=%q text=%q", th1, tx1)
	}

	th2, tx2 := s.Push(chunk2)
	if th2 != "son\n" {
		t.Errorf("chunk2 thinking: want %q, got %q", "son\n", th2)
	}
	if tx2 != "suffix" {
		t.Errorf("chunk2 text: want suffix, got %q", tx2)
	}
}

func TestSplitter_Push_PartialTagAtBoundary(t *testing.T) {
	t.Parallel()
	t.Helper()
	var s thinkparse.Splitter
	th1, tx1 := s.Push("hello <thi")
	if th1 != "" || tx1 != "hello " {
		t.Fatalf("partial open: thinking=%q text=%q", th1, tx1)
	}
	th2, tx2 := s.Push("nk>hidden" + thinkClose + "visible")
	if th2 != "hidden" {
		t.Errorf("partial open cont thinking: got %q", th2)
	}
	if tx2 != "visible" {
		t.Errorf("partial open cont text: got %q", tx2)
	}
}

func TestSplitter_Push_NoTags(t *testing.T) {
	t.Parallel()
	t.Helper()
	var s thinkparse.Splitter
	th, tx := s.Push("plain text")
	if th != "" || tx != "plain text" {
		t.Errorf("no tags: thinking=%q text=%q", th, tx)
	}
}

func TestSplitter_Reset(t *testing.T) {
	t.Parallel()
	t.Helper()
	var s thinkparse.Splitter
	_, _ = s.Push(thinkOpen + "\npartial")
	s.Reset()
	th, tx := s.Push("visible")
	if th != "" || tx != "visible" {
		t.Errorf("after reset: thinking=%q text=%q", th, tx)
	}
}

func TestStrip_UnclosedTag(t *testing.T) {
	t.Parallel()
	t.Helper()
	got := thinkparse.Strip("start " + thinkOpen + "\nrest")
	if !strings.HasPrefix(got, "start ") {
		t.Errorf("unclosed: got %q", got)
	}
}
