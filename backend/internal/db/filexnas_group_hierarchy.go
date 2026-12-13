package db

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"github.com/brf-tech/filex/backend/internal/model"
)

// FilexnasGrantAncestors follows only enabled groups in the same tenant.
// It must NEVER be used to expand user memberships or resolve system roles.
// No cache: moves, membership changes, suspension and revocation reach the next request.
func FilexnasGrantAncestors(ctx context.Context, store interface {
	GetGroup(context.Context, int64) (*model.Group, error)
}, child *model.Group) ([]*model.Group, error) {
	var out []*model.Group
	seen := map[int64]bool{child.ID: true}
	current := child
	for !current.FilexnasDisabled && current.DirectoryState != model.GroupDirectoryRemoved && current.FilexnasParentID != nil {
		id := *current.FilexnasParentID
		if seen[id] {
			return nil, errors.New("invalid organization hierarchy cycle")
		}
		seen[id] = true
		parent, err := store.GetGroup(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return nil, err
		}
		if parent == nil || parent.FilexnasDisabled || parent.DirectoryState == model.GroupDirectoryRemoved {
			break
		}
		if (current.ProviderID == nil) != (parent.ProviderID == nil) || (current.ProviderID != nil && *current.ProviderID != *parent.ProviderID) {
			break
		}
		out = append(out, parent)
		current = parent
	}
	return out, nil
}

func (g *GroupSQL) filexnasUserFolderGrants(ctx context.Context, storageID, userID int64) ([]*model.FileGrant, error) {
	memberships, err := g.ListUserGroupMemberships(ctx, userID)
	if err != nil {
		return nil, err
	}
	ids := map[int64]bool{}
	for _, member := range memberships {
		direct, err := g.GetGroup(ctx, member.GroupID)
		if err != nil {
			return nil, err
		}
		if direct.FilexnasDisabled {
			continue
		}
		ids[direct.ID] = true
		ancestors, err := FilexnasGrantAncestors(ctx, g, direct)
		if err != nil {
			return nil, err
		}
		for _, parent := range ancestors {
			ids[parent.ID] = true
		}
	}
	var grants []*model.FileGrant
	for id := range ids {
		rows, err := collectGroupGrants(g.db(ctx).QueryContext(ctx, g.q(`SELECT `+groupGrantColumns+` FROM group_file_grants WHERE storage_id=? AND group_id=?`), storageID, id))
		if err != nil {
			return nil, err
		}
		grants = append(grants, rows...)
	}
	sort.Slice(grants, func(i, j int) bool {
		if grants[i].PathPrefix != grants[j].PathPrefix {
			return grants[i].PathPrefix < grants[j].PathPrefix
		}
		return grants[i].GroupID < grants[j].GroupID
	})
	return grants, nil
}
