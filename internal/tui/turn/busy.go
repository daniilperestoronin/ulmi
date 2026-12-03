package turn

import "time"

// ToolExecEventBuf is the in-flight tool-batch event channel size.
const ToolExecEventBuf = 64

// AutoBackgroundAfter is how long a foreground tool run stays exclusive
// before follow-up messages may be queued.
const AutoBackgroundAfter = 30 * time.Second

func agentBusy(streaming, toolRunning, toolRunningSoft bool) bool {
	return streaming || toolRunning || toolRunningSoft
}
