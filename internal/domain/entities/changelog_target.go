package entities

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// changelogPathPattern is every character a declared changelog path may
// hold. The path becomes an `Edit(/<path>)` grant, so a glob character (`*`,
// `?`, `[`), a parenthesis, a space or a backslash would widen or break the
// grant; nothing a changelog file name needs falls outside this set.
var changelogPathPattern = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)

// AutobumpConfigFiles are the files AutoBump reads a repository's own
// settings from, in its priority order: the first one present wins.
func AutobumpConfigFiles() []string {
	return []string{".autobump.yaml", ".autobump.yml", "autobump.yaml", "autobump.yml"}
}

// ValidateChangelogPath returns a declared changelog path in its clean form,
// or an error when the path cannot be trusted: the value comes from the
// repository being refreshed. It must be relative, stay inside the
// repository, name no `.git` directory at any depth (a nested repository's
// `.git` is a real directory holding regular files), and hold only characters
// that keep its edit grant to that one file.
func ValidateChangelogPath(declared string) (string, error) {
	if declared == "" || !changelogPathPattern.MatchString(declared) {
		return "", fmt.Errorf("changelog_path %q holds a character a file grant cannot carry", declared)
	}
	if strings.HasPrefix(declared, "/") {
		return "", fmt.Errorf("changelog_path %q is absolute", declared)
	}
	clean := path.Clean(declared)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("changelog_path %q leaves the repository", declared)
	}
	if slices.Contains(strings.Split(clean, "/"), ".git") {
		return "", errors.New("changelog_path points into a .git directory")
	}
	return clean, nil
}

// Changelog is a repository's changelog convention and, for the file
// convention, the file its entries go to: CHANGELOG.md unless the
// repository's AutoBump configuration declares another one with
// `changelog_path`, as a fork does to keep its own entries out of upstream's
// changelog.
type Changelog struct {
	Mode ChangelogMode
	File string
}

// declared reports whether the entries go to a file other than CHANGELOG.md.
func (c Changelog) declared() bool {
	return c.Mode == ChangelogFileMode && c.File != "" && c.File != ChangelogFile
}

// Grant returns the tool rule the convention grants Claude, or "" for none.
func (c Changelog) Grant() string {
	if c.declared() {
		return "Edit(/" + c.File + ")"
	}
	return c.Mode.Grant()
}

// Note returns what the per-repository prompt says about the convention.
func (c Changelog) Note() string {
	if c.declared() {
		return fmt.Sprintf("This repository does not use chlog, and its AutoBump configuration sets "+
			"`changelog_path` to `%[1]s`. Record the refresh directly in `%[1]s` under `[Unreleased]`, "+
			"exactly as described under \"If the repository does not use chlog\", reading `%[1]s` wherever "+
			"that section says `CHANGELOG.md`. Do not edit `CHANGELOG.md`: it is not this repository's "+
			"changelog, and you have been granted no tool that can edit it.", c.File)
	}
	return c.Mode.Note()
}

// StagePaths returns where the convention's entry lands.
func (c Changelog) StagePaths() []string {
	if c.declared() {
		return []string{c.File}
	}
	return c.Mode.StagePaths()
}

// Describe names the convention, and the declared file when there is one,
// for the run's log.
func (c Changelog) Describe() string {
	if c.declared() {
		return string(c.Mode) + " (" + c.File + ", from changelog_path)"
	}
	return string(c.Mode)
}
