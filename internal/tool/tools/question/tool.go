// Package question implements the "question" tool for structured user prompts.
package question

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/permission"
)

//go:embed description.md
var description string

const (
	toolName     = "question"
	maxQuestions = 4
	minOptions   = 2
	maxOptions   = 6

	schema = `{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"questions": {
				"type": "array",
				"description": "One to four questions to ask the user.",
				"minItems": 1,
				"maxItems": 4,
				"items": {
					"type": "object",
					"additionalProperties": false,
					"properties": {
						"header": {
							"type": "string",
							"minLength": 1,
							"description": "Short label shown above the question."
						},
						"question": {
							"type": "string",
							"minLength": 1,
							"description": "The question text."
						},
						"options": {
							"type": "array",
							"description": "Two to six multiple-choice options.",
							"minItems": 2,
							"maxItems": 6,
							"items": {
								"type": "object",
								"additionalProperties": false,
								"properties": {
									"label": {
										"type": "string",
										"minLength": 1,
										"description": "Option label shown to the user."
									},
									"description": {
										"type": "string",
										"description": "Optional longer explanation of the option."
									}
								},
								"required": ["label"]
							}
						},
						"multi_select": {
							"type": "boolean",
							"default": false,
							"description": "Allow selecting multiple options (default false)."
						}
					},
					"required": ["question", "options"]
				}
			}
		},
		"required": ["questions"]
	}`
)

// Bridge is the subset of QuestionBridge used by the tool.
type Bridge interface {
	Ask(ctx context.Context, jobID, agent string, questions []permission.QuestionItem) ([]permission.QuestionAnswer, error)
}

// Tool asks the user structured questions via a bridge.
type Tool struct {
	bridge Bridge
}

// New creates a question Tool. bridge may be nil (Run then errors).
func New(bridge Bridge) *Tool {
	return &Tool{bridge: bridge}
}

// Name returns the tool identifier.
func (t *Tool) Name() string { return toolName }

// Schema returns the JSON schema for the tool arguments.
func (t *Tool) Schema() json.RawMessage { return json.RawMessage(schema) }

// Description returns the tool description shown to the model.
func (t *Tool) Description() string { return description }

type optionParam struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}

// UnmarshalJSON accepts {"label":"..."} or a plain string label.
// Local models often emit options as ["A","B"] instead of objects.
func (o *optionParam) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		o.Label = s
		return nil
	}
	type alias optionParam
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*o = optionParam(a)
	return nil
}

type questionParam struct {
	Header      string        `json:"header"`
	Question    string        `json:"question"`
	Options     []optionParam `json:"options"`
	MultiSelect bool          `json:"multi_select"`
}

type params struct {
	// Questions accepts []questionParam, a single object, or a JSON string of either
	// (models sometimes string-encode nested JSON or omit the array wrapper).
	Questions   json.RawMessage `json:"questions"`
	Header      string          `json:"header"`
	Question    string          `json:"question"`
	Options     []optionParam   `json:"options"`
	MultiSelect bool            `json:"multi_select"`
}

// parseQuestions decodes questions from an array, a single object, or a JSON string.
func parseQuestions(raw json.RawMessage) ([]questionParam, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var items []questionParam
	if err := json.Unmarshal(raw, &items); err == nil {
		return items, nil
	}
	var single questionParam
	if err := json.Unmarshal(raw, &single); err == nil && strings.TrimSpace(single.Question) != "" {
		return []questionParam{single}, nil
	}
	var encoded string
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, fmt.Errorf("questions must be an array of {question, options} objects")
	}
	if err := json.Unmarshal([]byte(encoded), &items); err == nil {
		return items, nil
	}
	if err := json.Unmarshal([]byte(encoded), &single); err == nil && strings.TrimSpace(single.Question) != "" {
		return []questionParam{single}, nil
	}
	return nil, fmt.Errorf("questions string is not a valid JSON array/object of questions")
}

func decodeParams(raw json.RawMessage) ([]questionParam, error) {
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	items, err := parseQuestions(p.Questions)
	if err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	if len(items) == 0 && strings.TrimSpace(p.Question) != "" {
		items = []questionParam{{
			Header:      p.Header,
			Question:    p.Question,
			Options:     p.Options,
			MultiSelect: p.MultiSelect,
		}}
	}
	return items, nil
}

func toItems(qs []questionParam) ([]permission.QuestionItem, error) {
	if len(qs) == 0 {
		return nil, fmt.Errorf("questions is required")
	}
	if len(qs) > maxQuestions {
		return nil, fmt.Errorf("at most %d questions allowed", maxQuestions)
	}
	items := make([]permission.QuestionItem, 0, len(qs))
	for i, q := range qs {
		q.Question = strings.TrimSpace(q.Question)
		if q.Question == "" {
			return nil, fmt.Errorf("questions[%d].question is required", i)
		}
		if len(q.Options) < minOptions || len(q.Options) > maxOptions {
			return nil, fmt.Errorf("questions[%d] needs %d–%d options", i, minOptions, maxOptions)
		}
		opts := make([]permission.QuestionOption, 0, len(q.Options))
		for j, o := range q.Options {
			label := strings.TrimSpace(o.Label)
			if label == "" {
				return nil, fmt.Errorf("questions[%d].options[%d].label is required", i, j)
			}
			opts = append(opts, permission.QuestionOption{
				Label:       label,
				Description: strings.TrimSpace(o.Description),
			})
		}
		items = append(items, permission.QuestionItem{
			Header:      strings.TrimSpace(q.Header),
			Question:    q.Question,
			Options:     opts,
			MultiSelect: q.MultiSelect,
		})
	}
	return items, nil
}

// Run blocks until the user answers or cancels.
func (t *Tool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	if t == nil || t.bridge == nil {
		return "", fmt.Errorf("no interactive user")
	}
	qs, err := decodeParams(raw)
	if err != nil {
		return "", err
	}
	items, err := toItems(qs)
	if err != nil {
		return "", err
	}
	jobID, agent := "", ""
	if meta, ok := permission.JobMetaFromContext(ctx); ok {
		jobID, agent = meta.JobID, meta.Agent
	}
	answers, err := t.bridge.Ask(ctx, jobID, agent, items)
	if err != nil {
		return "", err
	}
	return formatAnswers(items, answers), nil
}

func formatAnswers(items []permission.QuestionItem, answers []permission.QuestionAnswer) string {
	var b strings.Builder
	for i, item := range items {
		header := item.Header
		if header == "" {
			header = fmt.Sprintf("Q%d", i+1)
		}
		fmt.Fprintf(&b, "### %s\n%s\n", header, item.Question)
		var ans permission.QuestionAnswer
		if i < len(answers) {
			ans = answers[i]
		}
		if len(ans.Selected) > 0 {
			fmt.Fprintf(&b, "Selected: %s\n", strings.Join(ans.Selected, ", "))
		}
		if strings.TrimSpace(ans.Other) != "" {
			fmt.Fprintf(&b, "Other: %s\n", strings.TrimSpace(ans.Other))
		}
		if len(ans.Selected) == 0 && strings.TrimSpace(ans.Other) == "" {
			b.WriteString("Selected: (none)\n")
		}
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
}
