package bottin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"uuid"

	"github.com/teapotovh/teapot/lib/ldapsrv"
	ldap "github.com/teapotovh/teapot/lib/ldapsrv/goldap"
	"github.com/teapotovh/teapot/lib/wideevent"
	"github.com/teapotovh/teapot/service/bottin/store"
)

var (
	ErrHasChildren   = errors.New("has children")
	ErrNotFound      = errors.New("not found")
	ErrAlreadyExists = errors.New("already exists")
)

//nolint:gocyclo
func (server *Bottin) Add(ctx context.Context, state State, r ldap.AddRequest) (_ State, err error) {
	ctx, we, handle := wideevent.Start[AddWideEvent](ctx, "Add")
	defer func() { handle.End(err) }()

	dn, err := server.parseDN(string(r.Entry()), false)
	if err != nil {
		return state, fmt.Errorf("(%w) %w", ldapsrv.ErrInvalidDNSyntax, err)
	}

	we.DN = dn.String()

	// Check permissions
	attrList := []store.AttributeKey{}
	for _, attribute := range r.Attributes() {
		attrList = append(attrList, store.NewAttributeKey(string(attribute.Type_())))
	}

	we.Attributes = attrstostrs(attrList)

	if !server.acl.Check(ctx, state.User(), ActionAdd, dn, attrList) {
		return state, fmt.Errorf(
			"could not add %q: %w",
			dn,
			ldapsrv.ErrInsufficientAccessRights,
		)
	}

	// Check that object does not already exist
	exists, err := server.existsEntry(ctx, dn)
	if err != nil {
		return state, fmt.Errorf("(%w) %w", ldapsrv.ErrOperationsError, err)
	}

	if exists {
		return state, fmt.Errorf("(%w) %w", ldapsrv.ErrEntryAlreadyExists, ErrAlreadyExists)
	}

	// Check that parent object exists
	parentDN := dn.Parent()

	parentExists, err := server.existsEntry(ctx, parentDN)
	if err != nil {
		return state, fmt.Errorf("(%w) %w", ldapsrv.ErrOperationsError, err)
	}

	if !parentExists {
		return state, fmt.Errorf(
			"(%w) parent object with DN %q does not exist",
			ldapsrv.ErrNoSuchObject,
			parentDN)
	}

	// Check attributes
	attrs := make(store.Attributes)

	for _, attribute := range r.Attributes() {
		key := store.NewAttributeKey(string(attribute.Type_()))

		vals := []string{}
		for _, val := range attribute.Vals() {
			vals = append(vals, string(val))
		}

		// Fail if they are trying to write memberOf, we manage this ourselves
		err = canUpdateAttribute(key)
		if err != nil {
			return state, fmt.Errorf("(%w) %w", ldapsrv.ErrObjectClassViolation, err)
		}

		if key.EqualFold(AttrMember) {
			// Rewrite values to canonical DN syntax
			memberVal, err := server.canonicalMembers(vals)
			if err != nil {
				return state, fmt.Errorf("(%w) %w", ldapsrv.ErrInvalidDNSyntax, err)
			}

			attrs[key] = memberVal
		} else {
			attrs[key] = append(attrs[key], vals...)
		}
	}

	if len(attrs.Get(AttrObjectClass)) == 0 {
		attrs[AttrObjectClass] = store.AttributeValue{"top"}
	}

	// Write system attributes
	attrs[AttrCreatorsName] = []string{state.User().user}
	attrs[AttrCreateTimestamp] = []string{genTimestamp()}
	attrs[AttrEntryUUID] = []string{uuid.New().String()}

	tx, err := server.store.Begin(ctx)
	if err != nil {
		return state, fmt.Errorf("(%w) error while beginning transaction: %w", ldapsrv.ErrOperationsError, err)
	}

	defer rollbackOnError(ctx, tx, &err)

	// This ensures the dn[].Type attribute is set to the appropriate value
	entry := store.NewEntry(dn, attrs)
	if err = tx.Store(ctx, entry); err != nil {
		return state, fmt.Errorf("(%w) error while storing entry: %w", ldapsrv.ErrOperationsError, err)
	}

	// Update memberOf for all members of the new entry
	if err := server.syncMembership(ctx, tx, dn, nil, attrs); err != nil {
		return state, err
	}

	if err := tx.Commit(ctx); err != nil {
		return state, fmt.Errorf("(%w) could not commit transaction: %w", ldapsrv.ErrOperationsError, err)
	}

	return state, nil
}

func (server *Bottin) Del(ctx context.Context, state State, r ldap.DelRequest) (_ State, err error) {
	ctx, we, handle := wideevent.Start[DeleteWideEvent](ctx, "Delete")
	defer func() { handle.End(err) }()

	dn, err := server.parseDN(string(r), false)
	if err != nil {
		return state, fmt.Errorf("(%w) %w", ldapsrv.ErrInvalidDNSyntax, err)
	}

	we.DN = dn.String()

	// Check for delete permission
	if !server.acl.Check(ctx, state.User(), ActionDelete, dn, []store.AttributeKey{}) {
		return state, fmt.Errorf(
			"could not delete %q: %w",
			dn,
			ldapsrv.ErrInsufficientAccessRights,
		)
	}

	// Check that this LDAP entry exists and has no children
	entries, err := server.store.List(ctx, dn.Prefix())
	if err != nil {
		return state, fmt.Errorf(
			"(%w) error while fetching entry with DN %q from store: %w",
			ldapsrv.ErrOperationsError,
			dn.String(),
			err,
		)
	}

	if len(entries) == 0 {
		return state, fmt.Errorf("(%w) error fetching entry: %w", ldapsrv.ErrNoSuchObject, ErrNotFound)
	}

	for _, entry := range entries {
		if !entry.DN.Equal(dn) {
			return state, fmt.Errorf(
				"(%w) cannot delete %q: %w", ldapsrv.ErrNotAllowedOnNonLeaf, dn, ErrHasChildren)
		}
	}

	entry := entries[0]

	tx, err := server.store.Begin(ctx)
	if err != nil {
		return state, fmt.Errorf("(%w) error while beginning transaction: %w", ldapsrv.ErrOperationsError, err)
	}

	defer rollbackOnError(ctx, tx, &err)

	// Delete the LDAP entry
	if err = tx.Delete(ctx, dn); err != nil {
		return state, fmt.Errorf("(%w) error while deleting entry: %w", ldapsrv.ErrOperationsError, err)
	}

	// Remove the entry from the member and memberOf attributes of related entries
	if err := server.syncMembership(ctx, tx, dn, entry.Attributes, nil); err != nil {
		return state, err
	}

	if err := tx.Commit(ctx); err != nil {
		return state, fmt.Errorf("(%w) could not commit transaction: %w", ldapsrv.ErrOperationsError, err)
	}

	return state, nil
}

//nolint:gocyclo
func (server *Bottin) Modify(ctx context.Context, state State, r ldap.ModifyRequest) (_ State, err error) {
	ctx, we, handle := wideevent.Start[ModifyWideEvent](ctx, "Modify")
	defer func() { handle.End(err) }()

	dn, err := server.parseDN(string(r.Object()), false)
	if err != nil {
		return state, fmt.Errorf("(%w) %w", ldapsrv.ErrInvalidDNSyntax, err)
	}

	we.DN = dn.String()

	if len(r.Changes()) == 0 && !server.acl.Check(ctx, state.User(), ActionModify, dn, nil) {
		return state, fmt.Errorf(
			"cannot not modify %q: %w",
			dn,
			ldapsrv.ErrInsufficientAccessRights,
		)
	}

	// Check permissions for every attribute being changed
	for _, change := range r.Changes() {
		attr := store.NewAttributeKey(string(change.Modification().Type_()))
		if !server.acl.Check(ctx, state.User(), ActionModify, dn, []store.AttributeKey{attr}) {
			return state, fmt.Errorf(
				"cannot not modify attribute %q on %q: %w",
				attr,
				dn,
				ldapsrv.ErrInsufficientAccessRights,
			)
		}
	}

	prevEntry, err := server.getEntry(ctx, dn)
	if err != nil {
		return state, err
	}

	dnFirstComponent := prevEntry.DN[0]

	// Produce new entry values to be saved. Start from the previous entry
	// so attributes that are not part of the change list are preserved.
	attrs := maps.Clone(prevEntry.Attributes)

	// Rewrite existing member values to canonical form before comparing them
	if members, ok := attrs[AttrMember]; ok {
		canonical, err := server.canonicalMembers(members)
		if err != nil {
			return state, fmt.Errorf("(%w) %w", ldapsrv.ErrInvalidDNSyntax, err)
		}

		attrs[AttrMember] = canonical
	}

	for _, change := range r.Changes() {
		attr := store.NewAttributeKey(string(change.Modification().Type_()))

		changeValues := []string{}
		for _, v := range change.Modification().Vals() {
			changeValues = append(changeValues, string(v))
		}

		// If we already had an attribute with this name before,
		// make sure we are using the same lowercase/uppercase
		for prevAttr := range prevEntry.Attributes {
			if attr.EqualFold(prevAttr) {
				attr = prevAttr
				break
			}
		}

		// Check that this attribute is not system-managed thus restricted
		err = canUpdateAttribute(attr)
		if err != nil {
			return state, fmt.Errorf("(%w) %w", ldapsrv.ErrObjectClassViolation, err)
		}

		if attr.EqualFold(store.NewAttributeKey(dnFirstComponent.Type)) {
			return state, fmt.Errorf(
				"(%w) %q may not be changed as it is part of object path",
				ldapsrv.ErrObjectClassViolation,
				attr,
			)
		}

		// If we are changing ATTR_MEMBER, rewrite all values to canonical form
		if attr.EqualFold(AttrMember) {
			canonical, err := server.canonicalMembers(changeValues)
			if err != nil {
				return state, fmt.Errorf("(%w) %w", ldapsrv.ErrInvalidDNSyntax, err)
			}

			changeValues = canonical
		}

		// If we don't yet have a new value for this attr,
		// but one existed before, initialize entry[attr] to the old value
		// so that later on what we do is simply modify entry[attr] in place
		// (this allows to handle sequences of several changes on the same attr)
		if _, ok := attrs[attr]; !ok {
			if _, ok := prevEntry.Attributes[attr]; ok {
				attrs[attr] = prevEntry.Attributes[attr]
			}
		}

		// Apply effective modification on entry[attr]
		if change.Operation() == ldapsrv.ModifyRequestChangeOperationAdd {
			for _, val := range changeValues {
				if slices.Contains(attrs[attr], val) {
					continue
				}

				attrs[attr] = append(attrs[attr], val)
			}
		} else if change.Operation() == ldapsrv.ModifyRequestChangeOperationDelete {
			if len(changeValues) == 0 {
				attrs[attr] = store.AttributeValue{}
			} else {
				newList := make([]string, 0, len(attrs[attr]))

				for _, prevVal := range attrs[attr] {
					if !slices.Contains(changeValues, prevVal) {
						newList = append(newList, prevVal)
					}
				}

				attrs[attr] = newList
			}
		} else if change.Operation() == ldapsrv.ModifyRequestChangeOperationReplace {
			attrs[attr] = changeValues
		}
	}

	for k, v := range attrs {
		if k.EqualFold(AttrObjectClass) && len(v) == 0 {
			return state, fmt.Errorf(
				"(%w) cannot remove all objectclass values", ldapsrv.ErrInsufficientAccessRights)
		}
	}

	// Now, the modification has been processed and accepted and we want to commit it
	attrs[AttrModifiersName] = []string{state.User().user}
	attrs[AttrModifyTimestamp] = []string{genTimestamp()}

	tx, err := server.store.Begin(ctx)
	if err != nil {
		return state, fmt.Errorf("(%w) error while beginning transaction: %w", ldapsrv.ErrOperationsError, err)
	}

	defer rollbackOnError(ctx, tx, &err)

	// Save the edited values
	entry := store.NewEntry(prevEntry.DN, attrs)
	if err = tx.Store(ctx, entry); err != nil {
		return state, fmt.Errorf("(%w) error while storing updated entry: %w", ldapsrv.ErrOperationsError, err)
	}

	// Update memberOf for added members and removed members
	if err := server.syncMembership(ctx, tx, dn, prevEntry.Attributes, attrs); err != nil {
		return state, err
	}

	if err := tx.Commit(ctx); err != nil {
		return state, fmt.Errorf("(%w) could not commit transaction: %w", ldapsrv.ErrOperationsError, err)
	}

	return state, nil
}

//nolint:gocyclo
func (server *Bottin) ModifyDN(ctx context.Context, state State, r ldap.ModifyDNRequest) (_ State, err error) {
	ctx, we, handle := wideevent.Start[ModifyDNWideEvent](ctx, "ModifyDN")
	defer func() { handle.End(err) }()

	dn, err := server.parseDN(string(r.Entry()), false)
	if err != nil {
		return state, fmt.Errorf("(%w) %w", ldapsrv.ErrInvalidDNSyntax, err)
	}

	we.DN = dn.String()

	if dn.Equal(server.baseDN) {
		return state, fmt.Errorf("(%w) cannot rename the base entry", ldapsrv.ErrUnwillingToPerform)
	}

	newRDN, err := store.ParseDN(string(r.NewRDN()))
	if err != nil {
		return state, fmt.Errorf("(%w) %w", ldapsrv.ErrInvalidDNSyntax, err)
	}

	if len(newRDN) != 1 {
		return state, fmt.Errorf("(%w) invalid new RDN %q", ldapsrv.ErrInvalidDNSyntax, r.NewRDN())
	}

	newComponent := newRDN[0]

	parent := dn.Parent()

	if superior := r.NewSuperior(); superior != nil {
		parent, err = server.parseDN(string(*superior), false)
		if err != nil {
			return state, fmt.Errorf("(%w) %w", ldapsrv.ErrInvalidDNSyntax, err)
		}
	}

	if dn.Prefix().IsPrefixOf(parent.Prefix()) {
		return state, fmt.Errorf("(%w) cannot move an entry below itself", ldapsrv.ErrUnwillingToPerform)
	}

	newDN := parent.Sub(newComponent)

	we.NewDN = newDN.String()

	if !server.acl.Check(ctx, state.User(), ActionModify, dn, []store.AttributeKey{}) {
		return state, fmt.Errorf("cannot modify %q: %w", dn, ldapsrv.ErrInsufficientAccessRights)
	}

	if !server.acl.Check(ctx, state.User(), ActionDelete, dn, []store.AttributeKey{}) {
		return state, fmt.Errorf("cannot delete %q: %w", dn, ldapsrv.ErrInsufficientAccessRights)
	}

	if !server.acl.Check(ctx, state.User(), ActionAdd, newDN, []store.AttributeKey{}) {
		return state, fmt.Errorf("cannot add %q: %w", newDN, ldapsrv.ErrInsufficientAccessRights)
	}

	prevEntry, err := server.getEntry(ctx, dn)
	if err != nil {
		return state, err
	}

	children, err := server.store.List(ctx, dn.Prefix())
	if err != nil {
		return state, fmt.Errorf("(%w) error while listing children: %w", ldapsrv.ErrOperationsError, err)
	}

	if len(children) != 1 {
		return state, fmt.Errorf("(%w) %q: %w", ldapsrv.ErrNotAllowedOnNonLeaf, dn, ErrHasChildren)
	}

	exists, err := server.existsEntry(ctx, newDN)
	if err != nil {
		return state, fmt.Errorf("(%w) %w", ldapsrv.ErrOperationsError, err)
	}

	if exists {
		return state, fmt.Errorf("(%w) %w", ldapsrv.ErrEntryAlreadyExists, ErrAlreadyExists)
	}

	parentExists, err := server.existsEntry(ctx, parent)
	if err != nil {
		return state, fmt.Errorf("(%w) %w", ldapsrv.ErrOperationsError, err)
	}

	if !parentExists {
		return state, fmt.Errorf(
			"(%w) parent object with DN %q does not exist",
			ldapsrv.ErrNoSuchObject,
			parent,
		)
	}

	attrs := maps.Clone(prevEntry.Attributes)
	oldRDN := prevEntry.DN[0]
	oldKey := store.NewAttributeKey(oldRDN.Type)
	newKey := store.NewAttributeKey(newComponent.Type)

	if r.DeleteOldRDN() {
		values := slices.DeleteFunc(attrs[oldKey], func(value string) bool {
			return strings.EqualFold(value, oldRDN.Value)
		})

		if len(values) == 0 {
			delete(attrs, oldKey)
		} else {
			attrs[oldKey] = values
		}
	}

	values := attrs[newKey]
	if !store.ContainsFold(values, newComponent.Value) {
		values = append(values, newComponent.Value)
	}

	attrs[newKey] = values
	attrs[AttrModifiersName] = store.AttributeValue{state.User().user}
	attrs[AttrModifyTimestamp] = store.AttributeValue{genTimestamp()}

	tx, err := server.store.Begin(ctx)
	if err != nil {
		return state, fmt.Errorf("(%w) error while beginning transaction: %w", ldapsrv.ErrOperationsError, err)
	}

	defer rollbackOnError(ctx, tx, &err)

	if err := tx.Store(ctx, store.Entry{DN: newDN, Attributes: attrs}); err != nil {
		return state, fmt.Errorf("(%w) error while storing renamed entry: %w", ldapsrv.ErrOperationsError, err)
	}

	if err := server.renameReferences(ctx, tx, dn, newDN); err != nil {
		return state, fmt.Errorf("(%w) error while updating references: %w", ldapsrv.ErrOperationsError, err)
	}

	if err := tx.Delete(ctx, dn); err != nil {
		return state, fmt.Errorf("(%w) error while deleting old entry: %w", ldapsrv.ErrOperationsError, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return state, fmt.Errorf("(%w) could not commit transaction: %w", ldapsrv.ErrOperationsError, err)
	}

	return state, nil
}

func (server *Bottin) renameReferences(
	ctx context.Context,
	tx store.Transaction,
	oldDN store.DN,
	newDN store.DN,
) error {
	entries, err := server.store.List(ctx, server.baseDN.Prefix())
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if entry.DN.Equal(oldDN) {
			continue
		}

		attrs := maps.Clone(entry.Attributes)
		changed := false

		// Member values are stored as canonical DNs.
		for _, attr := range []store.AttributeKey{AttrMember, AttrMemberOf} {
			values, ok := attrs[attr]
			if !ok {
				continue
			}

			for i, value := range values {
				if strings.EqualFold(value, oldDN.String()) {
					values[i] = newDN.String()
					changed = true
				}
			}

			attrs[attr] = values
		}

		if !changed {
			continue
		}

		if err := tx.Store(ctx, store.Entry{DN: entry.DN, Attributes: attrs}); err != nil {
			return err
		}
	}

	return nil
}
