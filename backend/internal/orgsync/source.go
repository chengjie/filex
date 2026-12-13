// Package orgsync imports a Casdoor directory without changing its source.
package orgsync

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrSnapshot = errors.New("invalid_snapshot")
var ErrUpstream = errors.New("upstream_unavailable")
var ErrConflict = errors.New("identity_or_group_conflict")
var ErrBusy = errors.New("sync_running")

// Directory application credentials are configured independently of login.
// Credentials never appear in sync status or audit.
type Config struct {
	CAFile          string `json:"ca_file,omitempty"`
	Issuer          string `json:"issuer"`
	Organization    string `json:"organization"`
	ProviderID      int64  `json:"provider_id"`
	ClientID        string `json:"client_id"`
	ClientSecret    string `json:"client_secret"`
	IntervalSeconds int    `json:"interval_seconds"`
}

func LoadConfig(path string) (Config, error) {
	var c Config
	f, err := os.Open(path)
	if err != nil {
		return c, errors.New("org sync configuration cannot be read")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > 16384 || st.Mode().Perm()&0077 != 0 {
		return c, errors.New("org sync configuration must be a private regular file (0600)")
	}
	d := json.NewDecoder(io.LimitReader(f, 16384))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil {
		return Config{}, errors.New("invalid org sync configuration")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return Config{}, errors.New("invalid org sync configuration")
	}
	return c, c.Validate()
}
func (c Config) Validate() error {
	u, err := url.Parse(c.Issuer)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.TrimRight(c.Issuer, "/") != c.Issuer || len(c.Issuer) > 2048 || !validName(c.Organization, 100) || strings.Contains(c.Organization, "/") || c.ProviderID <= 0 || c.ClientID == "" || c.ClientSecret == "" || c.IntervalSeconds < 60 || c.IntervalSeconds > 86400 {
		return errors.New("invalid org sync configuration")
	}
	return nil
}
func hash(parts ...string) string {
	b, _ := json.Marshal(parts)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

type User struct {
	Owner       string   `json:"owner"`
	Name        string   `json:"name"`
	ID          string   `json:"id"`
	DisplayName string   `json:"displayName"`
	Forbidden   *bool    `json:"isForbidden"`
	Deleted     *bool    `json:"isDeleted"`
	Groups      []string `json:"groups"`
}

// A missing membership field is a partial representation, not an instruction
// to remove every managed membership. Casdoor explicitly sends null or [].
func (u *User) UnmarshalJSON(b []byte) error {
	type plain User
	var decoded plain
	if err := json.Unmarshal(b, &decoded); err != nil {
		return err
	}
	var fields struct {
		Groups json.RawMessage `json:"groups"`
	}
	if err := json.Unmarshal(b, &fields); err != nil {
		return err
	}
	if fields.Groups == nil {
		return ErrSnapshot
	}
	*u = User(decoded)
	return nil
}

type Group struct {
	// nil means an older/partial source: preserve existing hierarchy.
	ParentID    *string `json:"parentId,omitempty"`
	IsTopGroup  bool    `json:"isTopGroup,omitempty"`
	Owner       string  `json:"owner"`
	Name        string  `json:"name"`
	DisplayName string  `json:"displayName"`
	Enabled     *bool   `json:"isEnabled"`
}

// Casdoor represents a top group with parentId equal to the organization
// name. This is a root marker, not a reference to another group.
func (g Group) parentName(org string) string {
	if g.ParentID == nil || (g.IsTopGroup && *g.ParentID == org) {
		return ""
	}
	return *g.ParentID
}

type Snapshot struct {
	Users  []User
	Groups []Group
}
type Source interface {
	Fetch(context.Context) (Snapshot, error)
}
type Casdoor struct {
	Config Config
	Client *http.Client
}

func NewCasdoor(c Config) *Casdoor {
	return &Casdoor{c, &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// WithPrivateCA augments system roots for private Casdoor deployments without
// disabling certificate or hostname verification. It is called before use.
func (c *Casdoor) WithPrivateCA(path string) error {
	if path == "" {
		return nil
	}
	pem, err := os.ReadFile(path)
	if err != nil {
		return errors.New("org sync CA cannot be read")
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		roots = x509.NewCertPool()
	}
	if !roots.AppendCertsFromPEM(pem) {
		return errors.New("invalid org sync CA")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	c.Client.Transport = transport
	return nil
}

func (c *Casdoor) get(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", c.Config.Issuer+"/api/"+endpoint+"?owner="+url.QueryEscape(c.Config.Organization), nil)
	if err != nil {
		return ErrUpstream
	}
	req.SetBasicAuth(c.Config.ClientID, c.Config.ClientSecret)
	resp, err := c.Client.Do(req)
	if err != nil {
		return ErrUpstream
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return ErrUpstream
	}
	const limit = 20 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(b) > limit {
		return ErrUpstream
	}
	var envelope struct {
		Status string          `json:"status"`
		Data   json.RawMessage `json:"data"`
	}
	if json.Unmarshal(b, &envelope) != nil || envelope.Status != "ok" {
		return ErrUpstream
	}
	if len(envelope.Data) == 0 || envelope.Data[0] != '[' || json.Unmarshal(envelope.Data, out) != nil {
		return ErrSnapshot
	}
	return nil
}
func (c *Casdoor) once(ctx context.Context) (Snapshot, error) {
	var s Snapshot
	// Omitting p/pageSize requests Casdoor's complete organization list.
	if err := c.get(ctx, "get-users", &s.Users); err != nil {
		return s, err
	}
	if err := c.get(ctx, "get-groups", &s.Groups); err != nil {
		return s, err
	}
	if err := s.Validate(c.Config.Organization); err != nil {
		return s, err
	}
	sort.Slice(s.Users, func(i, j int) bool { return s.Users[i].ID < s.Users[j].ID })
	sort.Slice(s.Groups, func(i, j int) bool { return s.Groups[i].Name < s.Groups[j].Name })
	for i := range s.Users {
		sort.Strings(s.Users[i].Groups)
	}
	return s, nil
}
func (c *Casdoor) Fetch(ctx context.Context) (Snapshot, error) {
	a, err := c.once(ctx)
	if err != nil {
		return a, err
	}
	b, err := c.once(ctx)
	if err != nil {
		return b, err
	}
	// Casdoor has no transactional snapshot token. A moving directory is retried
	// on the next run, not applied with mixed membership and user generations.
	if !reflect.DeepEqual(a, b) {
		return Snapshot{}, ErrSnapshot
	}
	return a, nil
}
func validName(s string, n int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= n
}
func (s Snapshot) Validate(org string) error {
	if len(s.Users) == 0 || len(s.Users) > 10000 || len(s.Groups) > 10000 {
		return ErrSnapshot
	}
	groups := map[string]bool{}
	ids := map[string]bool{}
	names := map[string]bool{}
	for _, g := range s.Groups {
		if g.Owner != org || !validName(g.Name, 100) || strings.Contains(g.Name, "/") || !validName(g.DisplayName, 100) || g.Enabled == nil || groups[org+"/"+g.Name] {
			return ErrSnapshot
		}
		groups[org+"/"+g.Name] = true
	}
	parents := map[string]string{}
	for _, g := range s.Groups {
		if g.parentName(org) == "" {
			continue
		}
		parent := g.parentName(org)
		// Casdoor parentId is a bare group name in the same organization.
		if g.IsTopGroup || parent == g.Name || !groups[org+"/"+parent] {
			return ErrSnapshot
		}
		parents[g.Name] = parent
	}
	for name := range parents {
		seen := map[string]bool{}
		for node := name; node != ""; node = parents[node] {
			if seen[node] {
				return ErrSnapshot
			}
			seen[node] = true
		}
	}
	for _, u := range s.Users {
		if u.Owner != org || !validName(u.ID, 255) || len(u.ID) > 255 || !validName(u.Name, 100) || !validName(u.DisplayName, 100) || u.Forbidden == nil || u.Deleted == nil || ids[u.ID] || names[u.Name] {
			return ErrSnapshot
		}
		ids[u.ID] = true
		names[u.Name] = true
		seen := map[string]bool{}
		for _, g := range u.Groups {
			if !groups[g] || seen[g] {
				return ErrSnapshot
			}
			seen[g] = true
		}
	}
	return nil
}
