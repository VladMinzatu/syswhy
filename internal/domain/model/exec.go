package model

// ExecTool is the tool that traces process executions.
const ExecTool ToolID = "exec"

// ExecData is the payload of an ExecTool event.
type ExecData struct {
	Args string // argv joined by spaces, possibly truncated
}
