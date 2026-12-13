package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/brf-tech/filex/backend/internal/auth"
	"github.com/brf-tech/filex/backend/internal/group"
	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/brf-tech/filex/backend/internal/perm"
)

// State extends the canonical group screen with the fork's suspension switch.
// Only a signed-in administrator can change it; Casdoor owns its synced state.
func (h *GroupsAdmin) FilexnasState(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if u == nil || !u.IsAdmin() {
		writeJSON(w, 403, map[string]string{"error": "forbidden"})
		return
	}
	if !sessionOnly(w, r, "Sign in to change group state", nil) {
		return
	}
	g := h.groupByID(w, r)
	if g == nil {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || req.Enabled == nil || dec.Decode(new(any)) != io.EOF {
		writeJSON(w, 400, map[string]string{"error": "enabled is required"})
		return
	}
	err := h.Store.WithTx(r.Context(), func(ctx context.Context) error {
		if err := h.Store.SetFilexnasGroupEnabled(ctx, g.ID, *req.Enabled); err != nil {
			return err
		}
		ids, err := group.MemberIDs(ctx, h.Store, g.ID)
		if err != nil {
			return err
		}
		if err = group.SyncLevels(ctx, h.Store, ids); err != nil {
			return err
		}
		return h.Store.InsertAuditEntry(ctx, &model.AuditEntry{UserID: &u.ID, Action: "group.state", TargetType: "group", TargetID: strconv.FormatInt(g.ID, 10), Metadata: map[string]any{"enabled": *req.Enabled}})
	})
	if err != nil {
		writeJSON(w, 409, map[string]string{"error": "could not change group state"})
		return
	}
	perm.Invalidate()
	updated, err := h.Store.GetGroup(r.Context(), g.ID)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "could not read group"})
		return
	}
	h.writeGroup(w, r, 200, updated)
}
