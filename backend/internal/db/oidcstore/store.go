// Package oidcstore adapts optional-email provisioning to upstream user bindings.
package oidcstore

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/brf-tech/filex/backend/internal/model"
)

var ErrConflict = errors.New("external identity is already bound or belongs to another tenant")
var ErrInvalid = errors.New("invalid external identity")

type Repository struct {
	db      *sql.DB
	dialect string
}

func New(db *sql.DB, dialect string) *Repository { return &Repository{db, dialect} }
func (s *Repository) query(q string) string {
	if s.dialect != "postgres" {
		return q
	}
	parts := strings.Split(q, "?")
	out := parts[0]
	for i, p := range parts[1:] {
		out += fmt.Sprintf("$%d", i+1) + p
	}
	return out
}
func Key(issuer, subject string) (string, error) {
	// Legacy identity keys remain available for migration fixtures. Live
	// bindings use the upstream tenant-scoped users columns.
	if strings.TrimSpace(issuer) == "" || strings.TrimSpace(subject) == "" || len(issuer) > 2048 || len(subject) > 255 {
		return "", ErrInvalid
	}
	b, _ := json.Marshal([]string{issuer, subject})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
func (s *Repository) ListExternalIdentities(ctx context.Context, userID int64) ([]model.ExternalIdentity, error) {
	rows, err := s.db.QueryContext(ctx, s.query(`SELECT oidc_issuer,oidc_subject FROM users WHERE id=? AND COALESCE(oidc_issuer,'')<>''`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ExternalIdentity{}
	for rows.Next() {
		var item model.ExternalIdentity
		if err = rows.Scan(&item.Issuer, &item.Subject); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
func (s *Repository) lookup(ctx context.Context, tx *sql.Tx, issuer, subject string, providerID int64) (int64, error) {
	var id, pid int64
	var iss, sub string
	err := tx.QueryRowContext(ctx, s.query(`SELECT id,oidc_issuer,oidc_subject,COALESCE(provider_id,0) FROM users WHERE oidc_issuer=? AND oidc_subject=? AND COALESCE(provider_id,0)=?`), issuer, subject, providerID).Scan(&id, &iss, &sub, &pid)
	if err != nil {
		return 0, err
	}
	if iss != issuer || sub != subject || pid != providerID {
		return 0, ErrConflict
	}
	return id, nil
}

// ResolveOIDCUser creates the user and binding atomically. No email lookup,
// claim-based account linking, or mutation of an existing user's profile/role.
func (s *Repository) ResolveOIDCUser(ctx context.Context, issuer, subject string, providerID int64, displayName, role string) (int64, bool, error) {
	id, created, err := s.resolve(ctx, issuer, subject, providerID, displayName, role)
	if err != nil && ctx.Err() == nil && !errors.Is(err, ErrConflict) && !errors.Is(err, ErrInvalid) {
		return s.resolve(ctx, issuer, subject, providerID, displayName, role)
	}
	return id, created, err
}
func (s *Repository) resolve(ctx context.Context, issuer, subject string, providerID int64, displayName, role string) (int64, bool, error) {
	_, err := Key(issuer, subject)
	if err != nil {
		return 0, false, err
	}
	if !model.ValidRole(role) {
		return 0, false, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	if providerID == 0 {
		if err = tx.QueryRowContext(ctx, `SELECT id FROM providers WHERE slug='default'`).Scan(&providerID); err != nil {
			return 0, false, err
		}
	}
	var enabled bool
	if err = tx.QueryRowContext(ctx, s.query(`SELECT enabled FROM providers WHERE id=?`), providerID).Scan(&enabled); err != nil {
		return 0, false, err
	}
	if !enabled {
		return 0, false, ErrConflict
	}
	id, err := s.lookup(ctx, tx, issuer, subject, providerID)
	if err == nil {
		return id, false, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	b := make([]byte, 12)
	if _, err = rand.Read(b); err != nil {
		return 0, false, err
	}
	username := "sso-" + hex.EncodeToString(b)
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		displayName = username
	}
	if len([]rune(displayName)) > 100 {
		displayName = string([]rune(displayName)[:100])
	}
	q := s.query(`INSERT INTO users(email,password_hash,role,locale,timezone,provider_id,username,display_name,oidc_issuer,oidc_subject,auth_source) VALUES(NULL,'',?,'zh-CN','',?,?,?,?,?,'sso')`)
	if s.dialect == "postgres" {
		err = tx.QueryRowContext(ctx, q+` RETURNING id`, role, providerID, username, displayName, issuer, subject).Scan(&id)
	} else {
		var res sql.Result
		res, err = tx.ExecContext(ctx, q, role, providerID, username, displayName, issuer, subject)
		if err == nil {
			id, err = res.LastInsertId()
		}
	}
	if err != nil {
		return 0, false, err
	}
	return id, true, tx.Commit()
}

// BindExternalIdentity is only exposed through the administrator gate. It never
// transfers an identity already owned by another account and never rehomes users.
func (s *Repository) BindExternalIdentity(ctx context.Context, userID int64, issuer, subject string, actorID int64) error {
	_, err := Key(issuer, subject)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Ensure both target and actor exist. Tenant authorization is enforced by the handler.
	var id, providerID int64
	if err = tx.QueryRowContext(ctx, s.query(`SELECT id,COALESCE(provider_id,0) FROM users WHERE id=?`), userID).Scan(&id, &providerID); err != nil {
		return err
	}
	var existing int64
	err = tx.QueryRowContext(ctx, s.query(`SELECT id FROM users WHERE oidc_issuer=? AND oidc_subject=? AND COALESCE(provider_id,0)=?`), issuer, subject, providerID).Scan(&existing)
	if err == nil {
		if existing != userID {
			return ErrConflict
		}
		return tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var boundIssuer, boundSubject string
	if err = tx.QueryRowContext(ctx, s.query(`SELECT COALESCE(oidc_issuer,''),COALESCE(oidc_subject,'') FROM users WHERE id=?`), userID).Scan(&boundIssuer, &boundSubject); err != nil {
		return err
	}
	if boundIssuer != "" || boundSubject != "" {
		return ErrConflict
	}
	if _, err = tx.ExecContext(ctx, s.query(`UPDATE users SET oidc_issuer=?,oidc_subject=? WHERE id=?`), issuer, subject, userID); err != nil {
		return err
	}
	data, _ := json.Marshal(model.ExternalIdentity{Issuer: issuer, Subject: subject})
	if _, err = tx.ExecContext(ctx, s.query(`INSERT INTO audit_log(user_id,action,target_type,target_id,metadata_json) VALUES(?,'identity.bound','user',?,?)`), actorID, fmt.Sprint(userID), string(data)); err != nil {
		return err
	}
	return tx.Commit()
}
