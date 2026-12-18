// Command audit-default-branches reports what reached the default branches of
// one owner's private repositories without the path the policy expects: a
// commit that no pull request merged into the branch introduced (a direct
// push), or a pull request merged by an account that must never merge
// (`rios0rios0-bot` by default). GitHub Free gives private repositories no
// branch protection and no ruleset, so nothing stops a collaborator with write
// access from doing either; this audit is the detection that stands in for the
// protection. It reads and never writes.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	logger "github.com/sirupsen/logrus"

	"github.com/rios0rios0/config-automation/internal/domain/commands"
	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

const (
	exitSuccess    = 0
	exitFailure    = 1
	exitUsageError = 2

	// defaultWindow overlaps the next daily run by two hours, so a commit
	// pushed while one run reads is still inside the next one's window.
	defaultWindow = 26 * time.Hour
	// maxWindow is the longest window one run reads.
	maxWindow = 31 * 24 * time.Hour

	// shortSHALength is how many characters of a commit SHA the report shows.
	shortSHALength = 7

	defaultForbiddenMergers = "rios0rios0-bot"
	loginSeparator          = ","

	fieldRepository = "repository"
	fieldRule       = "rule"
	fieldURL        = "url"
	fieldReason     = "reason"
)

// loginPattern is a GitHub login: letters, digits and inner hyphens.
var loginPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$`)

var (
	errMissingOwner = errors.New("--owner is required")
	errMissingToken = errors.New(
		"GH_TOKEN (or GITHUB_TOKEN) is required: private repositories cannot be read anonymously",
	)
)

func main() {
	var (
		owner            string
		window           time.Duration
		forbiddenMergers string
		summaryFile      string
	)
	flag.StringVar(
		&owner,
		"owner",
		"",
		"the GitHub user or organization whose private repositories are audited (required)",
	)
	flag.DurationVar(&window, "window", defaultWindow, "how far back the audit reads, up to 744h")
	flag.StringVar(&forbiddenMergers, "forbidden-mergers", defaultForbiddenMergers,
		"comma-separated logins that must never merge a pull request into a default branch")
	flag.StringVar(
		&summaryFile,
		"summary-file",
		"",
		"a Markdown file the report is appended to, such as $GITHUB_STEP_SUMMARY",
	)
	flag.Parse()

	input, err := parseInput(owner, window, forbiddenMergers, os.Getenv, time.Now())
	if err != nil {
		logger.WithError(err).Error("invalid arguments")
		flag.Usage()
		os.Exit(exitUsageError)
	}

	command, err := initializeCommand()
	if err != nil {
		logger.WithError(err).Error("could not initialize the command")
		os.Exit(exitFailure)
	}

	report := io.Discard
	var file *os.File
	if summaryFile != "" {
		file, err = os.OpenFile(summaryFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			logger.WithError(err).Error("could not open the summary file")
			os.Exit(exitFailure)
		}
		report = file
	}

	exitCode := execute(context.Background(), command, input, report)
	if file != nil {
		if closeErr := file.Close(); closeErr != nil {
			logger.WithError(closeErr).Error("could not write the summary file")
			exitCode = exitFailure
		}
	}
	os.Exit(exitCode)
}

// parseInput validates the flags and the token's presence and returns the
// command's input, its window ending at now.
func parseInput(
	owner string,
	window time.Duration,
	forbiddenMergers string,
	getenv func(string) string,
	now time.Time,
) (commands.AuditDefaultBranchesInput, error) {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return commands.AuditDefaultBranchesInput{}, errMissingOwner
	}
	if !loginPattern.MatchString(owner) {
		return commands.AuditDefaultBranchesInput{}, fmt.Errorf("--owner %q is not a GitHub login", owner)
	}
	if window <= 0 || window > maxWindow {
		return commands.AuditDefaultBranchesInput{}, fmt.Errorf(
			"--window %s must be above zero and at most %s",
			window,
			maxWindow,
		)
	}
	mergers, err := parseLogins(forbiddenMergers)
	if err != nil {
		return commands.AuditDefaultBranchesInput{}, err
	}
	if getenv("GH_TOKEN") == "" && getenv("GITHUB_TOKEN") == "" {
		return commands.AuditDefaultBranchesInput{}, errMissingToken
	}
	return commands.AuditDefaultBranchesInput{
		Owner:  owner,
		Since:  now.Add(-window).UTC(),
		Policy: entities.DefaultBranchAuditPolicy{ForbiddenMergers: mergers},
	}, nil
}

// parseLogins splits the comma-separated --forbidden-mergers value. Blank
// entries are dropped and duplicates collapsed; an empty list or a value that
// is not a GitHub login is an error, so a typo never switches the rule off.
func parseLogins(raw string) ([]string, error) {
	seen := make(map[string]struct{})
	var logins []string
	for part := range strings.SplitSeq(raw, loginSeparator) {
		login := strings.TrimSpace(part)
		if login == "" {
			continue
		}
		if !loginPattern.MatchString(login) {
			return nil, fmt.Errorf("--forbidden-mergers entry %q is not a GitHub login", login)
		}
		key := strings.ToLower(login)
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		logins = append(logins, login)
	}
	if len(logins) == 0 {
		return nil, errors.New("--forbidden-mergers must name at least one login")
	}
	return logins, nil
}

// auditOutcome collects what one run found, for the report.
type auditOutcome struct {
	violations []entities.DefaultBranchViolation
	failures   []string
	listing    error
	summary    commands.AuditDefaultBranchesSummary
}

// execute runs the command, logs every outcome, appends the Markdown report to
// report, and returns the exit code: a failure on any violation, on a
// repository that could not be read, and on a listing failure, since none of
// those is a clean result.
func execute(
	ctx context.Context,
	command *commands.AuditDefaultBranchesCommand,
	input commands.AuditDefaultBranchesInput,
	report io.Writer,
) int {
	var outcome auditOutcome
	command.Execute(ctx, input, commands.AuditDefaultBranchesListeners{
		OnViolation: func(violation entities.DefaultBranchViolation) {
			outcome.violations = append(outcome.violations, violation)
			logger.WithFields(logger.Fields{
				fieldRepository: violation.Repository.QualifiedName(),
				fieldRule:       violation.Rule,
				fieldURL:        violation.URL,
				"actor":         violationActor(violation),
			}).Warn("default branch violation")
		},
		OnSkip: func(repository entities.Repository, reason string) {
			logger.WithFields(logger.Fields{
				fieldRepository: repository.QualifiedName(),
				fieldReason:     reason,
			}).Debug("left out")
		},
		OnFailure: func(repository entities.Repository, err error) {
			outcome.failures = append(outcome.failures, fmt.Sprintf("%s: %v", repository.QualifiedName(), err))
			logger.WithField(fieldRepository, repository.QualifiedName()).
				WithError(err).
				Error("could not read the default branch")
		},
		OnSuccess: func(summary commands.AuditDefaultBranchesSummary) {
			outcome.summary = summary
			logger.WithFields(logger.Fields{
				"audited":    summary.Audited,
				"skipped":    summary.Skipped,
				"failed":     summary.Failed,
				"violations": summary.Violations,
			}).Info("default-branch audit finished")
		},
		OnError: func(err error) {
			outcome.listing = err
			logger.WithError(err).Error("could not list the repositories; nothing was audited")
		},
	})
	if _, err := io.WriteString(report, renderReport(input, outcome)); err != nil {
		logger.WithError(err).Error("could not write the summary")
		return exitFailure
	}
	if outcome.listing != nil || len(outcome.failures) > 0 || len(outcome.violations) > 0 {
		return exitFailure
	}
	return exitSuccess
}

// violationActor is the account a violation names: who merged, or who
// committed and authored a pushed commit.
func violationActor(violation entities.DefaultBranchViolation) string {
	if violation.Rule == entities.DefaultBranchRuleMergedByBot {
		return violation.MergedBy
	}
	if violation.Author == violation.Committer || violation.Committer == "" {
		return violation.Author
	}
	return violation.Author + " (committed by " + violation.Committer + ")"
}

// renderReport renders the run as Markdown for a CI step summary. Text from a
// repository (a commit headline) is put in a table cell with its pipes and
// line breaks neutralised.
func renderReport(input commands.AuditDefaultBranchesInput, outcome auditOutcome) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "## Default-branch audit: `%s`\n\n", input.Owner)
	if outcome.listing != nil {
		fmt.Fprintf(&builder, "**The repositories could not be listed, so nothing was audited:** %s\n\n",
			markdownCell(outcome.listing.Error()))
		return builder.String()
	}
	fmt.Fprintf(&builder,
		"Since %s: %d private repositories audited, %d left out, %d could not be read, %d violations.\n\n",
		input.Since.Format(time.RFC3339), outcome.summary.Audited, outcome.summary.Skipped,
		outcome.summary.Failed, outcome.summary.Violations)
	if len(outcome.violations) == 0 {
		builder.WriteString(
			"No commit reached a default branch without a merged pull request, and no forbidden account merged one.\n\n",
		)
	} else {
		builder.WriteString("| Rule | Repository | What | Who | When |\n|---|---|---|---|---|\n")
		for _, violation := range outcome.violations {
			fmt.Fprintf(&builder, "| `%s` | `%s` | %s | %s | %s |\n",
				violation.Rule, violation.Repository.QualifiedName(), violationLink(violation),
				markdownCell(violationActor(violation)), violation.At.UTC().Format(time.RFC3339))
		}
		builder.WriteString("\n")
	}
	if len(outcome.failures) > 0 {
		builder.WriteString("**Could not be read:**\n\n")
		for _, failure := range outcome.failures {
			fmt.Fprintf(&builder, "- %s\n", markdownCell(failure))
		}
		builder.WriteString("\n")
	}
	return builder.String()
}

// violationLink names the commit or the pull request, linked.
func violationLink(violation entities.DefaultBranchViolation) string {
	if violation.Rule == entities.DefaultBranchRuleMergedByBot {
		return fmt.Sprintf("[#%d](%s)", violation.PullRequest, violation.URL)
	}
	short := violation.SHA
	if len(short) > shortSHALength {
		short = short[:shortSHALength]
	}
	return fmt.Sprintf("[`%s`](%s) %s", short, violation.URL, markdownCell(violation.Headline))
}

// markdownCell makes text safe inside one Markdown table cell.
func markdownCell(text string) string {
	replacer := strings.NewReplacer("|", `\|`, "\r", " ", "\n", " ", "`", "'")
	return replacer.Replace(text)
}
