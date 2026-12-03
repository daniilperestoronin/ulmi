// Package sess owns conversation history, identity, stats, and persist I/O.
// App holds *Runtime and applies chrome (chat, pickers, status) after cmds
// return; this package must not import views or the parent tui package.
package sess
