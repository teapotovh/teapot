package bottin

import (
	"context"
	"fmt"

	"github.com/teapotovh/teapot/lib/ldapsrv"
	"github.com/teapotovh/teapot/service/bottin/store"
)

// canonicalMembers rewrites member values to canonical DN syntax and removes
// duplicates.
func (server *Bottin) canonicalMembers(values []string) (store.AttributeValue, error) {
	members := store.AttributeValue{}

	for _, value := range values {
		member, err := server.parseDN(value, false)
		if err != nil {
			return nil, err
		}

		if !store.ContainsFold(members, member.String()) {
			members = append(members, member.String())
		}
	}

	return members, nil
}

// syncMembership updates member and memberOf for the values that changed
// between oldAttrs and newAttrs on the entry dn.
func (server *Bottin) syncMembership(
	ctx context.Context,
	tx store.Transaction,
	dn store.DN,
	oldAttrs, newAttrs store.Attributes,
) error {
	if err := server.syncMemberList(
		ctx,
		tx,
		dn,
		oldAttrs.Get(AttrMember),
		newAttrs.Get(AttrMember),
		AttrMemberOf,
		true,
	); err != nil {
		return err
	}

	return server.syncMemberList(ctx, tx, dn, oldAttrs.Get(AttrMemberOf), newAttrs.Get(AttrMemberOf), AttrMember, false)
}

// syncMemberList adds or removes dn from the reverse attribute of each entry
// that was added to or removed from values. New members must exist when
// checkExists is true.
func (server *Bottin) syncMemberList(
	ctx context.Context,
	tx store.Transaction,
	dn store.DN,
	oldValues, newValues []string,
	reverseAttr store.AttributeKey,
	checkExists bool,
) error {
	for _, value := range newValues {
		if store.ContainsFold(oldValues, value) {
			continue
		}

		entry, err := server.parseDN(value, false)
		if err != nil {
			return fmt.Errorf("(%w) %w", ldapsrv.ErrInvalidDNSyntax, err)
		}

		if checkExists {
			exists, err := server.existsEntry(ctx, entry)
			if err != nil {
				return fmt.Errorf("(%w) %w", ldapsrv.ErrOperationsError, err)
			}

			if !exists {
				return fmt.Errorf(
					"(%w) cannot add member %q, it does not exist",
					ldapsrv.ErrNoSuchObject,
					entry,
				)
			}
		}

		if err := server.setMembership(ctx, tx, reverseAttr, entry, dn, true); err != nil {
			return fmt.Errorf("(%w) error while updating membership: %w", ldapsrv.ErrOperationsError, err)
		}
	}

	for _, value := range oldValues {
		if store.ContainsFold(newValues, value) {
			continue
		}

		entry, err := server.parseDN(value, false)
		if err != nil {
			return fmt.Errorf("(%w) %w", ldapsrv.ErrInvalidDNSyntax, err)
		}

		if err := server.setMembership(ctx, tx, reverseAttr, entry, dn, false); err != nil {
			return fmt.Errorf("(%w) error while updating membership: %w", ldapsrv.ErrOperationsError, err)
		}
	}

	return nil
}

// setMembership adds value to the membership attribute of entry when present is
// true, and removes it otherwise.
func (server *Bottin) setMembership(
	ctx context.Context,
	tx store.Transaction,
	attr store.AttributeKey,
	entry store.DN,
	value store.DN,
	present bool,
) error {
	entity, err := server.getEntry(ctx, entry)
	if err != nil {
		return fmt.Errorf("error while fetching membership %s value: %w", attr, err)
	}

	membership := entity.Get(attr)
	values := make([]string, 0, len(membership)+1)
	found := false

	for _, current := range membership {
		currentDN, err := server.parseDN(current, false)
		if err != nil {
			return fmt.Errorf("error while parsing membership %s value: %w", attr, err)
		}

		if currentDN.Equal(value) {
			found = true

			if !present {
				continue
			}
		}

		values = append(values, currentDN.String())
	}

	if present && !found {
		values = append(values, value.String())
	}

	if present == found {
		return nil
	}

	entity.Attributes[attr] = values
	if err = tx.Store(ctx, store.NewEntry(entity.DN, entity.Attributes)); err != nil {
		return fmt.Errorf("error while updating membership %s value: %w", attr, err)
	}

	return nil
}
