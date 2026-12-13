package wedrive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type apiClient struct {
	base, corp, secret string
	http, download     *http.Client
	mu                 sync.Mutex
	token              string
	expires            time.Time
}

func newAPI(corp, secret string) *apiClient {
	apiTransport := http.DefaultTransport.(*http.Transport).Clone()
	apiTransport.ResponseHeaderTimeout = 30 * time.Second
	downloadTransport := apiTransport.Clone()
	// Signed download URLs are supplied by the remote API. Do not let one
	// reach the NAS/LAN, even after a redirect or a DNS rebinding.
	downloadTransport.Proxy = nil
	downloadTransport.DialContext = publicDial
	return &apiClient{
		base: "https://qyapi.weixin.qq.com/cgi-bin", corp: corp, secret: secret,
		http: &http.Client{Transport: apiTransport, Timeout: 30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("API redirect refused") }},
		download: &http.Client{Transport: downloadTransport, CheckRedirect: downloadRedirect},
	}
}

func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != "443" {
		return nil, errors.New("invalid download address")
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("download DNS lookup failed")
	}
	for _, ip := range ips {
		if !ip.IP.IsGlobalUnicast() || ip.IP.IsPrivate() || ip.IP.IsLoopback() || ip.IP.IsLinkLocalUnicast() ||
			ip.IP.Equal(net.ParseIP("169.254.169.254")) || inRestrictedRange(ip.IP) {
			return nil, errors.New("non-public download address refused")
		}
	}
	dialer := net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	for _, ip := range ips {
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if dialErr == nil {
			return conn, nil
		}
	}
	return nil, errors.New("download connection failed")
}

func inRestrictedRange(ip net.IP) bool {
	for _, block := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32"} {
		_, subnet, _ := net.ParseCIDR(block)
		if subnet.Contains(ip) {
			return true
		}
	}
	return false
}

func validDownloadURL(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && (u.Port() == "" || u.Port() == "443")
}

func downloadRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 || !validDownloadURL(req.URL) {
		return errors.New("download redirect refused")
	}
	// Do not forward the ticket cookie across origins, including sibling
	// subdomains (net/http's default policy permits some subdomains).
	if len(via) > 0 && !strings.EqualFold(req.URL.Host, via[0].URL.Host) {
		return errors.New("cross-origin download redirect refused")
	}
	return nil
}

type apiError struct {
	Code      int
	Operation string
}

func (e *apiError) Error() string {
	// Upstream errmsg may echo a token/secret/request. Only expose the code.
	return fmt.Sprintf("微盘接口 %s 失败（错误码 %d），请检查应用权限、空间授权或接口限额", e.Operation, e.Code)
}

func safeError(ctx context.Context, message string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return errors.New(message)
}

func (c *apiClient) request(ctx context.Context, method, endpoint string, body []byte, op string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("微盘请求构造失败")
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return safeError(ctx, "微盘接口连接失败或超时")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("微盘接口 %s 返回 HTTP %d", op, resp.StatusCode)
	}
	const maxResponse = 8 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return safeError(ctx, "微盘接口响应读取失败")
	}
	if len(data) > maxResponse {
		return errors.New("微盘接口响应过大")
	}
	var envelope struct {
		Code *int `json:"errcode"`
	}
	if json.Unmarshal(data, &envelope) != nil || envelope.Code == nil {
		return errors.New("微盘接口响应格式无效")
	}
	if *envelope.Code != 0 {
		return &apiError{Code: *envelope.Code, Operation: op}
	}
	if json.Unmarshal(data, out) != nil {
		return errors.New("微盘接口响应字段无效")
	}
	return nil
}

func (c *apiClient) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.expires) {
		return c.token, nil
	}
	var response struct {
		Token   string `json:"access_token"`
		Expires int64  `json:"expires_in"`
	}
	q := url.Values{"corpid": {c.corp}, "corpsecret": {c.secret}}
	if err := c.request(ctx, http.MethodGet, c.base+"/gettoken?"+q.Encode(), nil, "gettoken", &response); err != nil {
		return "", err
	}
	if response.Token == "" || response.Expires <= 0 || response.Expires > 86400 {
		return "", errors.New("微盘令牌响应无效")
	}
	lifetime := time.Duration(response.Expires) * time.Second
	margin := 2 * time.Minute
	if margin > lifetime/10 {
		margin = lifetime / 10
	}
	c.token, c.expires = response.Token, time.Now().Add(lifetime-margin)
	return c.token, nil
}

func (c *apiClient) call(ctx context.Context, op string, input, out any) error {
	// Keep the remote operation set read-only independently of the SDK caps.
	switch op {
	case "file_list", "file_info", "file_download":
	default:
		return errors.New("微盘插件只允许读取操作")
	}
	body, err := json.Marshal(input)
	if err != nil {
		return errors.New("微盘请求参数无效")
	}
	for attempt := 0; attempt < 2; attempt++ {
		token, err := c.accessToken(ctx)
		if err != nil {
			return err
		}
		err = c.request(ctx, http.MethodPost, c.base+"/wedrive/"+op+"?"+url.Values{"access_token": {token}}.Encode(), body, op, out)
		var apiErr *apiError
		if attempt == 0 && errors.As(err, &apiErr) && (apiErr.Code == 40014 || apiErr.Code == 42001) {
			c.mu.Lock()
			if c.token == token {
				c.token = ""
			}
			c.mu.Unlock()
			continue
		}
		return err
	}
	return errors.New("微盘令牌刷新失败")
}

func (c *apiClient) read(ctx context.Context, id string, expectedSize int64) (io.ReadCloser, error) {
	var ticket struct {
		URL   string `json:"download_url"`
		Name  string `json:"cookie_name"`
		Value string `json:"cookie_value"`
	}
	if err := c.call(ctx, "file_download", map[string]string{"fileid": id}, &ticket); err != nil {
		return nil, err
	}
	u, err := url.Parse(ticket.URL)
	if err != nil || !validDownloadURL(u) {
		return nil, errors.New("微盘下载地址无效（要求 HTTPS 公网地址）")
	}
	cookie := &http.Cookie{Name: ticket.Name, Value: ticket.Value}
	if cookie.Valid() != nil || ticket.Name == "" || ticket.Value == "" {
		return nil, errors.New("微盘下载凭证无效")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("微盘下载请求无效")
	}
	req.AddCookie(cookie)
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := c.download.Do(req)
	if err != nil {
		return nil, safeError(ctx, "微盘下载连接失败或地址不受支持")
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("微盘下载失败（HTTP %d）", resp.StatusCode)
	}
	if resp.Header.Get("Content-Encoding") != "" && resp.Header.Get("Content-Encoding") != "identity" || resp.ContentLength >= 0 && resp.ContentLength != expectedSize {
		resp.Body.Close()
		return nil, errors.New("微盘文件大小已变化或下载编码不受支持，请刷新后重试")
	}
	return &downloadBody{ReadCloser: resp.Body, ctx: ctx, remaining: expectedSize}, nil
}

// Protect callers against short/truncated bodies and avoid leaking signed URLs
// from a transport's body-read errors. Bytes stream; no whole-file buffering.
type downloadBody struct {
	io.ReadCloser
	ctx       context.Context
	remaining int64
}

func (b *downloadBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.remaining -= int64(n)
	if b.remaining < 0 {
		return 0, errors.New("微盘下载内容超出预期大小")
	}
	if err != nil && err != io.EOF {
		return n, safeError(b.ctx, "微盘下载中断")
	}
	if err == io.EOF && b.remaining != 0 {
		return n, io.ErrUnexpectedEOF
	}
	return n, err
}
