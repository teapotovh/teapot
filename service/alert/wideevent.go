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

	DispatchOutcomeForwarded = "forwarded"
	DispatchOutcomeIgnored   = "ignored"

	GitHubActionEnsure  = "ensure"
	GitHubActionResolve = "resolve"

	GitHubOutcomeCreated  = "created"
	GitHubOutcomeReused   = "reused"
	GitHubOutcomeResolved = "resolved"
	GitHubOutcomeNotFound = "not_found"
)

type GitHubWideEvent struct {
	wideevent.AlwaysEmit

	Action      string
	AlertID     string
	IssueNumber int
	IssueURL    string
	Outcome     string
}

func (e *GitHubWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type NtfyWideEvent struct {
	wideevent.AlwaysEmit

	AlertID  string
	Title    string
	Severity string
	IssueURL string
}

func (e *NtfyWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type AlertDispatchWideEvent struct {
	wideevent.AlwaysEmit

	AlertID   string
	Title     string
	Severity  string
	SourceURL string
	Labels    []string
	Resolved  bool
	Outcome   string
}

func (e *AlertDispatchWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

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
