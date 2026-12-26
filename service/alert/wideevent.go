package alert

import "github.com/teapotovh/teapot/lib/wideevent"

const (
	OutcomeIssueCreated = "issue_created"
	OutcomeIssueReused  = "issue_reused"
	OutcomeResolved     = "resolved"
	OutcomeNoIssue      = "no_issue"
	OutcomeGitHubOnly   = "github_only"
	OutcomeNtfyOnly     = "ntfy_only"
	OutcomeFailed       = "failed"
)

type AlertWideEvent struct {
	wideevent.AlwaysEmit

	AlertID     string
	Title       string
	Severity    string
	SourceURL   string
	Labels      []string
	Resolved    bool
	Outcome     string
	IssueNumber int
	IssueURL    string
	GitHubError string
	NtfyError   string
}

func (e *AlertWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
