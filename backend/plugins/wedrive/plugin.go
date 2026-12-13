// Package wedrive adapts the application-authorized WeDrive API to Filex.
// It deliberately implements no write interfaces and never exposes download
// tickets, application credentials or access tokens as object metadata.
package wedrive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/brf-tech/filex/backend/pkg/pluginsdk"
)

// Definition supplies the existing admin plugin/config UI; no frontend fork.
func Definition() pluginsdk.Plugin[*Backend] {
	return pluginsdk.Plugin[*Backend]{
		Name: "wedrive", Version: "0.1.0", Label: "企业微信微盘（只读）",
		Fields: []pluginsdk.Field{
			{Key: "corpid", Type: pluginsdk.FieldString, Label: "企业 ID", Required: true},
			{Key: "corpsecret", Type: pluginsdk.FieldPassword, Label: "应用 Secret", Required: true, Secret: true,
				Help: "使用已加入微盘“可调用接口的应用”的自建应用 Secret。不要填写登录 Cookie。"},
			{Key: "spaceid", Type: pluginsdk.FieldString, Label: "微盘空间 ID", Required: true, Root: true,
				Help: "仅挂载这个应用有权访问的指定空间。Filex 用户权限需另行分配，不自动继承微盘成员权限。"},
		},
		Open: Open,
		// No fake self-test: credentials are needed to prove connectivity. Filex
		// will perform its read-only conformance checks when saving a storage.
	}
}

// Backend is one configured space. Paths are resolved from fresh listings,
// never from a persistent name->ID cache that could outlive a permission change.
type Backend struct {
	api   *apiClient
	space string
}

var _ pluginsdk.Backend = (*Backend)(nil)

func Open(_ context.Context, cfg map[string]any) (*Backend, error) {
	values := make(map[string]string, 3)
	for _, key := range []string{"corpid", "corpsecret", "spaceid"} {
		v := pluginsdk.String(cfg, key)
		if v == "" || strings.TrimSpace(v) != v || strings.ContainsAny(v, "\x00\r\n") {
			return nil, fmt.Errorf("微盘配置缺失或无效：%s", key)
		}
		values[key] = v
	}
	if strings.ContainsAny(values["spaceid"], "/\\") || values["spaceid"] == "." || values["spaceid"] == ".." {
		return nil, errors.New("微盘空间 ID 无效")
	}
	return &Backend{api: newAPI(values["corpid"], values["corpsecret"]), space: values["spaceid"]}, nil
}

// Close only drops idle connections; active requests retain their contexts.
func (b *Backend) Close() error {
	b.api.http.CloseIdleConnections()
	b.api.download.CloseIdleConnections()
	return nil
}

type entry struct {
	ID     string `json:"fileid"`
	Name   string `json:"file_name"`
	Space  string `json:"spaceid"`
	Parent string `json:"fatherid"`
	Size   int64  `json:"file_size"`
	Mtime  int64  `json:"mtime"`
	Type   int    `json:"file_type"`
	Status int    `json:"file_status"`
	SHA    string `json:"sha"`
}

func normalize(p string) (string, error) {
	p = strings.Trim(p, "/")
	if p == "" {
		return "", nil
	}
	if !utf8.ValidString(p) || strings.ContainsAny(p, "\\\x00\r\n") {
		return "", errors.New("微盘路径无效")
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return "", errors.New("微盘路径无效")
		}
	}
	return p, nil
}

func (b *Backend) children(ctx context.Context, parent string) ([]entry, error) {
	all := make([]entry, 0)
	names, ids := map[string]bool{}, map[string]bool{}
	start := int64(0)
	for page := 0; page < 10000; page++ {
		var response struct {
			HasMore   *bool `json:"has_more"`
			NextStart int64 `json:"next_start"`
			Files     *struct {
				Items []entry `json:"item"`
			} `json:"file_list"`
		}
		err := b.api.call(ctx, "file_list", map[string]any{
			"spaceid": b.space, "fatherid": parent, "sort_type": 1, "start": start, "limit": 1000,
		}, &response)
		if err != nil {
			return nil, err
		}
		if response.Files == nil || response.HasMore == nil {
			return nil, errors.New("微盘目录响应缺少必要字段")
		}
		for _, f := range response.Files.Items {
			if f.Status == 2 {
				continue
			}
			if err := b.validate(f, parent); err != nil {
				return nil, err
			}
			// Refuse partial/ambiguous snapshots: never silently pick one file
			// when an external rename shifts pagination or names collide.
			if names[f.Name] || ids[f.ID] {
				return nil, errors.New("微盘目录有重复文件名或分页内容，请重试")
			}
			names[f.Name], ids[f.ID] = true, true
			all = append(all, f)
		}
		if !*response.HasMore {
			return all, nil
		}
		if response.NextStart <= start || len(response.Files.Items) == 0 {
			return nil, errors.New("微盘分页游标未前进")
		}
		start = response.NextStart
	}
	return nil, errors.New("微盘目录分页数量超过保护上限")
}

func (b *Backend) validate(f entry, parent string) error {
	if f.ID == "" || f.Space != b.space || f.Parent != parent || f.Status != 1 || f.Type < 1 || f.Size < 0 || f.Mtime < 0 {
		return errors.New("微盘文件信息无效或已移出配置空间，请刷新后重试")
	}
	if f.Name == "" || f.Name == "." || f.Name == ".." || !utf8.ValidString(f.Name) || strings.ContainsAny(f.Name, "/\\\x00\r\n") {
		return errors.New("微盘含无法安全映射的文件名")
	}
	return nil
}

func (b *Backend) resolve(ctx context.Context, p string) (entry, error) {
	root := entry{ID: b.space, Space: b.space, Type: 1, Status: 1}
	if p == "" {
		return root, nil
	}
	current := root
	for _, name := range strings.Split(p, "/") {
		if current.Type != 1 {
			return entry{}, pluginsdk.ErrNotFound
		}
		items, err := b.children(ctx, current.ID)
		if err != nil {
			return entry{}, err
		}
		found := false
		for _, f := range items {
			if f.Name == name {
				current, found = f, true
				break
			}
		}
		if !found {
			return entry{}, pluginsdk.ErrNotFound
		}
	}
	return current, nil
}

func object(f entry, p string) pluginsdk.Object {
	kind := pluginsdk.KindFile
	if f.Type == 1 {
		kind = pluginsdk.KindDir
	}
	name := f.Name
	if p == "" {
		name = "/"
	}
	mtime := time.Time{}
	if f.Mtime > 0 {
		mtime = time.Unix(f.Mtime, 0).UTC()
	}
	meta := map[string]string{"wedrive_file_type": strconv.Itoa(f.Type)}
	if f.Type > 2 {
		meta["wedrive_download"] = "unsupported_online_document"
	}
	return pluginsdk.Object{Path: p, Name: name, Kind: kind, Size: f.Size, Mtime: mtime,
		Etag: f.SHA, Mime: mime.TypeByExtension(path.Ext(name)), Metadata: meta}
}

func (b *Backend) List(ctx context.Context, p string) ([]pluginsdk.Object, error) {
	p, err := normalize(p)
	if err != nil {
		return nil, err
	}
	f, err := b.resolve(ctx, p)
	if err != nil {
		return nil, err
	}
	if f.Type != 1 {
		return nil, fmt.Errorf("%w: 目标不是目录", pluginsdk.ErrUnsupported)
	}
	items, err := b.children(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	out := make([]pluginsdk.Object, 0, len(items))
	for _, child := range items {
		out = append(out, object(child, path.Join(p, child.Name)))
	}
	return out, nil
}

func (b *Backend) info(ctx context.Context, p string) (entry, error) {
	f, err := b.resolve(ctx, p)
	if err != nil {
		return entry{}, err
	}
	if p == "" {
		// Even root Stat must fail on revoked access, not return fake success.
		_, err = b.children(ctx, b.space)
		return f, err
	}
	var response struct {
		File *entry `json:"file_info"`
	}
	if err = b.api.call(ctx, "file_info", map[string]string{"fileid": f.ID}, &response); err != nil {
		return entry{}, err
	}
	if response.File == nil {
		return entry{}, errors.New("微盘文件详情缺失")
	}
	actual := *response.File
	if actual.Status == 2 {
		return entry{}, pluginsdk.ErrNotFound
	}
	if err = b.validate(actual, f.Parent); err != nil {
		return entry{}, err
	}
	if actual.ID != f.ID || actual.Name != f.Name || actual.Type != f.Type {
		return entry{}, errors.New("微盘文件已变化，请刷新后重试")
	}
	return actual, nil
}

func (b *Backend) Stat(ctx context.Context, p string) (pluginsdk.Object, error) {
	p, err := normalize(p)
	if err != nil {
		return pluginsdk.Object{}, err
	}
	f, err := b.info(ctx, p)
	if err != nil {
		return pluginsdk.Object{}, err
	}
	return object(f, p), nil
}

func (b *Backend) Read(ctx context.Context, p string) (io.ReadCloser, error) {
	p, err := normalize(p)
	if err != nil {
		return nil, err
	}
	f, err := b.info(ctx, p)
	if err != nil {
		return nil, err
	}
	if f.Type != 2 {
		return nil, fmt.Errorf("%w: 仅支持普通文件下载，文件夹及在线微文档暂不支持", pluginsdk.ErrUnsupported)
	}
	return b.api.read(ctx, f.ID, f.Size)
}
