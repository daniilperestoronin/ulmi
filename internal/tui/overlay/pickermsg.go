package overlay

import (
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

// PickerEvent is chrome after a picker/help/history overlay message.
// Close and match-clear happen on State; App writes input and runs handlers.
type PickerEvent struct {
	ModelID     string
	AgentName   string
	SkillName   string
	ToggleSkill string
	Submit      bool
	Text        string
	Relayout    bool
	SetInput    string
	AcceptHist  bool
}

// ApplyPickerMsg consumes model/agent/skill/editor/help/history messages.
func (o *State) ApplyPickerMsg(msg tea.Msg) (PickerEvent, bool) {
	if o == nil {
		return PickerEvent{}, false
	}
	switch msg := msg.(type) {
	case list.ModelSelectedMsg:
		return PickerEvent{ModelID: msg.ModelID}, true
	case list.ModelPickerClosedMsg:
		o.CloseModels()
		return PickerEvent{}, true
	case list.AgentSelectedMsg:
		return PickerEvent{AgentName: msg.AgentName}, true
	case list.AgentPickerClosedMsg:
		o.CloseAgents()
		return PickerEvent{}, true
	case list.SkillSelectedMsg:
		return PickerEvent{SkillName: msg.SkillName}, true
	case list.SkillToggleMsg:
		return PickerEvent{ToggleSkill: msg.SkillName}, true
	case list.SkillPickerClosedMsg:
		o.CloseSkills()
		return PickerEvent{}, true
	case composer.EditorOverlayClosedMsg:
		o.closeEditorAt()
		return PickerEvent{Relayout: true}, true
	case composer.EditorOverlaySubmitMsg:
		o.closeEditorAt()
		return PickerEvent{Submit: true, Text: msg.Text, Relayout: true}, true
	case list.HelpClosedMsg:
		o.CloseHelp()
		return PickerEvent{}, true
	case composer.HistorySearchClosedMsg:
		o.CloseHistorySearch()
		return PickerEvent{SetInput: o.HistorySearch.Draft()}, true
	case composer.HistorySearchSelectedMsg:
		o.CloseHistorySearch()
		return PickerEvent{SetInput: msg.Text, AcceptHist: true}, true
	}
	return PickerEvent{}, false
}

func (o *State) closeEditorAt() {
	o.CloseEditor()
	o.closeAtMatches()
}
