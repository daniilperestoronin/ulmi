package overlay

// PickerNav is composer-autocomplete key handling. Overlay mutates pickers;
// App.applyOverlayOutcome writes input replacements and layout.
type PickerNav struct {
	Handled     bool
	SubmitSlash string
	Outcome     Outcome
}

// NavSlash handles slash-picker keys. Unknown keys are not consumed so the
// composer still sees them.
func (o *State) NavSlash(key string) PickerNav {
	if o == nil || !o.ShowSlashPicker {
		return PickerNav{}
	}
	switch key {
	case "up":
		o.SlashPicker.MoveUp()
		return PickerNav{Handled: true, Outcome: Outcome{Relayout: true}}
	case "down":
		o.SlashPicker.MoveDown()
		return PickerNav{Handled: true, Outcome: Outcome{Relayout: true}}
	case "tab", "enter":
		cmd, ok := o.SlashPicker.Selected()
		if !ok {
			return PickerNav{}
		}
		o.CloseSlashPicker()
		o.SlashPicker.SetMatches(nil)
		return PickerNav{
			Handled:     true,
			SubmitSlash: "/" + cmd.Name,
			Outcome:     Outcome{ResetInput: true, Relayout: true},
		}
	case "esc":
		o.CloseSlashPicker()
		o.SlashPicker.SetMatches(nil)
		return PickerNav{Handled: true, Outcome: Outcome{ResetInput: true, Relayout: true}}
	}
	return PickerNav{}
}

// NavDollar handles $skill-picker keys. Tab/enter is always consumed while
// the picker is open, matching composer intercept behaviour.
func (o *State) NavDollar(key string) PickerNav {
	if o == nil || !o.ShowDollarPicker {
		return PickerNav{}
	}
	switch key {
	case "up":
		o.DollarPicker.MoveUp()
		return PickerNav{Handled: true, Outcome: Outcome{Relayout: true}}
	case "down":
		o.DollarPicker.MoveDown()
		return PickerNav{Handled: true, Outcome: Outcome{Relayout: true}}
	case "tab", "enter":
		if s, ok := o.DollarPicker.Selected(); ok {
			o.CloseDollarPicker()
			o.DollarPicker.Clear()
			return PickerNav{Handled: true, Outcome: Outcome{ReplaceDollar: s.Name, Relayout: true}}
		}
		return PickerNav{Handled: true}
	case "esc":
		o.CloseDollarPicker()
		o.DollarPicker.Clear()
		return PickerNav{Handled: true, Outcome: Outcome{Relayout: true}}
	}
	return PickerNav{}
}

// NavAt handles @-mention picker keys on the composer.
func (o *State) NavAt(key string) PickerNav {
	if o == nil || !o.ShowAtPicker {
		return PickerNav{}
	}
	switch key {
	case "up":
		o.AtPicker.MoveUp()
		return PickerNav{Handled: true, Outcome: Outcome{Relayout: true}}
	case "down":
		o.AtPicker.MoveDown()
		return PickerNav{Handled: true, Outcome: Outcome{Relayout: true}}
	case "tab", "enter":
		if entry, ok := o.AtPicker.Selected(); ok {
			o.closeAtMatches()
			return PickerNav{Handled: true, Outcome: Outcome{ReplaceAt: entry.Path, Relayout: true}}
		}
		return PickerNav{Handled: true}
	case "esc":
		o.closeAtMatches()
		return PickerNav{Handled: true, Outcome: Outcome{Relayout: true}}
	}
	return PickerNav{}
}

// NavEditorAt handles @-mention keys while the editor overlay is open.
func (o *State) NavEditorAt(key string) PickerNav {
	if o == nil || !o.ShowAtPicker {
		return PickerNav{}
	}
	switch key {
	case "up":
		o.AtPicker.MoveUp()
		return PickerNav{Handled: true}
	case "down":
		o.AtPicker.MoveDown()
		return PickerNav{Handled: true}
	case "tab", "enter":
		if entry, ok := o.AtPicker.Selected(); ok {
			o.closeAtMatches()
			return PickerNav{Handled: true, Outcome: Outcome{ReplaceEditorAt: entry.Path, Relayout: true}}
		}
		return PickerNav{Handled: true}
	case "esc":
		o.closeAtMatches()
		return PickerNav{Handled: true, Outcome: Outcome{Relayout: true}}
	}
	return PickerNav{}
}

func (o *State) closeAtMatches() {
	o.CloseAtPicker()
	o.AtPicker.SetMatches(nil)
}
