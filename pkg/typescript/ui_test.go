package ts

import (
	"hbuf/pkg/build"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestElementPlusUI 用实际生成流程核对日期范围、分组标签和枚举样式。
func TestElementPlusUI(t *testing.T) {
	const source = `package go = "example"

[ui:]
enum State {
	[ui:type="primary"; class="active"; tag="pending"]
	sending = 1
	[ui:type="success"]
	sent = 2
	unknown = 3
}

enum Check {
	[format:val="== $color"]
	colorError = 1
}

[ui:form="true"]
data Query {
	[ui:form="date"; format="YYYY/MM/DD"]
	date[] days = 1
	[ui:form="date"; formAttr="shortcuts={[]}", "size='small'", "name={['from','to']}"]
	date[] times = 2
	[ui:form="date"]
	date? created = 3
	[ui:form="radio"]
	State state = 4
	[ui:form="radioButton"]
	State status = 5
	[ui:form="color"]
	string color = 6
	[ui:form="radio", "custom-radio"]
	State custom = 7
	[ui:form="date"; table="text"; formAttr="shortcuts={[]}"]
	date[] event_times = 8
	[ui:form="text"; formAttr="rules={[]}"]
	[verify:format="Check.colorError"]
	string copy_color = 9
}
`
	dir := t.TempDir()
	input := filepath.Join(dir, "query.hbuf")
	if err := os.WriteFile(input, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	build.AddBuildType("ts", Build)
	if err := build.Build(dir, input, "ts", "", true, ""); err != nil {
		t.Fatal(err)
	}
	ui, err := os.ReadFile(filepath.Join(dir, "query.ui.tsx"))
	if err != nil {
		t.Fatal(err)
	}
	code := string(ui)
	for part, count := range map[string]int{
		`shortcutssize`:                               0,
		`name={["daysStart", "daysEnd"]}`:             1,
		`name={["eventTimesStart", "eventTimesEnd"]}`: 1,
		`name={['from','to']}`:                        1,
		`name={`:                                      3,
		`shortcuts={[]}`:                              2,
		`shortcuts={ctx.$datePackerShortcuts(`:        2,
		`size='small'`:                                1,
		`size={props.size}`:                           8,
		`rules={[]}`:                                  1,
		`verifyQuery_CopyColor`:                       0,
		`useFormItem`:                                 0,
		`watch([`:                                     0,
		`for="" class="state"`:                        1,
		`for="" class="status"`:                       1,
		`for="" class="color"`:                        1,
		`for=""`:                                      3,
	} {
		if n := strings.Count(code, part); n != count {
			t.Errorf("%q 出现 %d 次，预期 %d 次", part, n, count)
		}
	}
	enum, err := os.ReadFile(filepath.Join(dir, "query.enum.ts"))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		`new State(1, "Sending", "primary", "active sending", new Set(["pending"]))`,
		`new State(2, "Sent", "success", "sent")`,
		`new State(3, "Unknown", "info", "")`,
	} {
		if !strings.Contains(string(enum), part) {
			t.Errorf("缺少 %q", part)
		}
	}
}
