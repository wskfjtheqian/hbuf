package golang

import (
	"go/format"
	"hbuf/pkg/build"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVerifyFieldRef 检查继承、部分更新和不同类型的跨字段比较。
func TestVerifyFieldRef(t *testing.T) {
	const source = `package go = "example"

enum ErrorCode {
	[format:val="> 0"]
	positive = 1
	[format:val="<= $max_code"]
	rangeError = 2
	[format:val="> 1970-01-01T00:00:00Z", "< $end_time"]
	timeError = 3
	[format:val=">= $cost"]
	priceError = 4
	[format:val="== $name"]
	nameError = 5
	[format:val="!= $hidden"]
	visibleError = 6
}

[verify:]
data Base {
	[verify:format="ErrorCode.positive"]
	int32? max_code = 1
}

[verify:]
data Report:Base = 1 {
	[verify:format="ErrorCode.positive", "ErrorCode.rangeError"]
	int32? min_code = 1
	date? end_time = 2
	[verify:format="ErrorCode.timeError"]
	date start_time = 3
	decimal cost = 4
	[verify:format="ErrorCode.priceError"]
	decimal price = 5
	string name = 6
	[verify:format="ErrorCode.nameError"]
	string nickname = 7
	bool hidden = 8
	[verify:format="ErrorCode.visibleError"]
	bool visible = 9
}`
	dir := t.TempDir()
	input := filepath.Join(dir, "report.hbuf")
	if err := os.WriteFile(input, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	build.AddBuildType("go", Build)
	if err := build.Build(dir, input, "go", "", true, ""); err != nil {
		t.Fatal(err)
	}
	code, err := os.ReadFile(filepath.Join(dir, "example", "report.verify.go"))
	if err != nil {
		t.Fatal(err)
	}
	formatted, err := format.Source(code)
	if err != nil {
		t.Fatalf("%v\n%s", err, code)
	}
	output := string(formatted)
	for _, want := range []string{
		"var baseVerifyMaps =", "i.GetMinCode() > 0",
		`(len(fields) == 0 || slices.Contains(fields, "max_code")) && i.MaxCode != nil && !(i.GetMinCode() <= i.GetMaxCode())`,
		`if len(fields) == 0 || slices.Contains(fields, "min_code")`,
		"i.GetStartTime().UnixMilli() > 0",
		"i.EndTime != nil && !(i.GetStartTime().UnixMilli() < i.GetEndTime().UnixMilli())",
		"i.GetPrice().Cmp(i.GetCost()) >= 0", "i.GetNickname() == i.GetName()", "i.GetVisible() != i.GetHidden()",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("生成代码缺少 %q", want)
		}
	}
	maxIndex := strings.Index(output, "if err := i.VerifyMaxCode(ctx, fields...)")
	minIndex := strings.Index(output, "if err := i.VerifyMinCode(ctx, fields...)")
	if maxIndex < 0 || minIndex <= maxIndex {
		t.Error("未按声明顺序校验或未透传变更字段")
	}
}
