package overlay

// ID names a full-screen window on State.Stack.
// Confirm/question/retry strips, exit confirm, and composer slash/@/$
// pickers are not windows.
type ID string

const (
	// Models is the model picker window.
	Models ID = "models"
	// Agents is the agent picker window.
	Agents ID = "agents"
	// Help is the keybinding help window.
	Help ID = "help"
	// History is the prompt-history search window.
	History ID = "history"
	// Details is the session-statistics details panel.
	Details ID = "details"
	// Status is the extended session status panel.
	Status ID = "status"
	// Context is the context-window breakdown panel.
	Context ID = "context"
	// Sessions is the session list window.
	Sessions ID = "sessions"
	// Themes is the theme picker window.
	Themes ID = "themes"
	// MCP is the MCP server overlay.
	MCP ID = "mcp"
	// Permissions is the permissions editor window.
	Permissions ID = "permissions"
	// Tasks is the task list window.
	Tasks ID = "tasks"
	// Ps is the process-list window.
	Ps ID = "ps"
	// Skills is the skill picker window.
	Skills ID = "skills"
	// Diff is the workspace diff viewer.
	Diff ID = "diff"
	// Editor is the full-screen composer editor.
	Editor ID = "editor"
)

// HasWindow reports whether any full-screen window is on the stack.
func (o *State) HasWindow() bool {
	return o != nil && len(o.Stack) > 0
}

// Showing reports whether id is on the window stack.
func (o *State) Showing(id ID) bool {
	if o == nil {
		return false
	}
	for _, s := range o.Stack {
		if s == id {
			return true
		}
	}
	return false
}

// Top returns the top window and whether the stack is non-empty.
func (o *State) Top() (ID, bool) {
	if o == nil || len(o.Stack) == 0 {
		return "", false
	}
	return o.Stack[len(o.Stack)-1], true
}

func (o *State) push(id ID) {
	if o == nil {
		return
	}
	o.removeFromStack(id)
	o.Stack = append(o.Stack, id)
}

func (o *State) closeWindow(id ID) {
	o.removeFromStack(id)
}

func (o *State) closeWindows() {
	if o == nil {
		return
	}
	o.Stack = nil
}

func (o *State) removeFromStack(id ID) {
	if o == nil {
		return
	}
	n := 0
	for _, s := range o.Stack {
		if s != id {
			o.Stack[n] = s
			n++
		}
	}
	o.Stack = o.Stack[:n]
}
