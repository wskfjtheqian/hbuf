package ts

import (
	"hbuf/pkg/build"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTypeScriptLayout 验证新文件、旧文件和混合排版下的导入、表单与文案更新。
func TestTypeScriptLayout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example.ui.tsx")
	generate := func(label string) string {
		t.Helper()
		writer := build.NewWriter()
		writer.Import("./other.data", "Alpha", "type Beta", "Gamma")
		writer.Code("\t\tmodel: Alpha\n\t},\n\tsetup(props: Record<string, any>) {\n\t\treturn \"" + label + "\"\n\t}\n")
		writer.Code("const text = `\n    Literal, \n\t\tmodel: Literal\t\n`\n")
		if err := writerFile(writer, path); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(got)
	}
	fresh := generate("x y")
	if !strings.Contains(fresh, "    Alpha,\n    type Beta,\n    Gamma\n") || !strings.Contains(fresh, "model: Alpha\n") {
		t.Fatalf("新文件含多余空白 %q", fresh)
	}
	if !strings.Contains(fresh, "    Literal, \n\t\tmodel: Literal\t\n") {
		t.Fatalf("不应改变模板中的空白 %q", fresh)
	}
	legacy := strings.NewReplacer(",\n    ", ", \n    ", "Alpha\n", "Alpha\t\n").Replace(fresh)
	mixed := strings.Replace(legacy, "    Alpha, ", "    Alpha,", 1)
	for _, before := range []string{fresh, legacy, mixed} {
		if err := os.WriteFile(path, []byte(before), 0666); err != nil {
			t.Fatal(err)
		}
		if got := generate("x y"); got != before {
			t.Fatalf("未改动的排版发生变化 %q", got)
		}
		if got := generate("x  y"); got != strings.Replace(before, "x y", "x  y", 1) {
			t.Fatalf("应只更新字符串内容 %q", got)
		}
	}
}
