package wedrive

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestDownloadTransportGuards(t *testing.T) {
	for _, raw := range []string{"http://example.com/file", "https://user:pass@example.com/file", "https://example.com:8443/file", "https://example.com/file#fragment", "file:///tmp/a"} {
		u, err := url.Parse(raw)
		if err == nil && validDownloadURL(u) {
			t.Errorf("unsafe URL accepted: %s", raw)
		}
	}
	first, _ := http.NewRequest("GET", "https://download.example/file", nil)
	for _, raw := range []string{"https://other.example/file", "https://child.download.example/file", "http://download.example/file"} {
		r, _ := http.NewRequest("GET", raw, nil)
		if downloadRedirect(r, []*http.Request{first}) == nil {
			t.Errorf("unsafe redirect accepted: %s", raw)
		}
	}
	r, _ := http.NewRequest("GET", "https://download.example/next", nil)
	if err := downloadRedirect(r, []*http.Request{first}); err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "198.18.0.1", "100.64.0.1", "::1", "fc00::1", "::ffff:127.0.0.1"} {
		conn, err := publicDial(context.Background(), "tcp", net.JoinHostPort(host, "443"))
		if conn != nil {
			conn.Close()
		}
		if err == nil {
			t.Errorf("private address accepted: %s", host)
		}
	}
}

func TestDownloadErrorsAndLength(t *testing.T) {
	for _, scenario := range []string{"success", "empty", "http_failure", "short_header", "short_body", "long_body", "unsafe_url", "bad_cookie", "transport_error", "body_error", "encoded"} {
		t.Run(scenario, func(t *testing.T) {
			b := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/gettoken" {
					tokenReply(w)
					return
				}
				address, cookie := "https://download.example/file?signed=test-ticket", "test-ticket"
				if scenario == "unsafe_url" {
					address = "http://127.0.0.1/private"
				}
				if scenario == "bad_cookie" {
					cookie = "secret\nheader"
				}
				reply(w, map[string]any{"errcode": 0, "download_url": address, "cookie_name": "ticket", "cookie_value": cookie})
			})
			expected := int64(5)
			if scenario == "empty" {
				expected = 0
			}
			b.api.download = &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
				if scenario == "transport_error" {
					return nil, errors.New("signed=test-ticket test-secret")
				}
				body := "hello"
				length := int64(5)
				status := 200
				header := make(http.Header)
				switch scenario {
				case "empty":
					body = ""
					length = 0
				case "http_failure":
					status = 403
				case "short_header":
					length = 3
				case "short_body":
					body = "hi"
					length = -1
				case "long_body":
					body = "hello extra"
					length = -1
				case "encoded":
					header.Set("Content-Encoding", "gzip")
				}
				reader := io.NopCloser(strings.NewReader(body))
				if scenario == "body_error" {
					reader = brokenBody{}
				}
				return &http.Response{StatusCode: status, ContentLength: length, Body: reader, Header: header}, nil
			})}
			r, err := b.api.read(context.Background(), "file", expected)
			if err == nil {
				_, err = io.ReadAll(r)
				r.Close()
			}
			if scenario == "success" || scenario == "empty" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil {
				t.Fatal("invalid download accepted")
			}
			if strings.Contains(err.Error(), "test-ticket") || strings.Contains(err.Error(), "test-secret") {
				t.Fatal("download secret leaked")
			}
		})
	}
}

type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, errors.New("test-secret test-ticket") }
func (brokenBody) Close() error             { return nil }

func TestCancelledRequestAndNetworkErrorAreSanitized(t *testing.T) {
	c := newAPI("corp", "test-secret")
	c.http.Transport = roundTripper(func(*http.Request) (*http.Response, error) { return nil, errors.New("test-secret test-token") })
	if _, err := c.accessToken(context.Background()); err == nil || strings.Contains(err.Error(), "test-secret") {
		t.Fatalf("unsafe error: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.accessToken(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
}

func TestConfigurationAndReadOnlyOperationSet(t *testing.T) {
	valid := map[string]any{"corpid": "corp", "corpsecret": "test-secret", "spaceid": "space"}
	b, err := Open(context.Background(), valid)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err = b.api.call(context.Background(), "file_delete", nil, &struct{}{}); err == nil {
		t.Fatal("write API allowed")
	}
	for _, key := range []string{"corpid", "corpsecret", "spaceid"} {
		cfg := map[string]any{}
		for k, v := range valid {
			cfg[k] = v
		}
		delete(cfg, key)
		if _, err := Open(context.Background(), cfg); err == nil {
			t.Errorf("missing %s accepted", key)
		}
	}
	for _, root := range []string{"/", "..", "a/b", "a\\b", " space", "space\n"} {
		cfg := map[string]any{"corpid": "corp", "corpsecret": "test-secret", "spaceid": root}
		if _, err := Open(context.Background(), cfg); err == nil {
			t.Errorf("invalid space ID accepted: %q", root)
		}
	}
}
