package bottin

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/teapotovh/teapot/lib/ldapsrv"
	ldap "github.com/teapotovh/teapot/lib/ldapsrv/goldap"
	"github.com/teapotovh/teapot/lib/wideevent"
	"github.com/teapotovh/teapot/service/bottin/store"
)

var (
	ErrUnsupportedFilter = errors.New("unsupported filter")
)

func (server *Bottin) getEntry(ctx context.Context, dn store.DN) (*store.Entry, error) {
	entry, err := server.store.Get(ctx, dn.Prefix())
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf(
			"(%w) error while fetching entry %q: %w",
			ldapsrv.ErrNoSuchObject,
			dn.String(),
			ErrNotFound,
		)
	}

	if err != nil {
		return nil, fmt.Errorf(
			"(%w) error while fetching entry with DN %q from store: %w",
			ldapsrv.ErrOperationsError,
			dn.String(),
			err,
		)
	}

	return &entry, nil
}

func (server *Bottin) existsEntry(ctx context.Context, dn store.DN) (bool, error) {
	_, err := server.store.Get(ctx, dn.Prefix())
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("error while checking if entry with DN %q exists: %w", dn.String(), err)
	}

	return true, nil
}

func (server *Bottin) Compare(ctx context.Context, state State, r ldap.CompareRequest) (_ bool, _ State, err error) {
	ctx, we, handle := wideevent.Start[CompareWideEvent](ctx, "Compare")
	defer func() { handle.End(err) }()

	attr := store.NewAttributeKey(string(r.Ava().AttributeDesc()))
	expected := string(r.Ava().AssertionValue())

	dn, err := server.parseDN(string(r.Entry()), false)
	if err != nil {
		return false, state, fmt.Errorf("(%w) %w", ldapsrv.ErrInvalidDNSyntax, err)
	}

	we.DN = dn.String()
	we.Attribute = string(attr)
	we.Expected = expected

	// Check permissions
	if !server.acl.Check(ctx, state.User(), ActionRead, dn, []store.AttributeKey{attr}) {
		return false, state, fmt.Errorf(
			"could not read %q: %w",
			dn,
			ldapsrv.ErrInsufficientAccessRights,
		)
	}

	entry, err := server.getEntry(ctx, dn)
	if err != nil {
		return false, state, err
	}

	values := entry.Get(attr)
	for _, v := range values {
		if valueMatch(attr, v, expected) {
			we.Matched = true

			return true, state, nil
		}
	}

	return false, state, nil
}

//nolint:all
func (server *Bottin) Search(ctx context.Context, state State, r ldap.SearchRequest) (
	_ []ldap.SearchResultEntry,
	_ State,
	err error,
) {
	ctx, we, handle := wideevent.Start[SearchWideEvent](ctx, "Search")
	defer func() { handle.End(err) }()

	baseObject, err := server.parseDN(string(r.BaseObject()), true)
	if err != nil {
		return nil, state, fmt.Errorf("(%w) %w", ldapsrv.ErrInvalidDNSyntax, err)
	}

	we.Base = baseObject.String()
	we.Filter = r.FilterString()
	we.TimeLimit = int32(r.TimeLimit())

	for _, attr := range r.Attributes() {
		we.Attributes = append(we.Attributes, string(attr))
	}

	if baseObject.Level() == 0 && r.Scope() != ldap.SearchRequestScopeBaseObject {
		return nil, state, nil
	}

	if !server.acl.Check(ctx, state.User(), ActionRead, baseObject, []store.AttributeKey{}) {
		return nil, state, fmt.Errorf(
			"could not read %q: %w",
			baseObject,
			ldapsrv.ErrInsufficientAccessRights,
		)
	}

	baseObjectLevel := baseObject.Level()

	var entries []store.Entry
	if r.Scope() == ldap.SearchRequestScopeBaseObject {
		entry, err := server.store.Get(ctx, baseObject.Prefix())
		if err == nil {
			entries = []store.Entry{entry}
		} else if !errors.Is(err, store.ErrNotFound) {
			return nil, state, fmt.Errorf("(%w), error while getting object: %w", ldapsrv.ErrOperationsError, err)
		}
	} else {
		entries, err = server.store.List(ctx, baseObject.Prefix())
		if err != nil {
			return nil, state, fmt.Errorf("(%w), error while listing objects: %w", ldapsrv.ErrOperationsError, err)
		}
	}

	var results []ldap.SearchResultEntry
	for _, entry := range entries {
		if r.Scope() == ldap.SearchRequestScopeBaseObject {
			if !entry.DN.Equal(baseObject) {
				continue
			}
		} else if r.Scope() == ldap.SearchRequestSingleLevel {
			if entry.DN.Level() != baseObjectLevel+1 {
				continue
			}
		}
		// Filter out if we don't match requested filter
		matched, err := applyFilter(entry, r.Filter())
		if err != nil {
			return nil, state, fmt.Errorf(
				"(%w), error while applying filter %q on %q: %w",
				ldapsrv.ErrUnwillingToPerform,
				r.Filter(),
				entry.DN.String(),
				err,
			)
		}
		if !matched {
			continue
		}

		// Filter out if user is not allowed to read this
		if !server.acl.Check(ctx, state.User(), ActionRead, entry.DN, []store.AttributeKey{}) {
			continue
		}

		e := ldapsrv.NewSearchResultEntry(entry.DN.String())
		for attr, val := range entry.Attributes {
			// If attribute is not in request, exclude it from returned entry
			if len(r.Attributes()) > 0 {
				found := false
				for _, requested := range r.Attributes() {
					if string(requested) == "1.1" && len(r.Attributes()) == 1 {
						found = false
						break
					}
					if (string(requested) == "*" && !isOperationalAttribute(attr)) ||
						(string(requested) == "+" && isOperationalAttribute(attr)) ||
						strings.EqualFold(string(requested), string(attr)) {
						found = true
						break
					}
				}
				if !found {
					continue
				}
			}

			// If we are not allowed to read attribute, exclude it from returned entry
			if !server.acl.Check(ctx, state.User(), ActionRead, entry.DN, []store.AttributeKey{attr}) {
				continue
			}

			// Send result
			resultVals := []ldap.AttributeValue{}
			for _, v := range val {
				resultVals = append(resultVals, ldap.AttributeValue(v))
			}
			e.AddAttribute(ldap.AttributeDescription(attr), resultVals...)
		}

		results = append(results, e)
	}

	we.Results = len(results)

	return results, state, nil
}

//nolint:gocyclo
func applyFilter(entry store.Entry, filter ldap.Filter) (bool, error) {
	if fAnd, ok := filter.(ldap.FilterAnd); ok {
		for _, cond := range fAnd {
			res, err := applyFilter(entry, cond)
			if err != nil {
				return false, err
			}

			if !res {
				return false, nil
			}
		}

		return true, nil
	} else if fOr, ok := filter.(ldap.FilterOr); ok {
		for _, cond := range fOr {
			res, err := applyFilter(entry, cond)
			if err != nil {
				return false, err
			}

			if res {
				return true, nil
			}
		}

		return false, nil
	} else if fNot, ok := filter.(ldap.FilterNot); ok {
		res, err := applyFilter(entry, fNot.Filter)
		if err != nil {
			return false, err
		}

		return !res, nil
	} else if fPresent, ok := filter.(ldap.FilterPresent); ok {
		what := string(fPresent)
		// Case insensitive search
		for desc, values := range entry.Attributes {
			if strings.EqualFold(what, string(desc)) {
				return len(values) > 0, nil
			}
		}

		return false, nil
	} else if fEquality, ok := filter.(ldap.FilterEqualityMatch); ok {
		desc := string(fEquality.AttributeDesc())
		target := string(fEquality.AssertionValue())
		// Case insensitive attribute search
		for entryDesc, value := range entry.Attributes {
			if strings.EqualFold(string(entryDesc), desc) {
				for _, val := range value {
					if valueMatch(entryDesc, val, target) {
						return true, nil
					}
				}

				return false, nil
			}
		}

		return false, nil
	} else {
		return false, fmt.Errorf(
			"error while applying filter %#v (of type %T): %w",
			filter,
			filter,
			ErrUnsupportedFilter,
		)
	}
}
