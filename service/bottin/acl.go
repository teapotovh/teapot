package bottin

import (
	"context"
	"errors"
	"fmt"
	"path"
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

var (
	// ErrInvalidArgCount is returned when a matcher function gets the wrong number of arguments.
	ErrInvalidArgCount = errors.New("invalid number of arguments")
	// ErrInvalidArgType is returned when a matcher function argument is not a string.
	ErrInvalidArgType = errors.New("argument is not a string")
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

	enforcer.AddFunction("matchFold", pairFunc(matchFold))
	enforcer.AddFunction("groupMatch", pairFunc(groupMatch))
	enforcer.AddFunction("targetMatch", func(args ...any) (any, error) {
		values, err := stringArgs(args, 3)
		if err != nil {
			return false, err
		}

		return targetMatch(values[0], values[1], values[2]), nil
	})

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

	defer func() { handle.End(err) }()

	we.User = login.user
	we.Action = string(action)
	we.Target = target.String()
	we.Attributes = attrstostrs(attributes)

	attrs := we.Attributes
	if len(attrs) == 0 {
		attrs = []string{wildcardAttr}
	}

	groups := strings.Join(login.groups, " ")

	for _, attr := range attrs {
		var allowed bool

		allowed, err = acl.enforcer.Enforce(
			login.user,
			groups,
			target.String(),
			string(action),
			attr,
		)
		we.Allowed = allowed

		if err != nil {
			err = fmt.Errorf("could not enforce ACL: %w", err)
			we.Error = err.Error()

			return false
		}

		if !allowed {
			return false
		}
	}

	return true
}

func pairFunc(fn func(string, string) bool) func(args ...any) (any, error) {
	return func(args ...any) (any, error) {
		values, err := stringArgs(args, 2)
		if err != nil {
			return false, err
		}

		return fn(values[0], values[1]), nil
	}
}

func stringArgs(args []any, count int) ([]string, error) {
	if len(args) != count {
		return nil, fmt.Errorf("%w: expected %d, got %d", ErrInvalidArgCount, count, len(args))
	}

	values := make([]string, count)

	for i, arg := range args {
		value, ok := arg.(string)
		if !ok {
			return nil, fmt.Errorf("%w: argument %d", ErrInvalidArgType, i)
		}

		values[i] = value
	}

	return values, nil
}

func matchFold(value, pattern string) bool {
	ok, err := path.Match(strings.ToLower(pattern), strings.ToLower(value))
	return err == nil && ok
}

func groupMatch(groups, required string) bool {
	requiredGroups := strings.Fields(required)
	if len(requiredGroups) == 0 {
		return true
	}

	loginGroups := strings.Fields(groups)

	for _, pattern := range requiredGroups {
		found := false

		for _, group := range loginGroups {
			if matchFold(group, pattern) {
				found = true
				break
			}
		}

		if !found {
			return false
		}
	}

	return true
}

func targetMatch(target, sub, pattern string) bool {
	if matchFold(target, pattern) {
		return true
	}

	if sub != "" && len(target) >= len(sub) && strings.EqualFold(target[len(target)-len(sub):], sub) {
		return matchFold(target[:len(target)-len(sub)]+"SELF", pattern)
	}

	return false
}
