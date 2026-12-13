package wasmplugin

// FilexNAS extension: a read-only, permission-filtered projection of existing
// file notifications. No new write hooks, notification audience or DB schema.
import (
	"context"
	"encoding/json"
	"path"
	"strings"

	"github.com/brf-tech/filex/backend/internal/acl"
	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/brf-tech/filex/backend/internal/syspath"
	"github.com/brf-tech/filex/backend/internal/tenant"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

const PermActivityRead Permission = "activity:read"

// Bound the work independently of how much of the history a reader can see.
// This is a recent-activity window, not an audit export or permanent archive.
const activityScanLimit = 5000

func hfActivityList(ctx context.Context, s *Scope, in json.RawMessage) (any, error) {
	if s.actor == nil || !s.actor.Enabled || s.system || s.plugin == nil || !s.plugin.Grants.Has(PermActivityRead) {
		return nil, hostErr(wire.ErrPermissionDenied, "activity requires a signed-in reader and activity:read")
	}
	var req wire.ActivityQuery
	if json.Unmarshal(in, &req) != nil || len(req.Search) > 200 || req.BeforeID < 0 {
		return nil, hostErr(wire.ErrInvalid, "invalid activity query")
	}
	if req.Limit <= 0 || req.Limit > 100 {
		req.Limit = 50
	}
	ctx = s.directoryScope(ctx)
	store := s.reg.opts.Store
	resolver := acl.New(store)
	sets := map[int64]*acl.Set{}
	storages := map[int64]*model.Storage{}
	people := map[int64]string{}
	result := wire.ActivityPage{Items: []wire.ActivityItem{}}
	var before *model.Notification
	if req.BeforeID > 0 {
		var err error
		before, err = store.GetNotification(ctx, req.BeforeID)
		if err != nil || before == nil {
			return nil, hostErr(wire.ErrInvalid, "invalid activity cursor")
		}
	}
	q := strings.ToLower(strings.TrimSpace(req.Search))
	for offset := 0; offset < activityScanLimit; offset += 500 {
		rows, _, err := store.ListNotifications(ctx, nil, false, nil, nil, model.BroadcastFilter{}, 500, offset)
		if err != nil {
			return nil, hostErr(wire.ErrUnavailable, "activity unavailable")
		}
		for _, n := range rows {
			if before != nil && (n.CreatedAt.After(before.CreatedAt) || (n.CreatedAt.Equal(before.CreatedAt) && n.ID >= before.ID)) {
				continue
			}
			if n.Event != "file.uploaded" && n.Event != "file.updated" {
				continue
			}
			var meta struct {
				Node *struct {
					StorageID int64  `json:"storage_id"`
					Path      string `json:"path"`
				} `json:"node"`
				Actor *struct {
					ID int64 `json:"id"`
				} `json:"actor"`
				E2E string `json:"e2e_root"`
			}
			if json.Unmarshal(n.MetaJSON, &meta) != nil || meta.Node == nil || meta.Actor == nil || meta.Actor.ID <= 0 || meta.E2E != "" {
				continue
			}
			id, rel := meta.Node.StorageID, strings.TrimPrefix(meta.Node.Path, "/")
			// Refuse malformed paths; do not turn a questionable event into a
			// different, apparently authorised file by cleaning it.
			if id <= 0 || rel == "" || rel == ".." || strings.ContainsAny(rel, "\\\x00") || path.Clean(rel) != rel || strings.HasPrefix(rel, "../") || syspath.Hidden(rel) {
				continue
			}
			if scope, ok := tenant.FromContext(ctx); ok && scope != nil && !scope.CanAccessStorage(id) {
				continue
			}
			st, seen := storages[id]
			if !seen {
				st, err = store.GetStorage(ctx, id)
				if err != nil {
					st = nil
				}
				storages[id] = st
				if st != nil && st.Enabled {
					sets[id], _ = resolver.LoadSet(ctx, s.actor, st)
				}
			}
			if st == nil || !st.Enabled || !s.inRoot(st.Name, rel) || sets[id] == nil || sets[id].Effective(rel) < acl.LevelViewer {
				continue
			}
			// Return only an allowlisted projection. Never return notification
			// bodies, bearer links, emails, webhook errors or arbitrary meta.
			who, known := people[meta.Actor.ID]
			if !known {
				u, e := store.GetUser(ctx, meta.Actor.ID)
				if e == nil && u != nil {
					who = model.PersonLabel(u.DisplayName, u.Username, "")
				}
				people[meta.Actor.ID] = who
			}
			item := wire.ActivityItem{ID: n.ID, Event: n.Event, Path: st.Name + "://" + rel, Name: path.Base(rel), Folder: st.Name + "://" + activityFolder(rel), ActorID: meta.Actor.ID, Actor: who, At: n.CreatedAt}
			if q != "" && !strings.Contains(strings.ToLower(item.Path+" "+who), q) {
				continue
			}
			if len(result.Items) == req.Limit {
				result.BeforeID = result.Items[len(result.Items)-1].ID
				return result, nil
			}
			result.Items = append(result.Items, item)
		}
		if len(rows) < 500 {
			break
		}
	}
	return result, nil
}

func activityFolder(rel string) string {
	dir := path.Dir(rel)
	if dir == "." {
		return ""
	}
	return dir
}
