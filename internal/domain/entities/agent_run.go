package entities

import "strings"

const (
	// readOnlyToolList is what the audit may use, and what both phases read
	// with.
	readOnlyToolList = "Read,Grep,Glob"
	// editingToolList adds the file-editing tools the refresh's grants cover.
	editingToolList = readOnlyToolList + ",Edit,Write"
)

// AgentRun is one Claude phase against one working tree. Tools is the set of
// tools the session has at all; AllowedTools is what it may use without
// asking, which, under dontAsk, is all it may use.
type AgentRun struct {
	Directory    string
	Prompt       string
	Model        string
	Effort       string
	MaxTurns     int
	Tools        string
	AllowedTools string
}

// AgentResult is what a phase printed, kept whole so a failure can be
// classified, and for the audit the report it returned and the names of the
// models its result says it used, sorted. The names are the agent's output, so
// untrusted text, and there are none when the result gives none.
type AgentResult struct {
	Output string
	Report string
	Models []string
}

// AuditTools is the tool list of the read-only audit.
func AuditTools() string {
	return readOnlyToolList
}

// RefreshTools is the tool list of the refresh. The default tool set on Linux
// leaves out Grep and Glob, which checking documented claims against the code
// needs, so the list is explicit. It holds no shell: a refresh only edits files.
func RefreshTools() string {
	return editingToolList
}

// RefreshAllowedTools is the refresh's allowlist: the manifest's exact grants
// and nothing else. Every file grant is an Edit rule, which covers every
// file-editing tool, creating a missing file included.
func RefreshAllowedTools(scope RefreshScope) string {
	return strings.Join(scope.AllowedTools, ",")
}
