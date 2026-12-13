package orgsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/brf-tech/filex/backend/internal/secretbox"
	"strings"
	"sync"
	"time"

	"github.com/brf-tech/filex/backend/internal/db"
)

// Directory credentials are independent of login providers. The entire saved
// configuration is encrypted using the existing instance secret box.
const SettingsKey = "org_sync.secret"

var ErrDisabled = errors.New("sync_disabled")
var ErrManaged = errors.New("startup_managed")
var ErrSourceLocked = errors.New("source_locked")
var ErrConfiguration = errors.New("invalid_configuration")
var ErrSecret = errors.New("client_secret_required")
var ErrEncryption = errors.New("encryption_unavailable")

type Form struct {
	Issuer          string `json:"issuer"`
	ClientID        string `json:"client_id"`
	ClientSecret    string `json:"client_secret,omitempty"`
	Enabled         bool   `json:"enabled"`
	Organization    string `json:"organization"`
	ProviderID      int64  `json:"provider_id"`
	IntervalSeconds int    `json:"interval_seconds"`
}
type Target struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
type Configuration struct {
	Form
	ReadOnly         bool     `json:"read_only"`
	SourceLocked     bool     `json:"source_locked"`
	SecretConfigured bool     `json:"secret_configured"`
	EncryptionReady  bool     `json:"encryption_ready"`
	Targets          []Target `json:"targets"`
}
type Preview struct {
	Users  int `json:"users"`
	Groups int `json:"groups"`
}
type Manager struct {
	conn    *sql.DB
	dialect string
	store   db.Store
	box     *secretbox.Box
	caFile  string
	// op serializes changes, tests and runs; mu protects short status snapshots.
	op       sync.Mutex
	mu       sync.RWMutex
	form     Form
	service  *Service
	external bool
	next     time.Time
}

func NewManager(ctx context.Context, conn *sql.DB, dialect string, store db.Store, key string, caFile string, external *Config) (*Manager, error) {
	box, err := secretbox.New(key)
	if err != nil {
		return nil, err
	}
	m := &Manager{conn: conn, dialect: dialect, store: store, box: box, caFile: caFile, form: Form{IntervalSeconds: 300}}
	if external != nil {
		c := *external
		if err := c.Validate(); err != nil {
			return nil, ErrConfiguration
		}
		s, err := m.prepareResolved(ctx, c)
		if err != nil {
			return nil, err
		}
		m.form = Form{Enabled: true, Issuer: c.Issuer, ClientID: c.ClientID, ClientSecret: c.ClientSecret, Organization: c.Organization, ProviderID: c.ProviderID, IntervalSeconds: c.IntervalSeconds}
		m.service = s
		m.external = true
		return m, nil
	}
	settings, err := store.ListSettings(ctx)
	if err != nil {
		return nil, err
	}
	if raw := settings[SettingsKey]; raw != "" {
		plaintext, e := box.Open(raw)
		if e != nil || !strings.HasPrefix(raw, "enc:v1:") {
			return nil, ErrConfiguration
		}
		if json.Unmarshal([]byte(plaintext), &m.form) != nil || m.validateForm(m.form) != nil {
			return nil, ErrConfiguration
		}
		// Disabled drafts survive credential changes and can be fixed in the UI.
		if m.form.Enabled {
			m.service, err = m.prepare(ctx, m.form)
			if err != nil {
				return nil, err
			}
		}
	}
	return m, nil
}
func (m *Manager) validateForm(f Form) error {
	if !validName(f.Organization, 100) || strings.Contains(f.Organization, "/") || f.ProviderID <= 0 || f.IntervalSeconds < 60 || f.IntervalSeconds > 86400 {
		return ErrConfiguration
	}
	if len(f.ClientID) > 1024 || len(f.ClientSecret) > 4096 {
		return ErrConfiguration
	}
	if f.Issuer != "" && (Config{Issuer: f.Issuer, Organization: f.Organization, ProviderID: f.ProviderID, IntervalSeconds: f.IntervalSeconds, ClientID: "validate", ClientSecret: "validate"}).Validate() != nil {
		return ErrConfiguration
	}
	return nil
}
func (f Form) config() Config {
	return Config{Issuer: f.Issuer, Organization: f.Organization, ProviderID: f.ProviderID, IntervalSeconds: f.IntervalSeconds, ClientID: f.ClientID, ClientSecret: f.ClientSecret}
}
func (m *Manager) prepare(ctx context.Context, f Form) (*Service, error) {
	if err := m.validateForm(f); err != nil {
		return nil, err
	}
	c := f.config()
	c.CAFile = m.caFile
	if c.Validate() != nil {
		return nil, ErrConfiguration
	}
	return m.prepareResolved(ctx, c)
}

// Never forward a retained secret to a newly entered server or application.
func retainSecret(f Form, old Form) (Form, error) {
	if f.ClientSecret == "***" {
		return f, ErrSecret
	}
	if f.ClientSecret == "" && old.ClientSecret != "" {
		if f.Issuer != old.Issuer || f.ClientID != old.ClientID {
			return f, ErrSecret
		}
		f.ClientSecret = old.ClientSecret
	}
	return f, nil
}
func (m *Manager) prepareResolved(ctx context.Context, c Config) (*Service, error) {
	repo := NewRepository(m.conn, m.dialect, c)
	if err := repo.Check(ctx); err != nil {
		return nil, ErrSourceLocked
	}
	source := NewCasdoor(c)
	if err := source.WithPrivateCA(c.CAFile); err != nil {
		return nil, ErrConfiguration
	}
	return New(repo, source), nil
}
func (m *Manager) bound(ctx context.Context, f Form) (bool, error) {
	if f.ProviderID == 0 {
		return false, nil
	}
	var n int
	err := m.conn.QueryRowContext(ctx, NewRepository(m.conn, m.dialect, Config{}).q("SELECT COUNT(*) FROM org_sync_state WHERE provider_id=?"), f.ProviderID).Scan(&n)
	return n > 0, err
}
func (m *Manager) Configuration(ctx context.Context) (Configuration, error) {
	m.mu.RLock()
	f, external := m.form, m.external
	m.mu.RUnlock()
	out := Configuration{Form: f, ReadOnly: external, Targets: []Target{}}
	var err error
	out.SourceLocked, err = m.bound(ctx, f)
	if err != nil {
		return out, err
	}
	targets, err := m.store.ListProviders(ctx)
	if err != nil {
		return out, err
	}
	for _, p := range targets {
		if p.Enabled {
			out.Targets = append(out.Targets, Target{p.ID, p.Name})
		}
	}
	out.SecretConfigured = f.ClientSecret != ""
	out.EncryptionReady = m.box.Enabled()
	out.ClientSecret = ""

	return out, nil
}
func (m *Manager) Save(ctx context.Context, f Form) error {
	if !m.op.TryLock() {
		return ErrBusy
	}
	defer m.op.Unlock()
	m.mu.RLock()
	old, external := m.form, m.external
	m.mu.RUnlock()
	if external {
		return ErrManaged
	}
	if err := m.validateForm(f); err != nil {
		return err
	}
	locked, err := m.bound(ctx, old)
	if err != nil {
		return errors.New("configuration_unavailable")
	}
	if locked && (old.Organization != f.Organization || old.ProviderID != f.ProviderID || old.Issuer != f.Issuer) {
		return ErrSourceLocked
	}
	// Validate the destination even for disabled drafts, without binding a realm.
	p, err := m.store.GetProvider(ctx, f.ProviderID)
	if err != nil || p == nil || !p.Enabled {
		return ErrConfiguration
	}
	targetBound, err := m.bound(ctx, f)
	if err != nil {
		return errors.New("configuration_unavailable")
	}
	if targetBound {
		if err := NewRepository(m.conn, m.dialect, f.config()).Check(ctx); err != nil {
			return ErrSourceLocked
		}
	}
	f, err = retainSecret(f, old)
	if err != nil {
		return err
	}
	var s *Service
	if f.Enabled {
		s, err = m.prepare(ctx, f)
		if err != nil {
			return err
		}
	}
	b, _ := json.Marshal(f)
	sealed, err := m.box.Seal(string(b))
	if err != nil {
		return ErrEncryption
	}
	if err = m.store.UpsertSetting(ctx, SettingsKey, sealed); err != nil {
		return errors.New("configuration_write_failed")
	}
	m.mu.Lock()
	m.form = f
	m.service = s
	m.next = time.Now().Add(time.Duration(f.IntervalSeconds) * time.Second)
	m.mu.Unlock()
	return nil
}
func (m *Manager) Test(ctx context.Context, f Form) (Preview, error) {
	if !m.op.TryLock() {
		return Preview{}, ErrBusy
	}
	defer m.op.Unlock()
	m.mu.RLock()
	external, old := m.external, m.form
	m.mu.RUnlock()
	if external {
		return Preview{}, ErrManaged
	}
	f, err := retainSecret(f, old)
	if err != nil {
		return Preview{}, err
	}
	s, err := m.prepare(ctx, f)
	if err != nil {
		return Preview{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	snap, err := s.source.Fetch(ctx)
	if err != nil {
		return Preview{}, err
	}
	return Preview{len(snap.Users), len(snap.Groups)}, nil
}
func (m *Manager) Status(ctx context.Context) (Status, error) {
	m.mu.RLock()
	f, s := m.form, m.service
	m.mu.RUnlock()
	if s != nil {
		return s.Status(ctx)
	}
	if f.Organization != "" {
		st, err := NewRepository(m.conn, m.dialect, f.config()).Status(ctx)
		st.Configured = false
		st.State = "paused"
		return st, err
	}
	return Status{State: "not_configured", IntervalSeconds: f.IntervalSeconds}, nil
}
func (m *Manager) Run(ctx context.Context, actor int64) (Status, error) {
	if !m.op.TryLock() {
		return Status{}, ErrBusy
	}
	defer m.op.Unlock()
	m.mu.RLock()
	f, s := m.form, m.service
	m.mu.RUnlock()
	if !f.Enabled || s == nil {
		return Status{}, ErrDisabled
	}
	st, err := s.Run(ctx, actor)
	m.mu.Lock()
	m.next = time.Now().Add(time.Duration(f.IntervalSeconds) * time.Second)
	m.mu.Unlock()
	return st, err
}
func (m *Manager) Start(ctx context.Context) {
	// Bootstrap preserves legacy immediate execution. A newly enabled UI config
	// waits one interval; the operator can explicitly choose "Sync now".
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		m.mu.RLock()
		due := m.form.Enabled && !time.Now().Before(m.next)
		m.mu.RUnlock()
		if due {
			_, _ = m.Run(ctx, 0)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
