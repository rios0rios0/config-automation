// Command mark-auto-merge turns on GitHub's native auto-merge for the open pull
// requests a list of authors opened in one owner's public repositories, so each
// one merges by itself once its required reviews and checks pass. It marks and
// does nothing else: it never approves, never merges, and never bypasses a
// rule. A pull request whose auto-merge was ever turned on or off is left
// alone, so a person who turns it off on one pull request is never overridden.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"

	logger "github.com/sirupsen/logrus"

	"github.com/rios0rios0/config-automation/internal/domain/commands"
	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

const (
	exitSuccess    = 0
	exitFailure    = 1
	exitUsageError = 2

	loginSeparator = ","

	fieldPullRequest = "pull_request"
	fieldURL         = "url"
	fieldAuthor      = "author"
	fieldReason      = "reason"
	fieldDryRun      = "dry_run"
)

// loginPattern is a GitHub login: letters, digits and inner hyphens. Anything
// else would also change the search the login is put into.
var loginPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$`)

var (
	errMissingOwner = errors.New("--owner is required")
	errMissingToken = errors.New("GH_TOKEN (or GITHUB_TOKEN) is required: GitHub's GraphQL API refuses anonymous calls")
)

func main() {
	var (
		owner   string
		authors string
		dryRun  bool
	)
	flag.StringVar(&owner, "owner", "", "the GitHub user whose repositories are searched (required)")
	flag.StringVar(&authors, "authors", "", "comma-separated logins whose open pull requests are marked (required)")
	flag.BoolVar(&dryRun, "dry-run", false, "report what would be marked without marking anything")
	flag.Parse()

	input, err := parseInput(owner, authors, dryRun, os.Getenv)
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

	os.Exit(execute(context.Background(), command, input))
}

// parseInput validates the flags and the token's presence and returns the
// command's input.
func parseInput(
	owner, authors string,
	dryRun bool,
	getenv func(string) string,
) (commands.MarkAutoMergeInput, error) {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return commands.MarkAutoMergeInput{}, errMissingOwner
	}
	if !loginPattern.MatchString(owner) {
		return commands.MarkAutoMergeInput{}, fmt.Errorf("--owner %q is not a GitHub login", owner)
	}
	logins, err := parseLogins(authors)
	if err != nil {
		return commands.MarkAutoMergeInput{}, err
	}
	for _, login := range logins {
		if strings.EqualFold(login, owner) {
			return commands.MarkAutoMergeInput{}, fmt.Errorf(
				"--authors must not name the owner %q: it is the account that approves pull requests, so its own are never marked",
				owner,
			)
		}
	}
	if getenv("GH_TOKEN") == "" && getenv("GITHUB_TOKEN") == "" {
		return commands.MarkAutoMergeInput{}, errMissingToken
	}
	return commands.MarkAutoMergeInput{Owner: owner, Authors: logins, DryRun: dryRun}, nil
}

// parseLogins splits the comma-separated --authors value. Blank entries are
// dropped and duplicates collapsed, keeping the given order; an empty list or
// a value that is not a GitHub login is an error.
func parseLogins(raw string) ([]string, error) {
	seen := make(map[string]struct{})
	var logins []string
	for part := range strings.SplitSeq(raw, loginSeparator) {
		login := strings.TrimSpace(part)
		if login == "" {
			continue
		}
		if !loginPattern.MatchString(login) {
			return nil, fmt.Errorf("--authors entry %q is not a GitHub login", login)
		}
		key := strings.ToLower(login)
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		logins = append(logins, login)
	}
	if len(logins) == 0 {
		return nil, errors.New("--authors must name at least one login")
	}
	return logins, nil
}

// execute runs the command, logs every outcome, and returns the exit code: a
// failure only when the pull requests could not be listed, never because
// GitHub refused to mark one of them.
func execute(ctx context.Context, command *commands.MarkAutoMergeCommand, input commands.MarkAutoMergeInput) int {
	exitCode := exitSuccess
	command.Execute(ctx, input, commands.MarkAutoMergeListeners{
		OnMark: func(pullRequest entities.OpenPullRequest, applied bool) {
			message := "marked for auto-merge"
			if !applied {
				message = "would mark for auto-merge"
			}
			pullRequestFields(pullRequest).Info(message)
		},
		OnSkip: func(pullRequest entities.OpenPullRequest, reason string) {
			pullRequestFields(pullRequest).WithField(fieldReason, reason).Info("left alone")
		},
		OnFailure: func(pullRequest entities.OpenPullRequest, err error) {
			pullRequestFields(pullRequest).WithError(err).Warn("GitHub refused to turn auto-merge on")
		},
		OnSuccess: func(summary commands.MarkAutoMergeSummary) {
			logger.WithFields(logger.Fields{
				"marked":    summary.Marked,
				"already":   summary.Already,
				"skipped":   summary.Skipped,
				"failed":    summary.Failed,
				fieldDryRun: input.DryRun,
			}).Info("auto-merge marker finished")
		},
		OnError: func(err error) {
			logger.WithError(err).Error("could not list the open pull requests; nothing was marked")
			exitCode = exitFailure
		},
	})
	return exitCode
}

// pullRequestFields are the log fields that name one pull request.
func pullRequestFields(pullRequest entities.OpenPullRequest) *logger.Entry {
	return logger.WithFields(logger.Fields{
		fieldPullRequest: pullRequest.Reference(),
		fieldURL:         pullRequest.URL,
		fieldAuthor:      pullRequest.Author,
	})
}
