package golang

import (
	"bytes"
	"go/format"
	"os"
	"path/filepath"
	"testing"
)

// TestGoFileLayout 验证全量生成保留原有排版，并写入真实的字符串变化。
func TestGoFileLayout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.data.go")
	code := []byte("package test\nvar Value=\"x y\"\n")
	formatted, err := format.Source(code)
	if err != nil {
		t.Fatal(err)
	}
	check := func(input, want []byte) {
		t.Helper()
		if err := writeGoFile(path, input); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("生成结果 %q，期望 %q，错误 %v", got, want, err)
		}
	}
	check(code, formatted)
	check(code, formatted)
	check(bytes.ReplaceAll(code, []byte("x y"), []byte("x  y")), bytes.ReplaceAll(formatted, []byte("x y"), []byte("x  y")))
	if err := os.WriteFile(path, code, 0666); err != nil {
		t.Fatal(err)
	}
	check(formatted, code)
	if err := writeGoFile(path, []byte("package test\nvar =")); err == nil {
		t.Fatal("错误的 Go 代码不应覆盖原文件")
	}
	check(formatted, code)
}
