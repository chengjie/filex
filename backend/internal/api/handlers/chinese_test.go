package handlers

import (
	"encoding/json"
	"github.com/brf-tech/filex/backend/internal/srvtext"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestChinesePublicCatalogue(t *testing.T) {
	zh := useChinesePack(t)
	en := srvtext.Builtin("en")
	placeholders := regexp.MustCompile(`\{\w+\}`)
	for key, chinese := range zh {
		if _, ok := en[key]; !ok {
			continue
		}
		a, b := placeholders.FindAllString(en[key], -1), placeholders.FindAllString(chinese, -1)
		sort.Strings(a)
		sort.Strings(b)
		if chinese == "" || !reflect.DeepEqual(a, b) {
			t.Errorf("missing translation or changed placeholders: %s", key)
		}
	}
	if got := publicLocale(nil, "zh-Hans"); got != "zh" {
		t.Fatal(got)
	}
}

func TestChineseMailPayloads(t *testing.T) {
	useChinesePack(t)
	subject, body := shareMailText("zh-Hans", "公司网盘", "报告.pdf", false, 1024, "https://example.test/s/test", "9876", false, 7)
	if !strings.Contains(subject, "报告.pdf") {
		t.Fatal(subject)
	}
	for _, want := range []string{"公司网盘", "报告.pdf", "1.02 KB", "https://example.test/s/test", "9876", "7 天"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	_, body = shareMailText("zh-CN", "", "目录", true, 0, "url", "", false, 0)
	if !strings.Contains(body, "永不过期") || strings.Contains(body, "大小：") {
		t.Fatal(body)
	}
	_, body = accountCreatedText("zh-CN", "https://example.test/login", "test@example.test", "temporary-test-password")
	for _, want := range []string{"https://example.test/login", "test@example.test", "temporary-test-password"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	_, body = dropInviteMailText("zh-CN", "公司网盘", "收件箱", "https://example.test/d/test", "9876", false, 3, 5, 10, []string{"pdf"})
	for _, want := range []string{"收件箱", "https://example.test/d/test", "9876", "3 天", "5", "10", "pdf"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func useChinesePack(t *testing.T) map[string]string {
	t.Helper()
	packPath := os.Getenv("FILEXNAS_TEST_LANGUAGE_PACK")
	if packPath == "" {
		t.Skip("workspace language-pack fixture is not configured")
	}
	raw, err := os.ReadFile(packPath)
	if err != nil {
		t.Fatal(err)
	}
	var pack struct {
		Locales map[string]map[string]string `json:"ui_locales"`
	}
	if err := json.Unmarshal(raw, &pack); err != nil {
		t.Fatal(err)
	}
	srvtext.SetPacks(srvtext.StaticPacks(pack.Locales))
	t.Cleanup(func() { srvtext.SetPacks(nil) })
	return pack.Locales["zh"]
}
