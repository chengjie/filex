package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/brf-tech/filex/backend/internal/auth"
	"github.com/brf-tech/filex/backend/internal/orgsync"
)

type OrgSync struct {
	Service *orgsync.Service
	Manager *orgsync.Manager
}
type syncRunner interface {
	Status(context.Context) (orgsync.Status, error)
	Run(context.Context, int64) (orgsync.Status, error)
}

func (h *OrgSync) runner() syncRunner {
	if h.Manager != nil {
		return h.Manager
	}
	if h.Service != nil {
		return h.Service
	}
	return nil
}

func (h *OrgSync) Status(w http.ResponseWriter, r *http.Request) {
	if !requireSupertenant(w, r, "organization sync is managed by the platform operator") {
		return
	}
	if h.runner() == nil {
		writeJSON(w, 200, orgsync.Status{State: "not_configured"})
		return
	}
	st, err := h.runner().Status(r.Context())
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "status_unavailable"})
		return
	}
	writeJSON(w, 200, st)
}
func (h *OrgSync) Run(w http.ResponseWriter, r *http.Request) {
	if !requireSupertenant(w, r, "organization sync is managed by the platform operator") {
		return
	}
	if h.runner() == nil {
		writeJSON(w, 503, map[string]string{"error": "not_configured"})
		return
	}
	st, err := h.runner().Run(r.Context(), auth.UserFrom(r.Context()).ID)
	if errors.Is(err, orgsync.ErrDisabled) {
		writeJSON(w, 409, map[string]string{"error": "sync_disabled"})
		return
	}
	if errors.Is(err, orgsync.ErrBusy) {
		writeJSON(w, 409, map[string]string{"error": "sync_running"})
		return
	}
	if err != nil {
		writeJSON(w, 502, st)
		return
	}
	writeJSON(w, 200, st)
}

func (h *OrgSync) configGate(w http.ResponseWriter, r *http.Request) bool {
	if !requireSupertenant(w, r, "organization sync is managed by the platform operator") {
		return false
	}
	if h.Manager == nil {
		writeJSON(w, 503, map[string]string{"error": "configuration_unavailable"})
		return false
	}
	return true
}
func (h *OrgSync) Configuration(w http.ResponseWriter, r *http.Request) {
	if !h.configGate(w, r) {
		return
	}
	c, err := h.Manager.Configuration(r.Context())
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "configuration_unavailable"})
		return
	}
	writeJSON(w, 200, c)
}
func decodeSyncForm(w http.ResponseWriter, r *http.Request) (orgsync.Form, bool) {
	var f orgsync.Form
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	d.DisallowUnknownFields()
	if d.Decode(&f) != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid_configuration"})
		return f, false
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		writeJSON(w, 400, map[string]string{"error": "invalid_configuration"})
		return f, false
	}
	return f, true
}
func syncConfigError(w http.ResponseWriter, err error) {
	status, code := 400, "invalid_configuration"
	switch {
	case errors.Is(err, orgsync.ErrBusy):
		status, code = 409, "sync_running"
	case errors.Is(err, orgsync.ErrManaged):
		status, code = 409, "startup_managed"
	case errors.Is(err, orgsync.ErrSourceLocked):
		status, code = 409, "source_locked"
	case errors.Is(err, orgsync.ErrEncryption):
		code = "encryption_unavailable"
	case errors.Is(err, orgsync.ErrSecret):
		code = "client_secret_required"
	case errors.Is(err, orgsync.ErrUpstream):
		status, code = 502, "upstream_unavailable"
	case errors.Is(err, orgsync.ErrSnapshot):
		status, code = 502, "invalid_snapshot"
	case errors.Is(err, orgsync.ErrConfiguration):
	default:
		status, code = 500, "configuration_unavailable"
	}
	writeJSON(w, status, map[string]string{"error": code})
}
func (h *OrgSync) Save(w http.ResponseWriter, r *http.Request) {
	if !h.configGate(w, r) {
		return
	}
	f, ok := decodeSyncForm(w, r)
	if !ok {
		return
	}
	if err := h.Manager.Save(r.Context(), f); err != nil {
		syncConfigError(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (h *OrgSync) Test(w http.ResponseWriter, r *http.Request) {
	if !h.configGate(w, r) {
		return
	}
	f, ok := decodeSyncForm(w, r)
	if !ok {
		return
	}
	result, err := h.Manager.Test(r.Context(), f)
	if err != nil {
		syncConfigError(w, err)
		return
	}
	writeJSON(w, 200, result)
}
