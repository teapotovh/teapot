package alert

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/cenkalti/backoff/v5"
	"github.com/google/go-github/v81/github"
)

const (
	GitHubTimeout        = 10 * time.Second
	issueResolvedComment = "Alert resolved."

	githubIssueStateClosed = "closed"
)

var (
	// ErrMissingRepository is returned when the repository owner or name is empty.
	ErrMissingRepository = errors.New("missing repository information, you must set owner/repo")
	// ErrRateLimitExceeded is returned when the GitHub API rate limit is reached.
	ErrRateLimitExceeded = errors.New("rate limit exceeded")
	// ErrNoIssueNumber is returned when GitHub does not return an issue number.
	ErrNoIssueNumber = errors.New("received no issue number")
)

type trackedIssue struct {
	Number int
	URL    string
}

func retryGitHub[T any](
	ctx context.Context,
	maxRetries uint64,
	logger *slog.Logger,
	operation func(*RateLimitBackOff) (T, error),
) (T, error) {
	rlb := NewRateLimitBackOff(logger)

	return backoff.Retry(
		ctx,
		func() (T, error) {
			return operation(&rlb)
		},
		backoff.WithMaxTries(uint(maxRetries)),
		backoff.WithBackOff(&rlb),
	)
}

func checkRateLimit(resp *github.Response, rlb *RateLimitBackOff) error {
	if resp == nil || resp.Rate.Used < resp.Rate.Limit {
		return nil
	}

	rlb.ReleaseAt(resp.Rate.Reset.Time)

	return ErrRateLimitExceeded
}

func githubError(message string, resp *github.Response, rlb *RateLimitBackOff, err error) error {
	if rlErr := checkRateLimit(resp, rlb); rlErr != nil {
		return fmt.Errorf("%s: %w", message, errors.Join(err, rlErr))
	}

	return fmt.Errorf("%s: %w", message, err)
}

func (a *Alert) ensureGitHubIssue(ctx context.Context, alert AlertData) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, GitHubTimeout)
	defer cancel()

	issue, found, err := a.findOpenIssue(ctx, alert.ID)
	if err != nil {
		a.logger.Warn("could not search for an existing GitHub issue", "err", err)
	} else if found {
		a.logger.Info("found existing GitHub issue for alert", "issue", issue.Number)

		return issue.URL, nil
	}

	return a.createGitHubIssue(ctx, alert)
}

func (a *Alert) findOpenIssue(ctx context.Context, fingerprint string) (trackedIssue, bool, error) {
	if a.owner == "" || a.repo == "" {
		return trackedIssue{}, false, ErrMissingRepository
	}

	query := fmt.Sprintf("repo:%s/%s is:issue is:open in:body %q", a.owner, a.repo, fingerprint)
	opts := &github.SearchOptions{PerPage: 10}

	result, err := retryGitHub(
		ctx,
		a.maxRetries,
		a.logger,
		func(rlb *RateLimitBackOff) (*github.IssuesSearchResult, error) {
			result, resp, err := a.client.Search.Issues(ctx, query, opts)
			if err != nil {
				return nil, githubError("error while searching issues", resp, rlb, err)
			}

			return result, nil
		},
	)
	if err != nil {
		return trackedIssue{}, false, err
	}

	for _, issue := range result.Issues {
		if issue == nil || !strings.Contains(issue.GetBody(), fingerprint) {
			continue
		}

		return trackedIssue{Number: issue.GetNumber(), URL: issue.GetHTMLURL()}, true, nil
	}

	return trackedIssue{}, false, nil
}

func (a *Alert) createGitHubIssue(ctx context.Context, alert AlertData) (string, error) {
	if a.owner == "" || a.repo == "" {
		return "", ErrMissingRepository
	}

	body := issueBody(alert)

	issueRequest := &github.IssueRequest{
		Title: new(alert.Title),
		Body:  new(body),
	}

	if len(alert.Labels) > 0 {
		issueRequest.Labels = new(alert.Labels)
	}

	if len(a.assignees) > 0 {
		issueRequest.Assignees = new(a.assignees)
	}

	issue, err := retryGitHub(
		ctx,
		a.maxRetries,
		a.logger,
		func(rlb *RateLimitBackOff) (*github.Issue, error) {
			issue, resp, err := a.client.Issues.Create(ctx, a.owner, a.repo, issueRequest)
			if err != nil {
				return nil, githubError("error while creating issue", resp, rlb, err)
			}

			return issue, nil
		},
	)
	if err != nil {
		return "", err
	}

	if issue == nil || issue.Number == nil {
		return "", ErrNoIssueNumber
	}

	return issue.GetHTMLURL(), nil
}

func (a *Alert) resolveGitHubIssue(ctx context.Context, alert AlertData) error {
	ctx, cancel := context.WithTimeout(ctx, GitHubTimeout)
	defer cancel()

	issue, found, err := a.findOpenIssue(ctx, alert.ID)
	if err != nil {
		return err
	}

	if !found {
		a.logger.Info("no open GitHub issue found for resolved alert")

		return nil
	}

	if err := a.commentGitHubIssue(ctx, issue.Number); err != nil {
		return err
	}

	if err := a.closeGitHubIssue(ctx, issue.Number); err != nil {
		return err
	}

	a.logger.Info("closed GitHub issue for resolved alert", "issue", issue.Number, "url", issue.URL)

	return nil
}

func (a *Alert) commentGitHubIssue(ctx context.Context, number int) error {
	comment := &github.IssueComment{Body: new(issueResolvedComment)}

	_, err := retryGitHub(
		ctx,
		a.maxRetries,
		a.logger,
		func(rlb *RateLimitBackOff) (*github.IssueComment, error) {
			comment, resp, err := a.client.Issues.CreateComment(ctx, a.owner, a.repo, number, comment)
			if err != nil {
				return nil, githubError("error while commenting issue", resp, rlb, err)
			}

			return comment, nil
		},
	)

	return err
}

func (a *Alert) closeGitHubIssue(ctx context.Context, number int) error {
	issueRequest := &github.IssueRequest{State: new(githubIssueStateClosed)}

	_, err := retryGitHub(
		ctx,
		a.maxRetries,
		a.logger,
		func(rlb *RateLimitBackOff) (*github.Issue, error) {
			issue, resp, err := a.client.Issues.Edit(ctx, a.owner, a.repo, number, issueRequest)
			if err != nil {
				return nil, githubError("error while closing issue", resp, rlb, err)
			}

			return issue, nil
		},
	)

	return err
}

func issueBody(alert AlertData) string {
	var builder strings.Builder

	if alert.Description != "" {
		builder.WriteString(alert.Description)
		builder.WriteString("\n\n")
	}

	fmt.Fprintf(&builder, "Fired at: %s\n", alert.Time.Format(time.RFC3339))

	if alert.Severity != "" {
		fmt.Fprintf(&builder, "Severity: %s\n", alert.Severity)
	}

	if alert.SourceURL != "" {
		fmt.Fprintf(&builder, "Grafana: %s\n", alert.SourceURL)
	}

	fmt.Fprintf(&builder, "Fingerprint: `%s`\n\n", alert.ID)
	fmt.Fprintf(&builder, "<details>\n%s\n</details>\n\n", alert.Details)
	fmt.Fprintf(&builder, "<!-- alert-fingerprint: %s -->\n", alert.ID)

	return builder.String()
}
