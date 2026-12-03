package task

import (
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
)

// BatchSpec describes a fan-out of child tasks from a template and rows.
type BatchSpec struct {
	// Template is the prompt template with {column} or {{column}} placeholders.
	Template string `json:"template"`
	// CSV is optional CSV text with a header row (used when Items is empty).
	CSV string `json:"csv,omitempty"`
	// Items are explicit row maps (column → value). Takes precedence over CSV.
	Items []map[string]string `json:"items,omitempty"`
}

// ExpandBatch turns a BatchSpec into child Requests using base as defaults.
func ExpandBatch(base Request, batch BatchSpec) ([]Request, error) {
	template := strings.TrimSpace(batch.Template)
	if template == "" {
		template = strings.TrimSpace(base.Prompt)
	}
	if template == "" {
		return nil, fmt.Errorf("task: batch template is required")
	}
	rows, err := batchRows(batch)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("task: batch has no items")
	}
	out := make([]Request, 0, len(rows))
	for i, row := range rows {
		prompt := renderBatchTemplate(template, row)
		desc := batchRowDescription(base.Description, row, i)
		child := Request{
			Prompt:      prompt,
			Description: desc,
			Agent:       base.Agent,
			Model:       base.Model,
			Background:  true,
			Worktree:    base.Worktree,
			Grade:       base.Grade,
			Context:     base.Context,
		}
		out = append(out, child)
	}
	return out, nil
}

func batchRows(batch BatchSpec) ([]map[string]string, error) {
	if len(batch.Items) > 0 {
		rows := make([]map[string]string, 0, len(batch.Items))
		for _, item := range batch.Items {
			if len(item) == 0 {
				continue
			}
			row := make(map[string]string, len(item))
			for k, v := range item {
				row[strings.TrimSpace(k)] = v
			}
			rows = append(rows, row)
		}
		return rows, nil
	}
	return ParseBatchCSV(batch.CSV)
}

// ParseBatchCSV parses CSV text with a header row into column maps.
func ParseBatchCSV(raw string) ([]map[string]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	r := csv.NewReader(strings.NewReader(raw))
	r.TrimLeadingSpace = true
	records, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("task: parse batch csv: %w", err)
	}
	if len(records) < 2 {
		return nil, fmt.Errorf("task: batch csv needs a header and at least one data row")
	}
	headers := make([]string, len(records[0]))
	for i, h := range records[0] {
		headers[i] = strings.TrimSpace(h)
		if headers[i] == "" {
			return nil, fmt.Errorf("task: batch csv header column %d is empty", i+1)
		}
	}
	var rows []map[string]string
	for ri, rec := range records[1:] {
		if isCSVRowEmpty(rec) {
			continue
		}
		row := make(map[string]string, len(headers))
		for i, h := range headers {
			val := ""
			if i < len(rec) {
				val = rec[i]
			}
			row[h] = val
			// Also expose 1-based column index aliases: {1}, {2}, …
			row[strconv.Itoa(i+1)] = val
		}
		row["index"] = strconv.Itoa(ri + 1)
		rows = append(rows, row)
	}
	return rows, nil
}

func isCSVRowEmpty(rec []string) bool {
	for _, c := range rec {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func renderBatchTemplate(template string, row map[string]string) string {
	out := template
	for k, v := range row {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
		out = strings.ReplaceAll(out, "{"+k+"}", v)
	}
	return out
}

func batchRowDescription(base string, row map[string]string, index int) string {
	if label := firstBatchLabel(row); label != "" {
		if base != "" {
			return base + ": " + label
		}
		return label
	}
	if base != "" {
		return fmt.Sprintf("%s #%d", base, index+1)
	}
	return fmt.Sprintf("batch #%d", index+1)
}

func firstBatchLabel(row map[string]string) string {
	for _, key := range []string{"file", "path", "name", "id", "item"} {
		if v := strings.TrimSpace(row[key]); v != "" {
			return v
		}
	}
	for _, v := range row {
		if strings.TrimSpace(v) != "" && v != row["index"] {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
