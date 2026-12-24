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

	[export:]
	Base? detail = 4
}
`
	dir, err := buildExportTest(t, source)
	if err != nil {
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
		"if item == nil {", "labels[i] = item.ToLang(locale)", "json.Marshal(g.GetIds())", "json.Marshal(g.GetDetail())",
	)
}

// buildExportTest 在临时目录中执行完整的 Go 生成流程。
func buildExportTest(t *testing.T, source string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	input := filepath.Join(dir, "report.hbuf")
	if err := os.WriteFile(input, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	build.AddBuildType("go", Build)
	return dir, build.Build(dir, input, "go", "", true, "")
}

// TestExportOptions 检查继承、筛选、默认样式和类型转换共用同一列顺序。
func TestExportOptions(t *testing.T) {
	dir, err := buildExportTest(t, `package go = "example"

data Base {
	[export:type="text"; filter="short"]
	int64? order_id = 1
}

[export:width="18"; bold="true"; headerHeight="26"; rowHeight="20"; headerBold="false"; headerColor="#FAFAFA"; headerBgColor="#004488"; headerAlign="left"]
data Report:Base = 1 {
	[ui:table="text"; format="YYYY/MM/DD"]
	[export:width="14"; bold="false"; filter="short"]
	date? day = 1

	[ui:table="text"; format="YYYY/MM/DD"]
	[export:format="YYYY-MM-DD HH:mm:ss"]
	date created = 2

	[ui:format="YYYY/MM/DD", "custom"]
	[export:]
	date updated = 3

	[export:format="#,##0.00"; align="right"]
	decimal amount = 4

	[export:wrap="true"; vertical="top"; font="Arial"; fontSize="11.5"; italic="true"; color="#ABCDEF"; bgColor="#998877"; border="thin"]
	string remark = 5
}

[export:]
data Log {
	[export:]
	date? created = 1

	[ui:format="YYYY/MM/DD", "fd"]
	[export:type="text"]
	date? logged = 2

	[export:format="@"]
	uint64 external_id = 3

	[export:format="#,##0"]
	uint64 count = 4

	[export:type="number"]
	int64? balance = 5
}
`)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"hbuf_export_options.go", "report.export.go"} {
		code, err := os.ReadFile(filepath.Join(dir, "example", file))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := format.Source(code); err != nil {
			t.Fatalf("%s: %v\n%s", file, err, code)
		}
		if file == "hbuf_export_options.go" {
			if !strings.Contains(string(code), "type ExportOption = struct") || !strings.Contains(string(code), "type ExportColumn = struct") {
				t.Error("导出配置需要跨包兼容的结构体别名")
			}
			continue
		}
		for _, want := range []string{
			"func (g Report) ExportOptions(key string) ExportOption",
			"HeaderHeight: 26, RowHeight: 20, HeaderBold: false",
			`HeaderColor: "#FAFAFA", HeaderBgColor: "#004488", HeaderAlign: "left"`,
			`case "short":
		options.Columns = []ExportColumn{
			{Type: "text", Format: "@", Width: 18, Bold: true},
			{Format: "yyyy/mm/dd", Width: 14, Align: "center"},
		}`,
			`Format: "yyyy-mm-dd hh:mm:ss", Width: 18`,
			`Format: "yyyy/mm/dd hh:mm:ss", Width: 18`,
			`Format: "yyyy/mm/dd hh:mm:ss", Width: 22, Align: "center"`,
			`Type: "number", Format: "#,##0.00", Width: 18, Align: "right"`,
			`Vertical: "top", Wrap: true, Font: "Arial", FontSize: 11.5, Bold: true, Italic: true, Color: "#ABCDEF", BgColor: "#998877", Border: "thin"`,
			`loc := time.FixedZone("", int(zoneOffset/1000))`,
			"list[0] = fmt.Sprint(g.GetOrderId())", "list[1] = g.GetDay().In(loc)", "list[2] = g.GetCreated().In(loc)",
			"amount := g.GetAmount()", "!amount.Equal(rounded)", "list[4] = amount.String()", "list[4] = number",
			`list[1] = g.GetLogged().In(loc).Format("2006/01/02")`, "list[2] = fmt.Sprint(g.GetExternalId())",
			"if n := g.GetCount(); n >= 1_000_000_000_000_000 {", "list[3] = fmt.Sprint(n)",
			"if n := g.GetBalance(); n >= 1_000_000_000_000_000 || n <= -1_000_000_000_000_000 {", "list[4] = n",
		} {
			if !strings.Contains(string(code), want) {
				t.Errorf("缺少 %q", want)
			}
		}
	}
}

// TestExportDateFormat 覆盖管理端现有的日期格式、中文和毫秒。
func TestExportDateFormat(t *testing.T) {
	for input, want := range map[string]string{
		"yyyy-mm-dd hh:mm:ss": "yyyy-mm-dd hh:mm:ss",
		"YYYY/MM/DD HH:mm:ss": "yyyy/mm/dd hh:mm:ss",
		"YYYY/MM/DD HH:mm":    "yyyy/mm/dd hh:mm",
		"YYYY/MM/DD":          "yyyy/mm/dd",
		"YYYY-MM-DD HH:mm:ss": "yyyy-mm-dd hh:mm:ss",
		"YYYY-MM-DD":          "yyyy-mm-dd",
		"HH:mm:ss.SSS":        "hh:mm:ss.000",
		"YYYY年M月D日":           `yyyy"年"m"月"d"日"`,
	} {
		if got, err := exportTimeFormat(input, false); err != nil || got != want {
			t.Errorf("%s => %q, %v, 期望 %q", input, got, err, want)
		}
	}
}

// TestExportInvalid 无效的样式需在生成阶段报告源文件位置。
func TestExportInvalid(t *testing.T) {
	for _, field := range []string{
		"[export:width=\"256\"]\nstring value",
		"[export:width=\"NaN\"]\nstring value",
		"[export:type=\"number\"; format=\"@\"]\nint64 value",
		"[export:format=\"mm\"]\ndate value",
		"[export:align=\"right\", \"left\"]\nstring value",
		"[export:color=\"white\"]\nstring value",
		"[export:bold=\"yes\"]\nstring value",
		"[export:type=\"number\"]\nstring value",
		"[export:headerHeight=\"20\"]\nstring value",
		"[export:format=\"YY\"]\ndate value",
		"[export:filter=\"\"]\nstring value",
	} {
		_, err := buildExportTest(t, "package go = \"example\"\n[export:]\ndata Report {\n"+field+" = 1\n}\n")
		if err == nil || !strings.Contains(err.Error(), "report.hbuf:") || !strings.Contains(err.Error(), "export") {
			t.Errorf("%s 未正确报告错误: %v", field, err)
		}
	}
}
