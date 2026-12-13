package handlers

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"

	"github.com/brf-tech/filex/backend/internal/auth"
	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/brf-tech/filex/backend/internal/tenant"
	"github.com/go-chi/chi/v5"
)

// ExternalIdentities deliberately requires a platform administrator: a tenant
// admin must not pre-claim a principal from another tenant's identity provider.
func (h *Users) ExternalIdentities(w http.ResponseWriter, r *http.Request) {
	actor := auth.UserFrom(r.Context())
	if actor == nil || !actor.IsAdmin() {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}
	if scope, ok := tenant.FromContext(r.Context()); ok && !scope.IsSupertenant {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "platform administrator required"})
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid user id"})
		return
	}
	_, status, msg := h.tenantGate(r.Context(), id)
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}
	if r.Method == http.MethodPost {
		if !sessionOnly(w, r, "Sign in to bind an external identity", nil) {
			return
		}
		var item model.ExternalIdentity
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&item) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid identity"})
			return
		}
		parsed, e := url.Parse(item.Issuer)
		if e != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil || item.Subject == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid issuer or subject"})
			return
		}
		if err = h.Store.BindExternalIdentity(r.Context(), id, item.Issuer, item.Subject, actor.ID); err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "identity could not be bound; verify the identity and its current owner"})
			return
		}
	}
	items, err := h.Store.ListExternalIdentities(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load identities"})
		return
	}
	writeJSON(w, http.StatusOK, items)
}
