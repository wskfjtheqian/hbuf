package build_test

import (
	"fmt"
	"hbuf/pkg/build"
	"hbuf/pkg/golang"
	ts "hbuf/pkg/typescript"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInvalidFieldRef 确保两个生成目标都拒绝无效的字段引用。
func TestInvalidFieldRef(t *testing.T) {
	build.AddBuildType("go", golang.Build)
	build.AddBuildType("ts", ts.Build)
	for _, tc := range []struct{ name, left, right, rule, want string }{
		{"missing", "int32", "int32", `val="<= $missing"`, "Unknown comparison field"},
		{"expression", "int32", "int32", `val="<= $high + 1"`, "Unknown comparison field"},
		{"missingOperator", "int32", "int32", `val="$high"`, "Invalid field reference"},
		{"invalidOperator", "int32", "int32", `val="= $high"`, "Invalid field reference"},
		{"empty", "int32", "int32", `val="<= $"`, "Unknown comparison field"},
		{"self", "int32", "int32", `val="== $low"`, "itself"},
		{"type", "int32", "string", `val="< $high"`, "Incompatible comparison"},
		{"array", "int32[]", "int32[]", `val="!= $high"`, "Incompatible comparison"},
		{"map", "int32<string>", "int32<string>", `val="== $high"`, "Incompatible comparison"},
		{"enum", "Check", "Check", `val="== $high"`, "Incompatible comparison"},
		{"bytes", "bytes", "bytes", `val="== $high"`, "Incompatible comparison"},
		{"bool", "bool", "bool", `val="> $high"`, "Incompatible comparison"},
		{"length", "string", "string", `len=">= $high"`, "require format:val"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "example.hbuf")
			src := fmt.Sprintf(`package go = "example"
enum Check {
	[format:%s]
	rangeError = 1
}
[ui:form="true"]
data Range {
	[ui:form="text"]
	[verify:format="Check.rangeError"]
	%s low = 1
	%s high = 2
}`, tc.rule, tc.left, tc.right)
			if err := os.WriteFile(input, []byte(src), 0600); err != nil {
				t.Fatal(err)
			}
			for _, target := range []struct{ lang, list string }{{"go", ""}, {"ts", "V"}, {"ts", "U"}} {
				err := build.Build(dir, input, target.lang, "", true, target.list)
				if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "example.hbuf:") {
					t.Errorf("%s %s: expected %q with position, got %v", target.lang, target.list, tc.want, err)
				}
			}
		})
	}
}

// 继承字段的校验枚举在声明文件中解析，引用可以来自父结构，正则中的 $ 不产生依赖。
func TestInheritedFieldRef(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"codes.hbuf": `package go = "example"
enum Check {
	[format:val="=~ ^[a-z]+$", "==$password", "!= $previous", "== $password"]
	mismatch = 1
}`,
		"base.hbuf": `package go = "example"
import "codes.hbuf"
data Base {
	string password = 1
	string? previous = 2
	[ui:form="text"]
	[verify:format="Check.mismatch"]
	string confirmation = 3
}`,
		"child.hbuf": `package go = "example"
import "base.hbuf"
[ui:form="true"]
[verify:]
data Child:Base = 1 {
	int32 id = 1
}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	build.AddBuildType("go", golang.Build)
	build.AddBuildType("ts", ts.Build)
	for _, target := range []string{"go", "ts"} {
		if err := build.Build(dir, filepath.Join(dir, "child.hbuf"), target, "", true, ""); err != nil {
			t.Fatal(err)
		}
	}
	for file, want := range map[string]string{
		"example/child.verify.go": `regexp.MatchString("^[a-z]+$", i.GetConfirmation())`,
		"child.verify.ts":         `model.previous != null && !(value != model.previous)`,
		"child.ui.tsx":            `watch([() => props.model?.password, () => props.model?.previous],`,
	} {
		code, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(code), want) != 1 {
			t.Errorf("%s: expected %q once", file, want)
		}
	}
}
