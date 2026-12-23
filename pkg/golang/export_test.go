package golang

import (
	"go/format"
	"hbuf/pkg/build"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExportLang 验证语言注解、继承和过滤列在 Go 产物中的映射。
func TestExportLang(t *testing.T) {
	const source = `package go = "example"

enum State {
	[lang:zhCn="禁用"; en="Disabled"]
	disabled = 0

	[lang:zhCn="启用", "说明"]
	enabled = 7
}

data Base {
	[export:]
	int32 id = 1
}

[export:]
data Report:Base = 1 {
	[lang:zhCn="状态", "说明"; en="Report \"Status\""]
	[export:filter="short", "a\"b"]
	State? state = 1

	[export:]
	State?[]? states = 2

	[export:]
	int32[] ids = 3
}
`
	dir := t.TempDir()
	input := filepath.Join(dir, "report.hbuf")
	if err := os.WriteFile(input, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	build.AddBuildType("go", Build)
	if err := build.Build(dir, input, "go", "", true, ""); err != nil {
		t.Fatal(err)
	}

	check := func(file string, expected ...string) {
		t.Helper()
		code, err := os.ReadFile(filepath.Join(dir, "example", file))
		if err != nil {
			t.Fatal(err)
		}
		formatted, err := format.Source(code)
		if err != nil {
			t.Fatalf("%s: %v\n%s", file, err, code)
		}
		output := string(formatted)
		for _, part := range expected {
			if !strings.Contains(output, part) {
				t.Errorf("%s 缺少 %q\n%s", file, part, formatted)
			}
		}
		if strings.Contains(output, "说明") {
			t.Errorf("%s 使用了标题以外的文案", file)
		}
	}
	check("report.enum.go",
		"func (e State) ToName() string",
		"func (e State) ToLang(locale string) string",
		`return "禁用"`, `return "Disabled"`, `return "启用"`,
		"return strconv.FormatInt(int64(e), 10)",
	)
	check("report.export.go",
		"func (g Report) ExportHeader(key string, locale string) []string",
		"func (g Report) ExportData(key string, zoneOffset int32, locale string) ([]any, error)",
		`case "short":`, `case "a\"b":`, `headers[0] = "状态"`, `headers[1] = "状态"`,
		`headers[1] = "Report \"Status\""`,
		"list[0] = g.GetState().ToLang(locale)", "list[1] = g.GetState().ToLang(locale)",
		"if item == nil {", "labels[i] = item.ToLang(locale)", "json.Marshal(g.GetIds())",
	)
}
