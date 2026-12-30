package golang

import (
	"bytes"
	"fmt"
	"go/format"
	"go/printer"
	ast "hbuf/pkg/ast"
	"hbuf/pkg/build"
	"hbuf/pkg/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var _types = map[build.BaseType]string{
	build.Int8: "int8", build.Int16: "int16", build.Int32: "int32", build.Int64: "int64", build.Uint8: "uint8",
	build.Uint16: "uint16", build.Uint32: "uint32", build.Uint64: "uint64", build.Bool: "bool", build.Float: "float32",
	build.Double: "float64", build.String: "string", build.Date: "time.Time", build.Decimal: "decimal.Decimal", build.Bytes: "[]byte",
}
var _typesDefaultValue = map[build.BaseType]string{
	build.Int8:    "int8(0)",
	build.Int16:   "int16(0)",
	build.Int32:   "int32(0)",
	build.Int64:   "int64(0)",
	build.Uint8:   "uint8(0)",
	build.Uint16:  "uint16(0)",
	build.Uint32:  "uint32(0)",
	build.Uint64:  "uint64(0)",
	build.Bool:    "false",
	build.Float:   "float32(0)",
	build.Double:  "float64(0)",
	build.String:  "\"\"",
	build.Date:    "time.Time{}",
	build.Decimal: "decimal.Zero",
	build.Bytes:   "nil",
}

type GoWriter struct {
	data     *build.Writer
	enum     *build.Writer
	server   *build.Writer
	database *build.Writer
	verify   *build.Writer
	encoder  *build.Writer
	export   *build.Writer
	mq       *build.Writer
	packages string
}

func (w *GoWriter) SetPackages(s string) {
	w.data.Packages = s
	w.enum.Packages = s
	w.server.Packages = s
	w.database.Packages = s
	w.verify.Packages = s
	w.encoder.Packages = s
	w.export.Packages = s
	w.mq.Packages = s
	w.packages = s
}

func (w *GoWriter) SetPath(file *ast.File) {
	w.data.File = file
	w.enum.File = file
	w.server.File = file
	w.database.File = file
	w.verify.File = file
	w.export.File = file
	w.mq.File = file
	w.encoder.File = file
}

func NewGoWriter() *GoWriter {
	return &GoWriter{
		data:     build.NewWriter(),
		enum:     build.NewWriter(),
		server:   build.NewWriter(),
		database: build.NewWriter(),
		verify:   build.NewWriter(),
		encoder:  build.NewWriter(),
		export:   build.NewWriter(),
		mq:       build.NewWriter(),
	}
}

type Builder struct {
	build    *build.Builder
	pkg      *ast.Package
	packages string
	fSet     *token.FileSet
}

func Build(file *ast.File, fSet *token.FileSet, param *build.Param) error {
	b := Builder{
		fSet:  fSet,
		build: param.GetBuilder(),
		pkg:   param.GetPkg(),
	}
	b.packages = param.GetPack()
	dst := NewGoWriter()
	err := b.Node(dst, fSet, file)
	if err != nil {
		return err
	}
	if 0 == len(dst.packages) {
		return nil
	}

	dir, name := filepath.Split(param.GetOut())
	name = name[:len(name)-len(".hbuf")]
	packs := strings.Split(dst.packages, ".")
	for _, pack := range packs {
		dir = filepath.Join(dir, pack)
	}

	err = os.MkdirAll(dir, os.ModePerm)
	if err != nil {
		return err
	}

	if 0 < dst.data.GetCode().Len() {
		err := b.writerFile(dst.data, dst.data.Packages, filepath.Join(dir, name+".data.go"), 1)
		if err != nil {
			return err
		}
	}
	if 0 < dst.enum.GetCode().Len() {
		err = b.writerFile(dst.enum, dst.enum.Packages, filepath.Join(dir, name+".enum.go"), 0)
		if err != nil {
			return err
		}
	}
	if 0 < dst.server.GetCode().Len() {
		err = b.writerFile(dst.server, dst.server.Packages, filepath.Join(dir, name+".server.go"), 0)
		if err != nil {
			return err
		}
	}
	if 0 < dst.database.GetCode().Len() {
		err = b.writerFile(dst.database, dst.database.Packages, filepath.Join(dir, name+".database.go"), 0)
		if err != nil {
			return err
		}
	}
	if 0 < dst.verify.GetCode().Len() {
		err = b.writerFile(dst.verify, dst.verify.Packages, filepath.Join(dir, name+".verify.go"), 0)
		if err != nil {
			return err
		}
	}
	if 0 < dst.encoder.GetCode().Len() {
		err = b.writerFile(dst.encoder, dst.encoder.Packages, filepath.Join(dir, name+".encoder.go"), 0)
		if err != nil {
			return err
		}
	}
	if 0 < dst.export.GetCode().Len() {
		if err := writeExportTypes(dir, dst.packages, param.GetOutMap()); err != nil {
			return err
		}
		err = b.writerFile(dst.export, dst.export.Packages, filepath.Join(dir, name+".export.go"), 0)
		if err != nil {
			return err
		}
	}
	if 0 < dst.mq.GetCode().Len() {
		err = b.writerFile(dst.mq, dst.mq.Packages, filepath.Join(dir, name+".mq.go"), 0)
		if err != nil {
			return err
		}
	}

	return nil
}

func (b *Builder) writerFile(data *build.Writer, packages string, out string, i int) error {
	var fc bytes.Buffer
	fc.WriteString("package " + packages + "\n\n")

	if 0 < len(data.GetImports()) {
		fc.WriteString("import (\n")
		imps1 := make(map[string]string, len(data.GetImports()))
		imps2 := make(map[string]string, len(data.GetImports()))
		for key, val := range data.GetImports() {
			temp := ""
			for k, _ := range val {
				if len(k) > 0 {
					temp = k
					break
				}
			}
			if len(temp) == 0 {
				imps1[key] = ""
			} else {
				imps2[temp] = key
			}
		}

		imp1 := build.GetMapKeys(imps1)
		sort.Strings(imp1)
		for _, key := range imp1 {
			fc.WriteString("\t\"" + key + "\"\n")
		}

		if len(imps2) > 0 {
			fc.WriteString("\n")

			imp2 := build.GetMapKeys(imps2)
			sort.Strings(imp2)
			for _, key := range imp2 {
				fc.WriteString("\t" + key + " \"" + imps2[key] + "\"\n")
			}
		}
		fc.WriteString(")\n\n")
	}
	code := data.GetCode().String()
	fc.WriteString(code[:len(code)-1])
	return writeGoFile(out, fc.Bytes())
}

// writeGoFile 保留已有文件的排版，新文件使用 gofmt 格式。
func writeGoFile(path string, code []byte) error {
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if bytes.Equal(old, code) {
		return nil
	}
	formatted, err := format.Source(code)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if len(old) > 0 {
		prev, err := format.Source(old)
		if err == nil && bytes.Equal(prev, formatted) {
			return nil
		}
		if err == nil && !bytes.Equal(prev, old) {
			// 历史文件未使用 gofmt，内容改变时沿用原生成模板。
			formatted = code
		}
	}
	return os.WriteFile(path, formatted, 0666)
}

func (b *Builder) Node(dst *GoWriter, fset *token.FileSet, node interface{}) error {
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

	val, ok := file.Packages["go"]
	if !ok {
		return nil
	}

	dst.SetPath(file)
	dst.SetPackages(val.Value.Value[1 : len(val.Value.Value)-1])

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

func (b *Builder) printTypeSpec(dst *GoWriter, expr ast.Expr) error {
	switch expr.(type) {
	case *ast.DataType:
		err := b.printDataCode(dst.data, expr.(*ast.DataType))
		if err != nil {
			return err
		}
		err = b.printDatabaseCode(dst.database, expr.(*ast.DataType))
		if err != nil {
			return err
		}
		err = b.printVerifyCode(dst.verify, expr.(*ast.DataType))
		if err != nil {
			return err
		}
		err = b.printExportCode(dst.export, expr.(*ast.DataType))
		if err != nil {
			return err
		}
		err = b.printMqCode(dst.mq, expr.(*ast.DataType))
		if err != nil {
			return err
		}
	case *ast.ServerType:
		err := b.printServerCode(dst.server, expr.(*ast.ServerType))
		if err != nil {
			return err
		}

	case *ast.EnumType:
		printEnumCode(dst.enum, expr.(*ast.EnumType))
	}
	return nil
}

func (b *Builder) printType(dst *build.Writer, expr ast.Expr, b2 bool) {
	switch expr.(type) {
	case *ast.Ident:
		t := expr.(*ast.Ident)
		if nil != t.Obj {
			pack := b.getPackage(dst, expr)
			dst.Code(pack + (expr.(*ast.Ident)).Name)
		} else {
			if build.Date == build.BaseType((expr.(*ast.Ident)).Name) {
				dst.Import("time")
			} else if build.Decimal == build.BaseType((expr.(*ast.Ident)).Name) {
				dst.Import("github.com/shopspring/decimal")
			}
			dst.Code(_types[build.BaseType((expr.(*ast.Ident)).Name)])
		}
	case *ast.ArrayType:
		ar := expr.(*ast.ArrayType)
		dst.Code("[]")
		b.printType(dst, ar.VType, true)
	case *ast.MapType:
		ma := expr.(*ast.MapType)
		dst.Code("map[")
		b.printType(dst, ma.Key, true)
		dst.Code("]")
		b.printType(dst, ma.VType, true)
	case *ast.VarType:
		t := expr.(*ast.VarType)
		if b2 && t.Empty {
			dst.Code("*")
		}
		b.printType(dst, t.Type(), true)
	}
}

func (b *Builder) getPackage(dst *build.Writer, expr ast.Expr) string {
	file := (expr.(*ast.Ident)).Obj.Data
	switch file.(type) {
	case *ast.File:
		break
	default:
		return ""
	}

	val, ok := (file.(*ast.File)).Packages["go"]
	if !ok {
		return ""
	}

	pack := val.Value.Value[1 : len(val.Value.Value)-1]
	if 0 == len(pack) {
		return ""
	}

	if pack == dst.Packages {
		return ""
	}

	packs := strings.Split(pack, ".")
	pack = packs[len(packs)-1]

	dst.Import(b.packages+pack, "")
	return pack + "."
}

func (b *Builder) getFile(name *ast.Ident) *ast.File {
	return name.Obj.Data.(*ast.File)
}

func (b *Builder) getLimit(fields []*build.DBField) (*build.DBField, bool) {
	for _, field := range fields {
		if 0 < len(field.DB.Limit) {
			return field, true
		}
	}
	return nil, false
}

func (b *Builder) getOffset(fields []*build.DBField) (*build.DBField, bool) {
	for _, field := range fields {
		if 0 < len(field.DB.Offset) {
			return field, true
		}
	}
	return nil, false
}

func (b *Builder) getKey(dst *build.Writer, fields []*build.DBField, name string) (*build.Writer, *build.Writer, bool) {
	param := build.NewWriter()
	param.Packages = dst.Packages
	where := build.NewWriter()
	where.Packages = dst.Packages

	for _, field := range fields {
		if field.Field.Name.Name == name {
			where.Code(build.StringToFirstLower(field.Field.Name.Name))
			b.printType(param, field.Field.Type, false)
			return param, where, true
		}
	}
	return param, where, false
}

func (b *Builder) converter(field *build.DBField, name string) string {
	fName := build.StringToHumpName(field.Field.Name.Name)
	if "json" == field.DB.Converter {
		return "db.NewJson(&" + name + "." + fName + ")"
	}
	if "string" == field.DB.Converter {
		return "db.NewString(&" + name + "." + fName + ")"
	}

	return "&" + name + "." + fName
}
