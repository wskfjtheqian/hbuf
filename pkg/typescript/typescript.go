package ts

import (
	"bytes"
	"go/printer"
	"hbuf/pkg/ast"
	"hbuf/pkg/build"
	"hbuf/pkg/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var _types = map[build.BaseType]string{
	build.Int8: "number", build.Int16: "number", build.Int32: "number", build.Int64: "bigint", build.Uint8: "number",
	build.Uint16: "number", build.Uint32: "number", build.Uint64: "bigint", build.Bool: "boolean", build.Float: "number",
	build.Double: "number", build.String: "string", build.Date: "Date", build.Decimal: "Decimal", build.Bytes: "Uint8Array",
}

var _typesValue = map[build.BaseType]string{
	build.Int8: "0", build.Int16: "0", build.Int32: "0", build.Int64: "BigInt(0)", build.Uint8: "0",
	build.Uint16: "0", build.Uint32: "0", build.Uint64: "BigInt(0)", build.Bool: "false", build.Float: "0.0",
	build.Double: "0.0", build.String: "\"\"", build.Date: "new Date()", build.Decimal: "new Decimal(0)", build.Bytes: "new Uint8Array()",
}

type DartWriter struct {
	data   *build.Writer
	enum   *build.Writer
	server *build.Writer
	ui     *build.Writer
	lang   *build.Writer
	verify *build.Writer
	path   string
}

func (g *DartWriter) SetPath(s *ast.File) {
	g.path = s.Path
	g.data.File = s
	g.enum.File = s
	g.server.File = s
	g.ui.File = s
	g.lang.File = s
	g.verify.File = s
}

func NewGoWriter() *DartWriter {
	return &DartWriter{
		data:   build.NewWriter(),
		enum:   build.NewWriter(),
		server: build.NewWriter(),
		ui:     build.NewWriter(),
		lang:   build.NewWriter(),
		verify: build.NewWriter(),
	}
}

type Builder struct {
	lang   map[string]struct{}
	pkg    *ast.Package
	fSet   *token.FileSet
	outMap map[string]bool
}

func Build(file *ast.File, fSet *token.FileSet, param *build.Param) error {
	b := Builder{
		fSet:   fSet,
		lang:   map[string]struct{}{},
		pkg:    param.GetPkg(),
		outMap: param.GetOutMap(),
	}
	dst := NewGoWriter()
	err := b.Node(dst, fSet, file)
	if err != nil {
		return err
	}

	if 0 == len(dst.path) {
		return nil
	}

	dir, name := filepath.Split(param.GetOut())
	name = name[:len(name)-len(".hbuf")]

	err = os.MkdirAll(dir, os.ModePerm)
	if err != nil {
		return err
	}

	if 0 < dst.data.GetCode().Len() {
		err := writerFile(dst.data, filepath.Join(dir, name+".data.ts"))
		if err != nil {
			return err
		}
	}
	if 0 < dst.enum.GetCode().Len() {
		err = writerFile(dst.enum, filepath.Join(dir, name+".enum.ts"))
		if err != nil {
			return err
		}
	}
	if 0 < dst.server.GetCode().Len() {
		err = writerFile(dst.server, filepath.Join(dir, name+".server.ts"))
		if err != nil {
			return err
		}
	}
	printLanguage(dst.ui.GetLangMap(), dst.lang)
	if 0 < dst.lang.GetCode().Len() {
		err = writerFile(dst.lang, filepath.Join(dir, name+".lang.ts"))
		if err != nil {
			return err
		}
	}

	if 0 < dst.ui.GetCode().Len() {
		err = writerFile(dst.ui, filepath.Join(dir, name+".ui.tsx"))
		if err != nil {
			return err
		}
	}
	if 0 < dst.verify.GetCode().Len() {
		err = writerFile(dst.verify, filepath.Join(dir, name+".verify.ts"))
		if err != nil {
			return err
		}
	}
	return nil
}

func (b *Builder) GetDataType(file *ast.File, name string) *ast.Object {
	if obj := file.Scope.Lookup(name); nil != obj {
		switch obj.Decl.(type) {
		case *ast.TypeSpec:
			t := (obj.Decl.(*ast.TypeSpec)).Type
			switch t.(type) {
			case *ast.DataType:
				return obj
			case *ast.EnumType:
				return obj
			}
		}
	}
	for _, spec := range file.Imports {
		if f, ok := b.pkg.Files[spec.Path.Value]; ok {
			if obj := f.Scope.Lookup(name); nil != obj {
				switch obj.Decl.(type) {
				case *ast.TypeSpec:
					t := (obj.Decl.(*ast.TypeSpec)).Type
					switch t.(type) {
					case *ast.DataType:
						return obj
					case *ast.EnumType:
						return obj
					}
				}
			}
		}
	}
	return nil
}

// 仅兼容旧生成器在导入项和表单 model 后写入的空白。
var oldEntry = regexp.MustCompile(`(?m)^(?:    (?:type )?\w+, |\t\tmodel: \w+\t)$`)
var cleanEntry = regexp.MustCompile(`(?m)^(?:    (?:type )?\w+,|\t\tmodel: \w+)$`)
var formModel = regexp.MustCompile(`(?m)^\t\tmodel: \w+\n\t},\n\tsetup\(`)

func writerFile(data *build.Writer, out string) error {
	old, err := os.ReadFile(out)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	legacy := oldEntry.Match(old) && !cleanEntry.Match(old)
	var fc bytes.Buffer
	if 0 < len(data.GetImports()) {
		imps := make([]string, len(data.GetImports()))

		temp := data.GetImports()
		i := 0
		for key, _ := range temp {
			imps[i] = key
			i++
		}
		sort.Strings(imps)
		for _, val := range imps {

			if strings.LastIndex(out, strings.ReplaceAll(val, "./", string(filepath.Separator))) != -1 {
				continue
			}
			fc.WriteString("import {")

			maps := temp[val]
			keys := build.GetMapKeys(maps)
			sort.Strings(keys)
			for index, key := range keys {
				line := "\n    "
				if maps[key] == 0 {
					line += "type "
				}
				line += key
				if index < len(keys)-1 {
					line += ","
					if legacy || bytes.Contains(old, []byte(line+" \n")) {
						line += " "
					}
				}
				fc.WriteString(line)
			}
			fc.WriteString("\n} from \"" + val + "\"\n")
		}
	}
	fc.WriteString("\n")

	body := data.GetCode().String()
	if len(old) > 0 && filepath.Ext(out) == ".tsx" {
		body = formModel.ReplaceAllStringFunc(body, func(block string) string {
			padded := strings.Replace(block, "\n", "\t\n", 1)
			if legacy || bytes.Contains(old, []byte(padded)) {
				return padded
			}
			return block
		})
	}
	fc.WriteString(body)
	if bytes.Equal(old, fc.Bytes()) {
		return nil
	}
	return os.WriteFile(out, fc.Bytes(), 0666)
}

func (b *Builder) Node(dst *DartWriter, fset *token.FileSet, node interface{}) error {
	var file *ast.File
	switch n := node.(type) {
	case *ast.File:
		file = n
	case *printer.CommentedNode:
		if f, ok := n.Node.(*ast.File); ok {
			file = f
			//cnode = n
		}
	}

	dst.SetPath(file)

	for _, s := range file.Specs {
		switch s.(type) {
		case *ast.ImportSpec:
		case *ast.TypeSpec:
			err := b.printTypeSpec(dst, (s.(*ast.TypeSpec)).Type)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *Builder) printTypeSpec(dst *DartWriter, expr ast.Expr) error {
	switch expr.(type) {
	case *ast.DataType:
		err := b.printDataCode(dst.data, expr.(*ast.DataType))
		if err != nil {
			return err
		}

		if len(b.outMap) == 0 || b.outMap["U"] {
			if err := b.printFormCode(dst.ui, expr); err != nil {
				return err
			}
		}

		if len(b.outMap) == 0 || b.outMap["V"] {
			err = b.printVerifyCode(dst.verify, expr.(*ast.DataType))
			if err != nil {
				return err
			}
		}
	case *ast.ServerType:
		if len(b.outMap) == 0 || b.outMap["S"] {
			b.printServerCode(dst.server, expr.(*ast.ServerType))
		}
	case *ast.EnumType:
		b.printEnumCode(dst.enum, expr.(*ast.EnumType))
		if len(b.outMap) == 0 || b.outMap["U"] {
			b.printFormCode(dst.ui, expr)
		}
	}
	return nil
}

func (b *Builder) printType(dst *build.Writer, expr ast.Expr, notEmpty bool, isRecordKey bool, isType bool) {
	switch expr.(type) {
	case *ast.Ident:
		t := expr.(*ast.Ident)
		if nil != t.Obj {
			if isRecordKey {
				dst.Code("number")
			} else {
				b.getPackage(dst, expr, "", isType, false, "", "")
				dst.Code(expr.(*ast.Ident).Name)
			}
		} else {
			if isRecordKey {
				if build.Decimal == build.BaseType((expr.(*ast.Ident).Name)) {
					dst.Code("string")
				} else if build.Int64 == build.BaseType((expr.(*ast.Ident).Name)) || build.Uint64 == build.BaseType((expr.(*ast.Ident).Name)) {
					dst.Code("string")
				} else if build.Date == build.BaseType((expr.(*ast.Ident).Name)) {
					dst.Code("number")
				} else {
					dst.Code(_types[build.BaseType((expr.(*ast.Ident).Name))])
				}
			} else {
				if build.Decimal == build.BaseType((expr.(*ast.Ident).Name)) {
					dst.Import("decimal.js", "Decimal")
				} else if build.Int64 == build.BaseType((expr.(*ast.Ident).Name)) || build.Uint64 == build.BaseType((expr.(*ast.Ident).Name)) {
				}
				dst.Code(_types[build.BaseType((expr.(*ast.Ident).Name))])
			}
		}
	case *ast.ArrayType:
		ar := expr.(*ast.ArrayType)
		dst.Code("(")
		b.printType(dst, ar.VType, false, false, isType)
		dst.Code(")[]")
		if ar.Empty && !notEmpty {
			dst.Code(" | null")
		}
	case *ast.MapType:
		ma := expr.(*ast.MapType)
		dst.Code("Record<(")
		b.printType(dst, ma.Key, false, true, isType)
		dst.Code("), (")
		b.printType(dst, ma.VType, false, false, isType)
		dst.Code(")>")
		if ma.Empty && !notEmpty {
			dst.Code(" | null")
		}
	case *ast.VarType:
		t := expr.(*ast.VarType)
		b.printType(dst, t.Type(), t.Empty, isRecordKey, isType)
		if t.Empty && !notEmpty {
			dst.Code(" | null")
		}
	}
	return
}

func (b *Builder) getPackage(dst *build.Writer, expr ast.Expr, s string, typ bool, ui bool, s2 string, lz string) {
	file := (expr.(*ast.Ident)).Obj.Data
	switch file.(type) {
	case *ast.File:
		break
	default:
		return
	}

	_, name := filepath.Split(file.(*ast.File).Path)
	name = name[:len(name)-len(".hbuf")]
	if 0 < len(s) {
		name = name + "." + s
	} else if ui {
		name = name + ".ui"
	} else {
		switch (expr.(*ast.Ident)).Obj.Kind {
		case ast.Data:
			name = name + ".data"
		case ast.Enum:
			name = name + ".enum"
		case ast.Server:
			name = name + ".server"
		}
	}
	if typ {
		dst.Import("./"+name, "type "+s2+expr.(*ast.Ident).Name+lz)
	} else {
		dst.Import("./"+name, s2+expr.(*ast.Ident).Name+lz)
	}
	return

}

func (b *Builder) printDefault(dst *build.Writer, expr ast.Expr, notEmpty bool) string {
	switch expr.(type) {
	case *ast.Ident:
		t := expr.(*ast.Ident)
		if nil != t.Obj {
			if ast.Enum == t.Obj.Kind {
				b.getPackage(dst, expr, "", false, false, "", "")
				dst.Code(expr.(*ast.Ident).Name)
				dst.Code(".valueOf(0)")
			} else {
				dst.Code("new ")
				b.getPackage(dst, expr, "", false, false, "", "")
				dst.Code(expr.(*ast.Ident).Name)
				dst.Code("()")
			}
		} else {
			if build.Decimal == build.BaseType((expr.(*ast.Ident).Name)) {
				dst.Import("decimal.js", "Decimal")
			} else if build.Int64 == build.BaseType((expr.(*ast.Ident).Name)) || build.Uint64 == build.BaseType((expr.(*ast.Ident).Name)) {
			}
			dst.Code(_typesValue[build.BaseType((expr.(*ast.Ident).Name))])
		}
	case *ast.ArrayType:
		ar := expr.(*ast.ArrayType)
		if ar.Empty && !notEmpty {
			dst.Code("null")
		} else {
			dst.Code("[]")
		}
	case *ast.MapType:
		ma := expr.(*ast.MapType)
		if ma.Empty && !notEmpty {
			dst.Code("null")
		} else {
			dst.Code("{}")
		}
	case *ast.VarType:
		t := expr.(*ast.VarType)
		if t.Empty && !notEmpty {
			dst.Code("null")
		} else {
			b.printDefault(dst, t.Type(), t.Empty)
		}
	}
	return ""
}

func (b *Builder) langValueLen(fl map[string][]string) int {
	l := 0
	for _, val := range fl {
		if len(val) > l {
			l = len(val)
		}
	}
	return l
}
