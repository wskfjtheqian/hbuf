package ts

import (
	"hbuf/pkg/build"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVerifyFieldRef 核对跨字段校验及表单传参，普通校验保持双参数签名。
func TestVerifyFieldRef(t *testing.T) {
	const source = `package go = "example"

enum ErrorCode {
	[format:val="> 0"]
	positive = 1
	[format:val="<= $max_code"]
	outOfRange = 2
	[format:val="== $other_name"]
	nameError = 3
	[format:val="!= $other_flag"]
	flagError = 4
	[format:val=">= 2000-01-01T00:00:00Z"]
	dateError = 5
	[format:val="< $end_time"]
	timeError = 6
	[format:val=">= $cost"; null="true"]
	priceError = 7
}

[ui:form="true"]
data Range {
	[ui:form="text"]
	[verify:format="ErrorCode.positive"]
	int64? max_code = 1
	[ui:form="text"]
	[verify:format="ErrorCode.positive", "ErrorCode.outOfRange"]
	int64? min_code = 2
	string? other_name = 3
	[verify:format="ErrorCode.nameError"]
	string name = 4
	bool? other_flag = 5
	[verify:format="ErrorCode.flagError"]
	bool? flag = 6
	date? end_time = 7
	[verify:format="ErrorCode.dateError", "ErrorCode.timeError"]
	date start_time = 8
	decimal? cost = 9
	[verify:format="ErrorCode.priceError"]
	decimal? price = 10
}
`
	dir := t.TempDir()
	input := filepath.Join(dir, "range.hbuf")
	if err := os.WriteFile(input, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	build.AddBuildType("ts", Build)
	if err := build.Build(dir, input, "ts", "", true, ""); err != nil {
		t.Fatal(err)
	}
	for file, parts := range map[string][]string{
		"range.verify.ts": {
			"verifyRange_MaxCode = (locale: LocaleContext, value: any) =>",
			"verifyRange_MinCode = (locale: LocaleContext, value: any, model: Range, fields?: readonly string[]) =>",
			`if (fields?.length && !fields.includes("min_code")) return callback()`,
			`(!fields?.length || fields.includes("max_code")) && model.maxCode != null`,
			"model.maxCode != null && !val.lte(new Decimal(model.maxCode.toString()))",
			"model.cost != null && !val.gte(new Decimal(model.cost.toString()))",
			"ErrorCode.OUT_OF_RANGE",
			"model.otherName != null && !(value == model.otherName)",
			"model.otherFlag != null && !(value != model.otherFlag)",
			"model.endTime != null && !(val.getTime() < model.endTime.getTime())",
		},
		"range.ui.tsx": {
			"watch([() => props.model?.maxCode]",
			"form?.validateField('minCode')",
			"verifyRange_MaxCode(_locale, model.maxCode), trigger: 'blur'",
			"verifyRange_MinCode(_locale, model.minCode, model), trigger: ['blur', 'change']",
		},
	} {
		out, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		code := string(out)
		for _, part := range parts {
			if !strings.Contains(code, part) {
				t.Errorf("%s 缺少 %q", file, part)
			}
		}
		if strings.Contains(code, "$max_code") || strings.Count(code, "const val = new Date(") > 1 {
			t.Errorf("%s 残留字段表达式或重复声明日期", file)
		}
	}
}
