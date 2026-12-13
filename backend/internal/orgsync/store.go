package orgsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/brf-tech/filex/backend/internal/db"
	"github.com/brf-tech/filex/backend/internal/db/oidcstore"
	"github.com/brf-tech/filex/backend/internal/group"
	"github.com/brf-tech/filex/backend/internal/perm"
)

type Status struct {
	Configured      bool   `json:"configured"`
	Running         bool   `json:"running"`
	State           string `json:"state"`
	FinishedAt      string `json:"finished_at,omitempty"`
	LastSuccessAt   string `json:"last_success_at,omitempty"`
	Error           string `json:"error,omitempty"`
	Users           int    `json:"users"`
	Groups          int    `json:"groups"`
	Created         int    `json:"created"`
	Disabled        int    `json:"disabled"`
	Missing         int    `json:"missing"`
	Protected       int    `json:"protected"`
	IntervalSeconds int    `json:"interval_seconds"`
}
type Repository struct {
	db      *sql.DB
	dialect string
	cfg     Config
	key     string
}

func NewRepository(db *sql.DB, dialect string, c Config) *Repository {
	return &Repository{db, dialect, c, hash(c.Issuer, c.Organization, fmt.Sprint(c.ProviderID))}
}
func (r *Repository) q(q string) string {
	if r.dialect != "postgres" {
		return q
	}
	p := strings.Split(q, "?")
	s := p[0]
	for i, v := range p[1:] {
		s += fmt.Sprintf("$%d", i+1) + v
	}
	return s
}
func (r *Repository) Status(ctx context.Context) (Status, error) {
	s := Status{Configured: true, State: "idle", IntervalSeconds: r.cfg.IntervalSeconds}
	var b string
	err := r.db.QueryRowContext(ctx, r.q(`SELECT status_json FROM org_sync_state WHERE source_key=?`), r.key).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	err = json.Unmarshal([]byte(b), &s)
	if s.State == "" {
		s.State = "idle"
	}
	s.Configured = true
	s.IntervalSeconds = r.cfg.IntervalSeconds
	return s, err
}

// Check validates a source and destination without reserving it or importing.
func (r *Repository) Check(ctx context.Context) error {
	var enabled bool
	if err := r.db.QueryRowContext(ctx, r.q("SELECT enabled FROM providers WHERE id=?"), r.cfg.ProviderID).Scan(&enabled); err != nil {
		return err
	}
	if !enabled {
		return ErrConflict
	}
	var key string
	err := r.db.QueryRowContext(ctx, r.q("SELECT source_key FROM org_sync_state WHERE provider_id=?"), r.cfg.ProviderID).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if key != r.key {
		return ErrConflict
	}
	return nil
}
func (r *Repository) Init(ctx context.Context) error {
	if err := r.Check(ctx); err != nil {
		return err
	}
	var key string
	err := r.db.QueryRowContext(ctx, r.q("SELECT source_key FROM org_sync_state WHERE provider_id=?"), r.cfg.ProviderID).Scan(&key)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, err = r.db.ExecContext(ctx, r.q("INSERT INTO org_sync_state(source_key,provider_id,status_json) VALUES(?,?,'{}')"), r.key, r.cfg.ProviderID)
	return err
}
func (r *Repository) Failure(ctx context.Context, code string) error {
	s, err := r.Status(ctx)
	if err != nil {
		return err
	}
	s.State = "failed"
	s.Error = code
	s.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	b, _ := json.Marshal(s)
	_, err = r.db.ExecContext(ctx, r.q(`UPDATE org_sync_state SET status_json=? WHERE source_key=?`), string(b), r.key)
	return err
}
func (r *Repository) Apply(ctx context.Context, snap Snapshot, actor int64) (Status, error) {
	var result Status
	err := db.RunInTx(ctx, r.db, func(ctx context.Context) error {
		var err error
		result, err = r.apply(ctx, snap, actor)
		return err
	})
	if err == nil {
		perm.Invalidate()
	}
	return result, err
}

func (r *Repository) apply(ctx context.Context, snap Snapshot, actor int64) (Status, error) {
	result := Status{Configured: true, State: "success", Users: len(snap.Users), Groups: len(snap.Groups), IntervalSeconds: r.cfg.IntervalSeconds}
	if err := snap.Validate(r.cfg.Organization); err != nil {
		return result, err
	}
	tx := db.Conn(ctx, r.db)
	var err error
	// Serialize writes for this source on all supported databases.
	if _, err = tx.ExecContext(ctx, r.q(`UPDATE org_sync_state SET status_json=status_json WHERE source_key=?`), r.key); err != nil {
		return result, err
	}
	var enabled bool
	if err = tx.QueryRowContext(ctx, r.q(`SELECT enabled FROM providers WHERE id=?`), r.cfg.ProviderID).Scan(&enabled); err != nil {
		return result, err
	}
	if !enabled {
		return result, ErrConflict
	}
	oldUsers := map[int64]bool{}
	oldGroups := map[int64]bool{}
	rows, err := tx.QueryContext(ctx, r.q(`SELECT user_id FROM org_sync_users WHERE source_key=?`), r.key)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return result, err
		}
		oldUsers[id] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	rows, err = tx.QueryContext(ctx, r.q(`SELECT group_id FROM org_sync_groups WHERE source_key=?`), r.key)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return result, err
		}
		oldGroups[id] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	changes := []map[string]any{}
	groups := map[string]int64{}
	for _, g := range snap.Groups {
		external := hash(r.key, g.Name)
		var id int64
		var oldName string
		var oldEnabled bool
		err = tx.QueryRowContext(ctx, r.q(`SELECT g.id,g.name,m.enabled FROM user_groups g JOIN filexnas_group_metadata m ON m.group_id=g.id WHERE g.provider_id=? AND m.source='casdoor' AND m.external_id=?`), r.cfg.ProviderID, external).Scan(&id, &oldName, &oldEnabled)
		if errors.Is(err, sql.ErrNoRows) {
			id, err = r.insert(ctx, tx, `INSERT INTO user_groups(provider_id,tenant_key,name,directory_id,directory_name) VALUES(?,?,?,?,?)`, r.cfg.ProviderID, r.cfg.ProviderID, g.DisplayName, "casdoor:"+external, g.DisplayName)
			if err == nil {
				_, err = tx.ExecContext(ctx, r.q(`INSERT INTO filexnas_group_metadata(group_id,source,external_id,enabled) VALUES(?,'casdoor',?,?)`), id, external, *g.Enabled)
			}
			if err == nil {
				_, err = tx.ExecContext(ctx, r.q(`INSERT INTO org_sync_groups(source_key,group_id) VALUES(?,?)`), r.key, id)
			}
		} else if err == nil && (oldName != g.DisplayName || oldEnabled != *g.Enabled) {
			_, err = tx.ExecContext(ctx, r.q(`UPDATE user_groups SET name=?,directory_name=?,updated_at=CURRENT_TIMESTAMP WHERE id=?`), g.DisplayName, g.DisplayName, id)
		}
		if err == nil {
			_, err = tx.ExecContext(ctx, r.q(`UPDATE filexnas_group_metadata SET enabled=? WHERE group_id=?`), *g.Enabled, id)
		}
		if err != nil {
			return result, err
		}
		if oldName != g.DisplayName || oldEnabled != *g.Enabled {
			changes = append(changes, map[string]any{"group_id": id, "before": map[string]any{"name": oldName, "enabled": oldEnabled}, "after": map[string]any{"name": g.DisplayName, "enabled": *g.Enabled}})
		}
		groups[r.cfg.Organization+"/"+g.Name] = id
		delete(oldGroups, id)
	}
	// Second pass: every stable group ID is known, regardless of source order.
	// Missing parentId preserves old edges; explicit empty parentId detaches.
	for _, g := range snap.Groups {
		if g.ParentID == nil {
			continue
		}
		id := groups[r.cfg.Organization+"/"+g.Name]
		var oldParent int64
		err = tx.QueryRowContext(ctx, r.q(`SELECT parent_group_id FROM filexnas_group_hierarchy WHERE group_id=? AND source_key=?`), id, r.key).Scan(&oldParent)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return result, err
		}
		var newParent int64
		if parent := g.parentName(r.cfg.Organization); parent != "" {
			newParent = groups[r.cfg.Organization+"/"+parent]
		}
		if oldParent == newParent {
			continue
		}
		changes = append(changes, map[string]any{"group_id": id, "before_parent_id": oldParent, "after_parent_id": newParent})
		if _, err = tx.ExecContext(ctx, r.q(`DELETE FROM filexnas_group_hierarchy WHERE group_id=? AND source_key=?`), id, r.key); err != nil {
			return result, err
		}
		if newParent != 0 {
			parent := newParent
			if _, err = tx.ExecContext(ctx, r.q(`INSERT INTO filexnas_group_hierarchy(group_id,parent_group_id,source_key) VALUES(?,?,?)`), id, parent, r.key); err != nil {
				return result, err
			}
		}
	}
	// Validate the merged graph too: an omitted field can preserve an old edge.
	if err = r.validateHierarchy(ctx); err != nil {
		return result, err
	}
	for _, u := range snap.Users {
		key, keyErr := oidcstore.Key(r.cfg.Issuer, u.ID)
		if keyErr != nil {
			return result, ErrSnapshot
		}
		var uid, pid int64
		var issuer, subject, role, name string
		var active bool
		err = tx.QueryRowContext(ctx, r.q(`SELECT id,provider_id,oidc_issuer,oidc_subject,role,display_name,enabled FROM users WHERE oidc_issuer=? AND oidc_subject=?`), r.cfg.Issuer, u.ID).Scan(&uid, &pid, &issuer, &subject, &role, &name, &active)
		if errors.Is(err, sql.ErrNoRows) {
			uid, err = r.insert(ctx, tx, `INSERT INTO users(email,password_hash,role,locale,timezone,provider_id,username,display_name,enabled,oidc_issuer,oidc_subject,auth_source) VALUES(NULL,'','user','zh-CN','',?,?,?,?,?,?,'sso')`, r.cfg.ProviderID, "sso-"+key[:24], u.DisplayName, !*u.Forbidden && !*u.Deleted, r.cfg.Issuer, u.ID)
			if err != nil {
				return result, err
			}
			result.Created++
			changes = append(changes, map[string]any{"user_id": uid, "created": true})
			active = !*u.Forbidden && !*u.Deleted
			name = u.DisplayName
		} else if err != nil {
			return result, err
		} else {
			if pid != r.cfg.ProviderID || issuer != r.cfg.Issuer || subject != u.ID {
				return result, ErrConflict
			}
			// Never let an external directory disable or rewrite emergency admins.
			if role == "admin" {
				result.Protected++
				delete(oldUsers, uid)
				continue
			}
		}
		var owned string
		err = tx.QueryRowContext(ctx, r.q(`SELECT source_key FROM org_sync_users WHERE user_id=?`), uid).Scan(&owned)
		if errors.Is(err, sql.ErrNoRows) {
			_, err = tx.ExecContext(ctx, r.q(`INSERT INTO org_sync_users(source_key,user_id) VALUES(?,?)`), r.key, uid)
		} else if err == nil && owned != r.key {
			return result, ErrConflict
		}
		if err != nil {
			return result, err
		}
		delete(oldUsers, uid)
		if name != u.DisplayName {
			changes = append(changes, map[string]any{"user_id": uid, "before_name": name, "after_name": u.DisplayName})
			if _, err = tx.ExecContext(ctx, r.q(`UPDATE users SET display_name=?,updated_at=CURRENT_TIMESTAMP WHERE id=?`), u.DisplayName, uid); err != nil {
				return result, err
			}
		}
		if active && (*u.Forbidden || *u.Deleted) {
			if _, err = tx.ExecContext(ctx, r.q(`UPDATE users SET enabled=?,updated_at=CURRENT_TIMESTAMP WHERE id=?`), false, uid); err != nil {
				return result, err
			}
			result.Disabled++
			changes = append(changes, map[string]any{"user_id": uid, "before_enabled": true, "after_enabled": false})
		}
		if *u.Forbidden || *u.Deleted {
			for _, q := range []string{`DELETE FROM sessions WHERE user_id=?`, `DELETE FROM api_tokens WHERE user_id=?`} {
				if _, err = tx.ExecContext(ctx, r.q(q), uid); err != nil {
					return result, err
				}
			}
		}
		// Only replace managed edges of users actually seen. Missing users/groups
		// retain their previous state pending operator review (scope may shrink).
		wanted := map[int64]bool{}
		for _, g := range u.Groups {
			wanted[groups[g]] = true
		}
		for _, gid := range groups {
			var source string
			err = tx.QueryRowContext(ctx, r.q(`SELECT source FROM user_group_members WHERE group_id=? AND user_id=?`), gid, uid).Scan(&source)
			if errors.Is(err, sql.ErrNoRows) {
				if wanted[gid] {
					changes = append(changes, map[string]any{"user_id": uid, "group_id": gid, "before_member": false, "after_member": true})
					_, err = tx.ExecContext(ctx, r.q(`INSERT INTO user_group_members(group_id,user_id,source) VALUES(?,?,'casdoor')`), gid, uid)
				} else {
					err = nil
				}
			} else if err == nil && source == "casdoor" && !wanted[gid] {
				changes = append(changes, map[string]any{"user_id": uid, "group_id": gid, "before_member": true, "after_member": false})
				_, err = tx.ExecContext(ctx, r.q(`DELETE FROM user_group_members WHERE group_id=? AND user_id=? AND source='casdoor'`), gid, uid)
			}
			if err != nil {
				return result, err
			}
		}
	}
	result.Missing = len(oldUsers) + len(oldGroups)
	if result.Missing > 0 || result.Protected > 0 {
		result.State = "warning"
	}
	result.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	result.LastSuccessAt = result.FinishedAt
	b, _ := json.Marshal(result)
	if _, err = tx.ExecContext(ctx, r.q(`UPDATE org_sync_state SET status_json=? WHERE source_key=?`), string(b), r.key); err != nil {
		return result, err
	}
	var actorID any
	if actor > 0 {
		actorID = actor
	}
	audit, _ := json.Marshal(map[string]any{"result": result, "changes": changes})
	if _, err = tx.ExecContext(ctx, r.q(`INSERT INTO audit_log(user_id,action,target_type,target_id,metadata_json) VALUES(?,'organization.synced','organization',?,?)`), actorID, r.key, string(audit)); err != nil {
		return result, err
	}
	store := db.MustGet(r.dialect).NewStore(r.db)
	userIDs, err := group.MemberIDs(ctx, store, groupIDs(groups)...)
	if err != nil {
		return result, err
	}
	if err = group.SyncLevels(ctx, store, userIDs); err != nil {
		return result, err
	}
	return result, nil
}
func (r *Repository) insert(ctx context.Context, tx db.Querier, q string, args ...any) (int64, error) {
	var id int64
	if r.dialect == "postgres" {
		err := tx.QueryRowContext(ctx, r.q(q)+` RETURNING id`, args...).Scan(&id)
		return id, err
	}
	res, err := tx.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func groupIDs(groups map[string]int64) []int64 {
	ids := make([]int64, 0, len(groups))
	for _, id := range groups {
		ids = append(ids, id)
	}
	return ids
}

func (r *Repository) validateHierarchy(ctx context.Context) error {
	rows, err := db.Conn(ctx, r.db).QueryContext(ctx, r.q(`SELECT group_id,parent_group_id FROM filexnas_group_hierarchy WHERE source_key=?`), r.key)
	if err != nil {
		return err
	}
	parents := map[int64]int64{}
	for rows.Next() {
		var child, parent int64
		if err = rows.Scan(&child, &parent); err != nil {
			rows.Close()
			return err
		}
		parents[child] = parent
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for child := range parents {
		seen := map[int64]bool{}
		for id := child; id != 0; id = parents[id] {
			if seen[id] {
				return ErrSnapshot
			}
			seen[id] = true
		}
	}
	return nil
}
