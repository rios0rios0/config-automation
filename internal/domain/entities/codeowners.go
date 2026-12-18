package entities

// Codeowners is what GitHub reports about the CODEOWNERS file on a
// repository's default branch (`GET /repos/{owner}/{repo}/codeowners/errors`).
type Codeowners struct {
	// Present is false when GitHub found no CODEOWNERS file at all.
	Present bool
	// Errors are the problems GitHub found in the file, one per line it
	// could not use; a file with any is ignored line by line, so the owners
	// it meant to name may not be code owners at all.
	Errors []string
}

// Codeowners states, as the audit summary and the before/after report
// render them.
const (
	CodeownersStateNotCovered = "not_covered"
	CodeownersStateUnknown    = "unknown"
	CodeownersStateMissing    = "missing"
	CodeownersStateInvalid    = "invalid"
	CodeownersStatePresent    = "present"
)
