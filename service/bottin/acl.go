package bottin

import (
	"context"
	"fmt"
	"strings"

	"github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
	fileadapter "github.com/casbin/casbin/v3/persist/file-adapter"

	"github.com/teapotovh/teapot/lib/wideevent"
	"github.com/teapotovh/teapot/service/bottin/store"

	_ "embed"
)

//go:embed acl_model.conf
var aclModel string

const wildcardAttr = "*"

type Action string

const (
	ActionBind   Action = "bind"
	ActionRead   Action = "read"
	ActionAdd    Action = "add"
	ActionModify Action = "modify"
	ActionDelete Action = "delete"
)

type User struct {
	user   string
	groups []string
}

type ACL struct {
	enforcer *casbin.SyncedEnforcer
}

func newACL(policyFile string) (*ACL, error) {
	m, err := model.NewModelFromString(aclModel)
	if err != nil {
		return nil, fmt.Errorf("could not parse ACL model: %w", err)
	}

	enforcer, err := casbin.NewSyncedEnforcer(m, fileadapter.NewAdapter(policyFile))
	if err != nil {
		return nil, fmt.Errorf("could not load ACL policy %q: %w", policyFile, err)
	}

	return &ACL{enforcer: enforcer}, nil
}

func (acl *ACL) Check(
	ctx context.Context,
	login User,
	action Action,
	target store.DN,
	attributes []store.AttributeKey,
) bool {
	_, we, handle := wideevent.Start[ACLCheckWideEvent](ctx, "ACLCheck")

	var err error

	defer func() {
		if err != nil {
			we.ACLError = err.Error()
		}

		handle.End(err)
	}()

	we.User = login.user
	we.Action = string(action)
	we.Target = target.String()
	we.Attributes = attrstostrs(attributes)

	sub := strings.ToLower(login.user)
	obj := strings.ToLower(target.String())
	self := sub != "" && obj == sub

	groups := make([]any, len(login.groups))
	for i, group := range login.groups {
		groups[i] = strings.ToLower(group)
	}

	attrs := we.Attributes
	if len(attrs) == 0 {
		attrs = []string{wildcardAttr}
	}

	for _, attr := range attrs {
		var allowed bool

		allowed, err = acl.enforcer.Enforce(
			sub,
			groups,
			obj,
			strings.ToLower(string(action)),
			strings.ToLower(attr),
			self,
		)
		we.Allowed = allowed

		if err != nil {
			err = fmt.Errorf("could not enforce ACL: %w", err)

			return false
		}

		if !allowed {
			return false
		}
	}

	return true
}
