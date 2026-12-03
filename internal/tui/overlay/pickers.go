package overlay

import (
	"github.com/daniilperestoronin/ulmi/internal/mention/index"
	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/slash"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
)

// DismissAutocomplete closes slash/$/@ dropdowns. Relayout is true when
// any picker was visible.
func (o *State) DismissAutocomplete() bool {
	if o == nil {
		return false
	}
	changed := false
	if o.ShowSlashPicker {
		o.CloseSlashPicker()
		o.SlashPicker.SetMatches(nil)
		changed = true
	}
	if o.ShowDollarPicker {
		o.CloseDollarPicker()
		o.DollarPicker.Clear()
		changed = true
	}
	if o.ShowAtPicker {
		o.CloseAtPicker()
		o.AtPicker.SetMatches(nil)
		changed = true
	}
	return changed
}

// RefreshSlash updates the slash-command picker for val. Relayout is true
// when visibility or height changed.
func (o *State) RefreshSlash(val string, matches []slash.Command) bool {
	if o == nil {
		return false
	}
	if slash.IsSlash(val) && len(matches) > 0 {
		prevHeight := o.SlashPicker.Height()
		o.SlashPicker.SetMatches(matches)
		o.OpenSlash()
		return o.SlashPicker.Height() != prevHeight || prevHeight == 0
	}
	if o.ShowSlashPicker {
		o.CloseSlashPicker()
		o.SlashPicker.SetMatches(nil)
		return true
	}
	return false
}

// RefreshDollar updates the $-skill picker. Relayout is true when
// visibility or height changed.
func (o *State) RefreshDollar(_ string, ok bool, matches []skill.Skill) bool {
	if o == nil {
		return false
	}
	if o.ShowSlashPicker {
		if o.ShowDollarPicker {
			o.CloseDollarPicker()
			o.DollarPicker.Clear()
			return true
		}
		return false
	}
	if !ok {
		if o.ShowDollarPicker {
			o.CloseDollarPicker()
			o.DollarPicker.Clear()
			return true
		}
		return false
	}
	wasShown := o.ShowDollarPicker
	prevHeight := o.DollarPicker.Height()
	o.DollarPicker.SetMatches(matches)
	o.OpenDollar()
	return !wasShown || o.DollarPicker.Height() != prevHeight
}

// RefreshAt updates the @-mention picker. Relayout is true when visibility
// or height changed.
func (o *State) RefreshAt(_ string, ok bool, matches []index.Entry) bool {
	if o == nil {
		return false
	}
	if o.ShowSlashPicker || o.ShowDollarPicker {
		if o.ShowAtPicker {
			o.CloseAtPicker()
			o.AtPicker.SetMatches(nil)
			return true
		}
		return false
	}
	if !ok || len(matches) == 0 {
		if o.ShowAtPicker {
			o.CloseAtPicker()
			o.AtPicker.SetMatches(nil)
			return true
		}
		return false
	}
	prevHeight := o.AtPicker.Height()
	o.AtPicker.SetMatches(matches)
	o.OpenAt()
	return o.AtPicker.Height() != prevHeight || prevHeight == 0
}

// RefreshEditorAt updates the @-mention picker for the full-screen editor.
func (o *State) RefreshEditorAt(_ string, ok bool, matches []index.Entry, width int) bool {
	if o == nil {
		return false
	}
	if !ok || len(matches) == 0 {
		if o.ShowAtPicker {
			o.CloseAtPicker()
			o.AtPicker.SetMatches(nil)
			return true
		}
		return false
	}
	o.AtPicker.SetSize(width)
	prevHeight := o.AtPicker.Height()
	o.AtPicker.SetMatches(matches)
	o.OpenAt()
	return o.AtPicker.Height() != prevHeight || prevHeight == 0
}

// ComposerMatches is autocomplete data gathered from App deps.
type ComposerMatches struct {
	Value       string
	Slash       []slash.Command
	DollarQuery string
	DollarOK    bool
	Dollar      []skill.Skill
	AtQuery     string
	AtOK        bool
	At          []index.Entry
}

// RefreshComposer updates slash/$/@ pickers and reports whether layout changed.
func (o *State) RefreshComposer(in ComposerMatches) bool {
	relayout := o.RefreshSlash(in.Value, in.Slash)
	if o.RefreshDollar(in.DollarQuery, in.DollarOK, in.Dollar) {
		relayout = true
	}
	if o.RefreshAt(in.AtQuery, in.AtOK, in.At) {
		relayout = true
	}
	return relayout
}

const defaultAtLimit = 10

// SlashMatches is slash autocomplete for a composer value (nil-safe).
func SlashMatches(val string, reg *slash.Registry) []slash.Command {
	if reg == nil || !slash.IsSlash(val) {
		return nil
	}
	return reg.Autocomplete(val)
}

// SearchAt is @-mention file matches (nil-safe).
func SearchAt(ok bool, query string, idx *index.Index, limit int) []index.Entry {
	if !ok || idx == nil {
		return nil
	}
	if limit <= 0 {
		limit = defaultAtLimit
	}
	return idx.Search(query, limit)
}

// ComposerGatherInput is the catalogs and queries GatherComposer needs.
type ComposerGatherInput struct {
	Value    string
	Slash    *slash.Registry
	Skills   *skill.Catalog
	Jobs     []taskmgr.Job
	Files    *index.Index
	DollarQ  string
	DollarOK bool
	AtQ      string
	AtOK     bool
}

// GatherComposerMgr builds slash/$/@ matches from a live job manager (nil-safe).
func GatherComposerMgr(in ComposerGatherInput, mgr *taskmgr.Manager) ComposerMatches {
	if mgr != nil {
		in.Jobs = mgr.List()
	}
	return GatherComposer(in)
}

// GatherComposer builds slash/$/@ matches from composer text and catalogs.
func GatherComposer(in ComposerGatherInput) ComposerMatches {
	out := ComposerMatches{
		Value:       in.Value,
		Slash:       SlashMatches(in.Value, in.Slash),
		DollarQuery: in.DollarQ,
		DollarOK:    in.DollarOK,
		AtQuery:     in.AtQ,
		AtOK:        in.AtOK,
	}
	if in.DollarOK && in.Skills != nil {
		out.Dollar = in.Skills.Search(in.DollarQ)
	}
	if in.AtOK {
		out.At = proj.MergeAtMatches(proj.MatchRunningAgents(in.Jobs, in.AtQ, 5), SearchAt(true, in.AtQ, in.Files, defaultAtLimit), defaultAtLimit)
	}
	return out
}
