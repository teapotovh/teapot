package bottin

import "github.com/teapotovh/teapot/lib/wideevent"

type ACLCheckWideEvent struct {
	wideevent.AlwaysEmit

	User       string
	Action     string
	Target     string
	Attributes []string
	Allowed    bool
	ACLError   string
}

func (e *ACLCheckWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type BindWideEvent struct {
	wideevent.AlwaysEmit

	DN      string
	User    string
	Matched bool
}

func (e *BindWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type PasswordModifyWideEvent struct {
	wideevent.AlwaysEmit

	DN string
}

func (e *PasswordModifyWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type CompareWideEvent struct {
	wideevent.AlwaysEmit

	DN        string
	Attribute string
	Expected  string
	Matched   bool
}

func (e *CompareWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type SearchWideEvent struct {
	wideevent.AlwaysEmit

	Base       string
	Filter     string
	Attributes []string
	TimeLimit  int32
	Results    int
}

func (e *SearchWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type AddWideEvent struct {
	wideevent.AlwaysEmit

	DN         string
	Attributes []string
}

func (e *AddWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type DeleteWideEvent struct {
	wideevent.AlwaysEmit

	DN string
}

func (e *DeleteWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type ModifyWideEvent struct {
	wideevent.AlwaysEmit

	DN string
}

func (e *ModifyWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type ModifyDNWideEvent struct {
	wideevent.AlwaysEmit

	DN    string
	NewDN string
}

func (e *ModifyDNWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type InitializeWideEvent struct {
	BaseEntry bool
	RootDSE   bool
}

func (e *InitializeWideEvent) Emit() bool { return e.BaseEntry || e.RootDSE }

func (e *InitializeWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
