package wedrive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/brf-tech/filex/backend/internal/plugin"
	"github.com/brf-tech/filex/backend/internal/storage"
	"github.com/brf-tech/filex/backend/pkg/pluginsdk"
)

func testEntry(id, name, parent string, kind int) entry {
	return entry{ID: id, Name: name, Parent: parent, Space: "space", Type: kind, Status: 1, Size: 5, Mtime: 1700000000, SHA: "test-sha"}
}

func fixture(t *testing.T, handler http.HandlerFunc) *Backend {
	t.Helper()
	s := httptest.NewTLSServer(handler)
	t.Cleanup(s.Close)
	c := newAPI("test-corp", "test-secret")
	c.base, c.http = s.URL, s.Client()
	c.http.Timeout = 5 * time.Second
	c.download = s.Client()
	b := &Backend{api: c, space: "space"}
	t.Cleanup(func() { b.Close() })
	return b
}

func reply(w http.ResponseWriter, value any) { _ = json.NewEncoder(w).Encode(value) }
func listReply(w http.ResponseWriter, items []entry, more bool, next int64) {
	reply(w, map[string]any{"errcode": 0, "has_more": more, "next_start": next, "file_list": map[string]any{"item": items}})
}
func tokenReply(w http.ResponseWriter) {
	reply(w, map[string]any{"errcode": 0, "access_token": "test-token", "expires_in": 7200})
}

func treeFixture(t *testing.T) *Backend {
	t.Helper()
	folder := testEntry("folder", "中文目录", "space", 1)
	file := testEntry("file", "报告 #%.txt", "folder", 2)
	doc := testEntry("doc", "在线文档", "space", 3)
	deleted := testEntry("deleted", "已删除", "space", 2)
	deleted.Status = 2
	return fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gettoken" {
			if r.Method != "GET" || r.URL.Query().Get("corpid") != "test-corp" || r.URL.Query().Get("corpsecret") != "test-secret" {
				t.Error("bad token request")
			}
			tokenReply(w)
			return
		}
		if r.URL.Path == "/bytes" {
			cookie, err := r.Cookie("ticket")
			if err != nil || cookie.Value != "test-ticket" || r.Header.Get("Authorization") != "" || r.URL.Query().Get("access_token") != "" {
				t.Error("invalid download credentials")
			}
			_, _ = io.WriteString(w, "hello")
			return
		}
		if r.Method != "POST" || r.URL.Query().Get("access_token") != "test-token" {
			t.Error("bad API authentication")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if _, ok := body["userid"]; ok {
			t.Error("legacy userid must not be sent")
		}
		switch r.URL.Path {
		case "/wedrive/file_list":
			if body["spaceid"] != "space" || body["limit"] != float64(1000) || body["sort_type"] != float64(1) {
				t.Error("invalid list params")
			}
			switch body["fatherid"] {
			case "space":
				if body["start"] == float64(0) {
					listReply(w, []entry{folder, deleted}, true, 2)
				} else if body["start"] == float64(2) {
					listReply(w, []entry{doc}, false, 0)
				} else {
					t.Error("wrong cursor")
				}
			case "folder":
				listReply(w, []entry{file}, false, 0)
			default:
				t.Error("escaped space root")
			}
		case "/wedrive/file_info":
			files := map[string]entry{"file": file, "folder": folder, "doc": doc}
			reply(w, map[string]any{"errcode": 0, "file_info": files[body["fileid"].(string)]})
		case "/wedrive/file_download":
			if body["fileid"] != "file" {
				t.Error("download attempted for non-file")
			}
			// Fixture transport routes the approved HTTPS public-looking URL
			// to this TLS server without weakening production URL validation.
			reply(w, map[string]any{"errcode": 0, "download_url": "https://download.example/bytes", "cookie_name": "ticket", "cookie_value": "test-ticket"})
		default:
			t.Errorf("unexpected operation: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func routeDownloadToFixture(b *Backend) {
	transport := b.api.http.Transport
	b.api.download = &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		copy := r.Clone(r.Context())
		u := *r.URL
		copy.URL = &u
		base, _ := http.NewRequest("GET", b.api.base, nil)
		copy.URL.Host = base.URL.Host
		return transport.RoundTrip(copy)
	}), CheckRedirect: downloadRedirect}
}

func TestReadOnlyTree(t *testing.T) {
	b := treeFixture(t)
	routeDownloadToFixture(b)
	ctx := context.Background()
	items, err := b.List(ctx, "")
	if err != nil || len(items) != 2 {
		t.Fatalf("list: %+v %v", items, err)
	}
	if items[0].Name != "中文目录" || items[0].Kind != pluginsdk.KindDir || items[1].Metadata["wedrive_download"] != "unsupported_online_document" {
		t.Fatalf("objects: %+v", items)
	}
	items, err = b.List(ctx, "/中文目录/")
	if err != nil || len(items) != 1 || items[0].Path != "中文目录/报告 #%.txt" {
		t.Fatalf("nested: %+v %v", items, err)
	}
	o, err := b.Stat(ctx, items[0].Path)
	if err != nil || o.Size != 5 || o.Etag != "test-sha" || o.Mtime.Unix() != 1700000000 {
		t.Fatalf("stat: %+v %v", o, err)
	}
	r, err := b.Read(ctx, o.Path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	r.Close()
	if err != nil || string(data) != "hello" {
		t.Fatalf("download: %q %v", data, err)
	}
	for _, p := range []string{"不存在", "中文目录/不存在", "中文目录/报告 #%.txt/child"} {
		if _, err := b.Stat(ctx, p); !errors.Is(err, pluginsdk.ErrNotFound) {
			t.Errorf("%s: %v", p, err)
		}
	}
	for _, p := range []string{"在线文档", "中文目录", ""} {
		if _, err := b.Read(ctx, p); !errors.Is(err, pluginsdk.ErrUnsupported) {
			t.Errorf("%s: %v", p, err)
		}
	}
	for _, p := range []string{"../x", "中文目录/../x", "a//b", "a\\b", "a\x00b"} {
		if _, err := b.List(ctx, p); err == nil {
			t.Errorf("unsafe path accepted: %q", p)
		}
	}
}

func TestTokenRefreshAndConcurrency(t *testing.T) {
	var tokens, calls atomic.Int32
	b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gettoken" {
			n := tokens.Add(1)
			reply(w, map[string]any{"errcode": 0, "access_token": fmt.Sprintf("token-%d", n), "expires_in": 7200})
			return
		}
		calls.Add(1)
		if r.URL.Query().Get("access_token") == "token-1" {
			reply(w, map[string]any{"errcode": 42001, "errmsg": "secret must not leak"})
			return
		}
		listReply(w, []entry{}, false, 0)
	})
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := b.List(context.Background(), ""); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if tokens.Load() != 2 || calls.Load() < 13 {
		t.Fatalf("tokens=%d calls=%d", tokens.Load(), calls.Load())
	}
	// A locally expired token is refreshed proactively.
	b.api.mu.Lock()
	b.api.expires = time.Now().Add(-time.Second)
	b.api.mu.Unlock()
	if _, err := b.List(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if tokens.Load() != 3 {
		t.Fatal("expired token reused")
	}
}

func TestFailureNeverBecomesEmptyOrNotFound(t *testing.T) {
	bad := testEntry("id", "bad", "space", 2)
	for _, scenario := range []string{"permission", "limit", "invalid_json", "missing_envelope", "missing_list", "pagination", "duplicate", "unsafe_name", "wrong_space", "wrong_parent", "unknown_status", "http_failure", "token_still_expired"} {
		t.Run(scenario, func(t *testing.T) {
			var tokens atomic.Int32
			b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/gettoken" {
					tokens.Add(1)
					tokenReply(w)
					return
				}
				f := bad
				switch scenario {
				case "permission":
					reply(w, map[string]any{"errcode": 48002, "errmsg": "test-secret test-token signed-download-url"})
				case "limit":
					reply(w, map[string]any{"errcode": 45009})
				case "invalid_json":
					io.WriteString(w, "<html>test-secret</html>")
				case "missing_envelope":
					reply(w, map[string]any{"file_list": nil})
				case "missing_list":
					reply(w, map[string]any{"errcode": 0})
				case "pagination":
					listReply(w, []entry{f}, true, 0)
				case "duplicate":
					listReply(w, []entry{f, f}, false, 0)
				case "unsafe_name":
					f.Name = "../outside"
					listReply(w, []entry{f}, false, 0)
				case "wrong_space":
					f.Space = "other"
					listReply(w, []entry{f}, false, 0)
				case "wrong_parent":
					f.Parent = "outside"
					listReply(w, []entry{f}, false, 0)
				case "unknown_status":
					f.Status = 0
					listReply(w, []entry{f}, false, 0)
				case "http_failure":
					w.WriteHeader(503)
					io.WriteString(w, "test-secret")
				case "token_still_expired":
					reply(w, map[string]any{"errcode": 40014})
				}
			})
			items, err := b.List(context.Background(), "")
			if err == nil || items != nil || errors.Is(err, pluginsdk.ErrNotFound) {
				t.Fatalf("unsafe failure: %+v %v", items, err)
			}
			if strings.Contains(err.Error(), "test-secret") || strings.Contains(err.Error(), "test-token") || strings.Contains(err.Error(), "signed-download") {
				t.Fatal("credential leaked")
			}
			if scenario == "token_still_expired" && tokens.Load() != 2 {
				t.Fatal("unbounded token refresh")
			}
		})
	}
}

func TestRevocationAndMoveAreRechecked(t *testing.T) {
	f := testEntry("file", "a.txt", "space", 2)
	var revoke atomic.Bool
	var move atomic.Bool
	b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gettoken" {
			tokenReply(w)
			return
		}
		if revoke.Load() {
			reply(w, map[string]any{"errcode": 48002})
			return
		}
		if r.URL.Path == "/wedrive/file_info" {
			changed := f
			if move.Load() {
				changed.Space = "other"
			}
			reply(w, map[string]any{"errcode": 0, "file_info": changed})
			return
		}
		listReply(w, []entry{f}, false, 0)
	})
	if _, err := b.Stat(context.Background(), "a.txt"); err != nil {
		t.Fatal(err)
	}
	move.Store(true)
	if _, err := b.Read(context.Background(), "a.txt"); err == nil {
		t.Fatal("moved file remained readable")
	}
	revoke.Store(true)
	for _, p := range []string{"", "a.txt"} {
		if _, err := b.Stat(context.Background(), p); err == nil || errors.Is(err, pluginsdk.ErrNotFound) {
			t.Fatalf("revocation: %q %v", p, err)
		}
	}
}

type testHandle struct{ client *plugin.Client }

func (h testHandle) Client() (*plugin.Client, error) { return h.client, nil }
func (h testHandle) DriverName() string              { return "plugin:wedrive" }

func TestFilexProtocolAndConformance(t *testing.T) {
	b := treeFixture(t)
	routeDownloadToFixture(b)
	dir, err := os.MkdirTemp("/tmp", "fx-wedrive-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("FILEX_PLUGIN_TOKEN", "fixture-plugin-token")
	t.Setenv("FILEX_PLUGIN_LISTEN", "")
	t.Setenv("FILEX_PLUGIN_SOCKET_DIR", dir)
	definition := Definition()
	definition.Open = func(context.Context, map[string]any) (*Backend, error) { return b, nil }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- pluginsdk.Run(ctx, definition) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	addr, err := plugin.ParseAddress("unix:" + filepath.Join(dir, fmt.Sprintf("p%d.sock", os.Getpid())))
	if err != nil {
		t.Fatal(err)
	}
	client := plugin.NewClient(addr, "fixture-plugin-token")
	t.Cleanup(client.Close)
	var desc *plugin.DescribeResponse
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		desc, err = client.Describe(ctx)
		if err == nil {
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	if desc.Name != "wedrive" || desc.Capabilities.Writable() || desc.Capabilities.Range {
		t.Fatalf("incorrect descriptor: %+v", desc)
	}
	for _, field := range desc.Fields {
		if field.Key == "corpsecret" && !field.Secret {
			t.Fatal("secret field not protected")
		}
	}
	driver := plugin.NewDriver(testHandle{client}, desc.Capabilities)
	if err = driver.Init(ctx, map[string]any{"spaceid": "space"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := driver.(storage.Writer); ok {
		t.Fatal("read-only driver implements Writer")
	}
	if _, ok := driver.(storage.Deleter); ok {
		t.Fatal("read-only driver implements Deleter")
	}
	report := plugin.RunConformance(ctx, driver, desc.Capabilities, "", "storage")
	if !report.Verified {
		t.Fatalf("conformance: %+v", report)
	}
	r, err := driver.Read(ctx, "中文目录/报告 #%.txt")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	r.Close()
	if err != nil || string(data) != "hello" {
		t.Fatalf("protocol read: %q %v", data, err)
	}
	id, err := client.CreateInstance(ctx, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if err = client.Write(ctx, id, "new.txt", strings.NewReader("bad"), 3); err == nil {
		t.Fatal("direct protocol write accepted")
	}
	if err = client.Delete(ctx, id, "中文目录/报告 #%.txt"); err == nil {
		t.Fatal("direct protocol delete accepted")
	}
}
