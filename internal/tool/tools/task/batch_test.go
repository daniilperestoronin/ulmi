package task_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool/tools/task"
)

func TestParseBatchCSV_Basic(t *testing.T) {
	t.Parallel()
	rows, err := task.ParseBatchCSV("file,note\na.go,x\nb.go,y\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("len = %d", len(rows))
	}
	if rows[0]["file"] != "a.go" || rows[0]["note"] != "x" {
		t.Fatalf("row0 = %+v", rows[0])
	}
	if rows[1]["1"] != "b.go" {
		t.Fatalf("column alias missing: %+v", rows[1])
	}
}

func TestExpandBatch_TemplatePlaceholders(t *testing.T) {
	t.Parallel()
	got, err := task.ExpandBatch(task.Request{
		Agent:       "explore",
		Description: "scan",
	}, task.BatchSpec{
		Template: "Review {file}: {note}",
		Items: []map[string]string{
			{"file": "a.go", "note": "main"},
			{"file": "b.go", "note": "util"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d", len(got))
	}
	if got[0].Prompt != "Review a.go: main" {
		t.Fatalf("prompt0 = %q", got[0].Prompt)
	}
	if got[0].Agent != "explore" || !got[0].Background {
		t.Fatalf("child0 = %+v", got[0])
	}
	if !strings.Contains(got[0].Description, "a.go") {
		t.Fatalf("desc = %q", got[0].Description)
	}
}

func TestExpandBatch_CSVDoubleBraces(t *testing.T) {
	t.Parallel()
	got, err := task.ExpandBatch(task.Request{Agent: "implementer"}, task.BatchSpec{
		Template: "Fix {{path}}",
		CSV:      "path\ninternal/x.go\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Prompt != "Fix internal/x.go" {
		t.Fatalf("got = %+v", got)
	}
}

func TestExpandBatch_RequiresRows(t *testing.T) {
	t.Parallel()
	_, err := task.ExpandBatch(task.Request{Prompt: "x"}, task.BatchSpec{Template: "hi"})
	if err == nil {
		t.Fatal("expected error")
	}
}
