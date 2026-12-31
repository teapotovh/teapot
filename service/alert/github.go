package alert

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/go-github/v81/github"

	"github.com/teapotovh/teapot/lib/wideevent"
)

const (
	GitHubTimeout        = 30 * time.Second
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

func githubError(message string, resp *github.Response, err error) error {
	if resp != nil && resp.Rate.Limit > 0 && resp.Rate.Used >= resp.Rate.Limit {
		return fmt.Errorf("%s: %w", message, errors.Join(err, ErrRateLimitExceeded))
	}

	return fmt.Errorf("%s: %w", message, err)
}

func (a *Alert) ensureGitHubIssue(
	ctx context.Context,
	alert AlertData,
) (issue trackedIssue, created bool, err error) {
	ctx, we, handle := wideevent.Start[GitHubWideEvent](ctx, "GitHubIssue")
	defer func() { handle.End(err) }()

	we.Action = GitHubActionEnsure
	we.AlertID = alert.ID

	ctx, cancel := context.WithTimeout(ctx, GitHubTimeout)
	defer cancel()

	foundIssue, found, findErr := a.findOpenIssue(ctx, alert.ID)
	if findErr == nil && found {
		we.IssueNumber = foundIssue.Number
		we.IssueURL = foundIssue.URL
		we.Outcome = GitHubOutcomeReused

		return foundIssue, false, nil
	}

	issue, err = a.createGitHubIssue(ctx, alert)
	if err != nil {
		return trackedIssue{}, false, err
	}

	we.IssueNumber = issue.Number
	we.IssueURL = issue.URL
	we.Outcome = GitHubOutcomeCreated

	return issue, true, nil
}

func (a *Alert) findOpenIssue(ctx context.Context, fingerprint string) (trackedIssue, bool, error) {
	if a.owner == "" || a.repo == "" {
		return trackedIssue{}, false, ErrMissingRepository
	}

	query := fmt.Sprintf("repo:%s/%s is:issue is:open in:body %q", a.owner, a.repo, fingerprint)
	opts := &github.SearchOptions{PerPage: 10}

	result, err := retry(ctx, a.maxRetries, func() (*github.IssuesSearchResult, error) {
		result, resp, err := a.client.Search.Issues(ctx, query, opts)
		if err != nil {
			return nil, githubError("error while searching issues", resp, err)
		}

		return result, nil
	})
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

func (a *Alert) createGitHubIssue(ctx context.Context, alert AlertData) (trackedIssue, error) {
	if a.owner == "" || a.repo == "" {
		return trackedIssue{}, ErrMissingRepository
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

	issue, err := retry(ctx, a.maxRetries, func() (*github.Issue, error) {
		issue, resp, err := a.client.Issues.Create(ctx, a.owner, a.repo, issueRequest)
		if err != nil {
			return nil, githubError("error while creating issue", resp, err)
		}

		return issue, nil
	})
	if err != nil {
		return trackedIssue{}, err
	}

	if issue == nil || issue.Number == nil {
		return trackedIssue{}, ErrNoIssueNumber
	}

	return trackedIssue{Number: issue.GetNumber(), URL: issue.GetHTMLURL()}, nil
}

func (a *Alert) resolveGitHubIssue(
	ctx context.Context,
	alert AlertData,
) (issue trackedIssue, found bool, err error) {
	ctx, we, handle := wideevent.Start[GitHubWideEvent](ctx, "GitHubIssue")
	defer func() { handle.End(err) }()

	we.Action = GitHubActionResolve
	we.AlertID = alert.ID

	ctx, cancel := context.WithTimeout(ctx, GitHubTimeout)
	defer cancel()

	issue, found, err = a.findOpenIssue(ctx, alert.ID)
	if err != nil {
		return trackedIssue{}, false, err
	}

	if !found {
		we.Outcome = GitHubOutcomeNotFound

		return trackedIssue{}, false, nil
	}

	we.IssueNumber = issue.Number
	we.IssueURL = issue.URL

	if err := a.commentGitHubIssue(ctx, issue.Number); err != nil {
		return issue, true, err
	}

	if err := a.closeGitHubIssue(ctx, issue.Number); err != nil {
		return issue, true, err
	}

	we.Outcome = GitHubOutcomeResolved

	return issue, true, nil
}

func (a *Alert) commentGitHubIssue(ctx context.Context, number int) error {
	comment := &github.IssueComment{Body: new(issueResolvedComment)}

	_, err := retry(ctx, a.maxRetries, func() (*github.IssueComment, error) {
		comment, resp, err := a.client.Issues.CreateComment(ctx, a.owner, a.repo, number, comment)
		if err != nil {
			return nil, githubError("error while commenting issue", resp, err)
		}

		return comment, nil
	})

	return err
}

func (a *Alert) closeGitHubIssue(ctx context.Context, number int) error {
	issueRequest := &github.IssueRequest{State: new(githubIssueStateClosed)}

	_, err := retry(ctx, a.maxRetries, func() (*github.Issue, error) {
		issue, resp, err := a.client.Issues.Edit(ctx, a.owner, a.repo, number, issueRequest)
		if err != nil {
			return nil, githubError("error while closing issue", resp, err)
		}

		return issue, nil
	})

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
