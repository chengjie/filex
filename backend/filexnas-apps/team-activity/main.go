// Team activity is an independently installable, read-only WASM app. Its
// screens use the host's existing accessible, responsive surface components.
package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/brf-tech/filex/backend/pkg/pluginkit"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

//go:embed filex-app.json
var manifestJSON []byte

func init() {
	var manifest wire.Manifest
	if err := json.Unmarshal(manifestJSON, &manifest); err != nil {
		panic(err)
	}
	pluginkit.Run(&pluginkit.Plugin{Manifest: manifest, Views: map[string]pluginkit.ViewFunc{"feed": feed}, UI: map[string]pluginkit.UICallFunc{"feed": uiFeed}})
}

func main() {}

func uiFeed(in *wire.UICallInput) (any, error) {
	var event wire.ViewEventInput
	if err := json.Unmarshal(in.Params, &event); err != nil {
		return nil, err
	}
	return feed(&event)
}

func words(en, zh string) wire.Text { return wire.Text{"en": en, "zh": zh} }
func text(en, zh string, heading bool) wire.Node {
	return wire.Node{Type: "text", Props: map[string]any{"text": words(en, zh), "heading": heading}}
}

func feed(in *wire.ViewEventInput) (*wire.Surface, error) {
	return render(in, pluginkit.ActivityList)
}

func render(in *wire.ViewEventInput, read func(wire.ActivityQuery) (wire.ActivityPage, error)) (*wire.Surface, error) {
	query := wire.ActivityQuery{Limit: 30}
	if b, err := json.Marshal(in.State); err == nil {
		_ = json.Unmarshal(b, &query)
	}
	query.Limit = 30
	// Actions also carry the latest form values; a click can cancel the
	// host's debounced change event. Keep the search when opening a file.
	searchChanged := false
	if values, ok := in.Data["values"].(map[string]any); ok {
		if search, ok := values["search"].(string); ok {
			searchChanged = search != query.Search
			query.Search = search
		}
	}
	if in.Event == "change" || searchChanged {
		query.BeforeID = 0
	}
	if in.ActionID == "refresh" {
		query.BeforeID = 0
	}
	if in.ActionID == "older" && !searchChanged {
		b, _ := json.Marshal(in.State["next"])
		_ = json.Unmarshal(b, &query.BeforeID)
	}
	page, err := read(query)
	if err != nil {
		return nil, err
	}
	s := &wire.Surface{Title: words("Team activity", "团队动态"), Size: "xl",
		State: map[string]any{"search": query.Search, "before_id": query.BeforeID, "next": page.BeforeID,
			"pagination_labels": map[string]any{
				"loading": words("Loading earlier activity…", "正在加载更早动态…"),
				"end":     words("All activity in the current recent window is shown", "已显示当前近期范围内的可查看动态"),
				"retry":   words("Retry loading", "重新加载"),
				"new":     words("New activity available", "有新动态，点击查看"),
			},
		},
	}
	// Re-read the page on a click too: neither echoed state nor a row id is
	// authority. The host subsequently checks Open against live permissions.
	if in.ActionID == "open" || in.ActionID == "folder" {
		id, _ := in.Data["row_id"].(string)
		for _, item := range page.Items {
			if strconv.FormatInt(item.ID, 10) == id {
				target := item.Path
				if in.ActionID == "folder" {
					target = strings.TrimRight(item.Folder, "/") + "/"
					if strings.HasSuffix(item.Folder, "://") {
						target = item.Folder
					}
				}
				s.Open = &wire.OpenRequest{Path: target}
				break
			}
		}
		if s.Open == nil {
			s.Toast = words("This item is no longer in your activity list. Refresh to continue.", "这条动态已不在当前可见列表中，请刷新后重试。")
		}
	}
	s.Nodes = append(s.Nodes, text("See what your team has uploaded or updated. Only files you can access appear here.", "看看同事最近上传或修改了什么，仅展示你有权访问的文件。", false),
		wire.Node{Type: "form", Props: map[string]any{"fields": []map[string]any{{"key": "search", "type": "string", "label": words("Find activity", "查找动态"), "placeholder": words("Person, folder or file name", "输入人员、目录或文件名")}}, "values": map[string]any{"search": query.Search}}})
	if len(page.Items) == 0 {
		s.Nodes = append(s.Nodes, text("No visible recent activity matches. Try another search or refresh after an upload.", "暂无符合条件的近期动态。可以换个关键词，或在上传后刷新。", true))
		return s, nil
	}
	// Each group is explicitly a short time window, never an asserted upload
	// batch: the upstream events do not carry folder upload batch identities.
	for start := 0; start < len(page.Items); {
		first := page.Items[start]
		end := start + 1
		for end < len(page.Items) {
			next := page.Items[end]
			if next.ActorID != first.ActorID || next.Folder != first.Folder || next.Event != first.Event || first.At.Sub(next.At).Minutes() > 5 {
				break
			}
			end++
		}
		actor := first.Actor
		if actor == "" {
			actor = fmt.Sprintf("#%d", first.ActorID)
		}
		enVerb, zhVerb := "uploaded files", "上传了文件"
		if first.Event == "file.updated" {
			enVerb, zhVerb = "updated files", "修改了文件"
		}
		files := []map[string]any{}
		for _, item := range page.Items[start:end] {
			files = append(files, map[string]any{"id": strconv.FormatInt(item.ID, 10), "name": item.Name, "path": item.Path})
		}
		s.Nodes = append(s.Nodes, wire.Node{ID: "events-" + strconv.FormatInt(first.ID, 10), Type: "filexnas-activity", Props: map[string]any{
			"summary":      words(fmt.Sprintf("%s · %d events", enVerb, end-start), fmt.Sprintf("%s · %d 条记录", zhVerb, end-start)),
			"folder_label": words("Open folder", "进入文件夹"), "open_label": words("Open file", "打开文件"),
			"more_label": words("Show all files", "展开全部文件"), "less_label": words("Show fewer", "收起文件"),
			"actor": actor, "event": first.Event, "at": first.At.Format("2006-01-02T15:04:05Z07:00"), "folder": first.Folder, "row": strconv.FormatInt(first.ID, 10), "files": files,
		}})
		start = end
	}
	// This is product-facing scope, not a promise of complete audit history.
	s.Nodes = append(s.Nodes, text("Recent recorded uploads and updates. Adjacent events by the same person in the same folder within five minutes are displayed together; they may be separate uploads.", "展示近期已记录的上传和修改。同一人员在同一目录、五分钟内的相邻同类记录合并展示，不代表同一批上传。", false))
	return s, nil
}
