package golang

import (
	"hbuf/pkg/ast"
	"hbuf/pkg/build"
	"strconv"
	"time"
)

func (b *Builder) printVerifyCode(dst *build.Writer, data *ast.DataType) error {
	dst.Import("context")
	hasRef, err := b.printVerifyFieldCode(dst, data)
	if err != nil {
		return err
	}

	verify, err := build.GetVerify(data.Tags, dst.File, b.GetDataType)
	if err != nil {
		return err
	}
	if nil == verify {
		return nil
	}

	if hasRef {
		return b.printOrderedVerifyCode(dst, data)
	}
	return b.printVerifyDataCode(dst, data)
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
					case *ast.ServerType:
						return obj
					}
				}
			}
		}
	}
	return nil
}

func (b *Builder) printVerifyFieldCode(dst *build.Writer, data *ast.DataType) (bool, error) {
	dName := build.StringToHumpName(data.Name.Name)
	hasRef := false
	err := build.EnumField(data, func(field *ast.Field, owner *ast.DataType) error {
		fName := build.StringToHumpName(field.Name.Name)

		verify, err := build.GetFieldVerify(owner, field, dst.File, b.GetDataType)
		if err != nil {
			return err
		}
		if nil == verify {
			return nil
		}

		dst.Code("func (i *" + dName + ") Verify" + fName + "(ctx context.Context, fields ...string) error {\n")

		if len(verify.Refs) > 0 {
			hasRef = true
			dst.Import("slices")
			dst.Tab(1).Code("if len(fields) > 0 && !slices.Contains(fields, ").Code(strconv.Quote(field.Name.Name)).Code(") { return nil }\n")
		}
		for i, val := range verify.GetFormat() {
			f := val.Format
			if f == nil {
				continue
			}
			if build.IsNil(field.Type) && i == 0 {
				dst.Tab(1).Code("if nil == i." + fName)
				if build.GetBaseType(field.Type) == build.String {
					dst.Code(" || len(i.Get" + fName + "()) == 0")
				}
				dst.Code(" {\n")
				if f.Null {
					dst.Tab(2).Code("return nil\n")
				} else {
					b.printVerifyError(dst, val)
				}
				dst.Tab(1).Code("}\n")
			}

			if build.IsEnum(field.Type) {
				dst.Tab(1).Code("if 0 == len(i.Get" + fName + "().ToName()) {\n")
				b.printVerifyError(dst, val)
				dst.Tab(1).Code("}\n")
				continue
			}
			if build.IsArray(field.Type) || build.GetBaseType(field.Type) == build.String {
				for _, item := range f.Len {
					length := "len(i." + fName + ")"
					if !build.IsArray(field.Type) {
						dst.Import("unicode/utf8")
						length = "utf8.RuneCountInString(i.Get" + fName + "())"
					}
					dst.Tab(1).Code("if !(").Code(length).Code(" ").Code(b.getOperator(item.Op)).Code(" ").Code(item.Val).Code(") {\n")
					b.printVerifyError(dst, val)
					dst.Tab(1).Code("}\n")
				}
			}
			for _, item := range f.Val {
				if err := b.printVerifyValue(dst, field, val, item); err != nil {
					return err
				}
			}
		}

		dst.Tab(1).Code("return nil\n")
		dst.Code("}\n\n")
		return nil
	})
	if err != nil {
		return false, build.ErrorToFileError(err, b.fSet)
	}
	return hasRef, nil
}

func (b *Builder) printVerifyError(dst *build.Writer, val *build.VerifyEnum) {
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hbuf")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hrpc")
	pack := b.getPackage(dst, val.Enum.Name) + build.StringToHumpName(val.Enum.Name.Name) + build.StringToHumpName(val.Item.Name.Name)
	dst.Tab(2).Code("return hrpc.NewResult[hbuf.Data](int32(").Code(pack).Code("), ").Code(pack).Code(".ToName(), nil)\n")
}

// 常量和字段引用按规则声明顺序比较。部分更新时跳过未提交或为空的引用。
func (b *Builder) printVerifyValue(dst *build.Writer, field *ast.Field, val *build.VerifyEnum, item build.Expr) error {
	left := "i.Get" + build.StringToHumpName(field.Name.Name) + "()"
	right := item.Val
	guard := ""
	if item.Ref != nil {
		ref := build.StringToHumpName(item.Ref.Name.Name)
		right = "i.Get" + ref + "()"
		guard = "(len(fields) == 0 || slices.Contains(fields, " + strconv.Quote(item.Ref.Name.Name) + ")) && "
		if build.IsNil(item.Ref.Type) {
			guard += "i." + ref + " != nil && "
		}
	}
	switch build.GetBaseType(field.Type) {
	case build.Decimal:
		if item.Ref == nil {
			dst.Import("github.com/shopspring/decimal")
			right = "decimal.NewFromFloat(" + right + ")"
		}
		left, right = left+".Cmp("+right+")", "0"
	case build.Date:
		left += ".UnixMilli()"
		if item.Ref != nil {
			right += ".UnixMilli()"
		} else {
			date, err := time.Parse("2006-01-02T15:04:05Z", right)
			if err != nil {
				return err
			}
			right = strconv.FormatInt(date.UnixMilli(), 10)
		}
	case build.String:
		if item.Op == build.OperatorMatch || item.Op == build.OperatorNotMatch {
			dst.Import("regexp")
			dst.Tab(1).Code("if match, err := regexp.MatchString(\"").Code(item.Val).Code("\", ").Code(left).Code("); err != nil {\n")
			dst.Tab(2).Code("return err\n")
			dst.Tab(1).Code("} else if false ").Code(b.getMatch(item.Op)).Code(" match {\n")
			b.printVerifyError(dst, val)
			dst.Tab(1).Code("}\n")
			return nil
		}
	default:
		if !build.IsNumber(field.Type) && !(build.IsBool(field.Type) && item.Ref != nil) {
			return nil
		}
	}
	dst.Tab(1).Code("if ").Code(guard).Code("!(").Code(left).Code(" ").Code(b.getOperator(item.Op)).Code(" ").Code(right).Code(") {\n")
	b.printVerifyError(dst, val)
	dst.Tab(1).Code("}\n")
	return nil
}

// printOrderedVerifyCode 按声明顺序校验，保留完整变更字段列表供跨字段规则判断。
func (b *Builder) printOrderedVerifyCode(dst *build.Writer, data *ast.DataType) error {
	dst.Code("func (i *").Code(build.StringToHumpName(data.Name.Name)).Code(") Verify(ctx context.Context, fields ...string) error {\n")
	err := build.EnumField(data, func(field *ast.Field, _ *ast.DataType) error {
		if _, ok := build.GetTag(field.Tags, "verify"); ok {
			dst.Tab(1).Code("if len(fields) == 0 || slices.Contains(fields, ").Code(strconv.Quote(field.Name.Name)).Code(") {\n")
			dst.Tab(2).Code("if err := i.Verify").Code(build.StringToHumpName(field.Name.Name)).Code("(ctx, fields...); err != nil {\n")
			dst.Tab(3).Code("return err\n")
			dst.Tab(2).Code("}\n")
			dst.Tab(1).Code("}\n")
		}
		return nil
	})
	if err != nil {
		return err
	}
	dst.Tab(1).Code("return nil\n")
	dst.Code("}\n")
	return nil
}

func (b *Builder) printVerifyDataCode(dst *build.Writer, data *ast.DataType) error {
	uName := build.StringToHumpName(data.Name.Name)
	lName := build.StringToFirstLower(data.Name.Name)
	b.getPackage(dst, data.Name)

	dst.Code("var ").Code(lName).Code("VerifyMaps = map[string]func(ctx context.Context, i *")
	dst.Code(uName).Code(" ,fields ...string) error {\n")
	err := build.EnumField(data, func(field *ast.Field, data *ast.DataType) error {
		_, ok := build.GetTag(field.Tags, "verify")
		if ok {
			dst.Tab(1).Code("\"").Code(field.Name.Name).Code("\": func(ctx context.Context, i *")
			dst.Code(uName).Code(" ,fields ...string) error {\n")
			dst.Tab(2).Code("return i.Verify").Code(build.StringToHumpName(field.Name.Name)).Code("(ctx, fields...)\n")
			dst.Tab(1).Code("},\n")
		}
		return nil
	})
	if err != nil {
		return err
	}
	dst.Code("}\n\n")

	dst.Tab(0).Code("func (i *").Code(uName).Code(") Verify(ctx context.Context, fields ...string) error {\n")
	dst.Tab(1).Code("if len(fields) == 0 {\n")
	dst.Tab(2).Code("for _, val := range ").Code(lName).Code("VerifyMaps {\n")
	dst.Tab(3).Code("if err := val(ctx, i); err != nil {\n")
	dst.Tab(4).Code("return err\n")
	dst.Tab(3).Code("}\n")
	dst.Tab(2).Code("}\n")
	dst.Tab(2).Code("return nil\n")
	dst.Tab(1).Code("}\n")
	dst.Tab(1).Code("for _, field := range fields {\n")
	dst.Tab(2).Code("if val, ok := ").Code(lName).Code("VerifyMaps[field]; ok {\n")
	dst.Tab(3).Code("if err := val(ctx, i); err != nil {\n")
	dst.Tab(4).Code("return err\n")
	dst.Tab(3).Code("}\n")
	dst.Tab(2).Code("}\n")
	dst.Tab(1).Code("}\n")
	dst.Tab(1).Code("return nil\n")
	dst.Tab(0).Code("}\n")
	return nil
}

func (b *Builder) getOperator(op build.Operator) string {
	if build.OperatorGt == op {
		return ">"
	} else if build.OperatorLt == op {
		return "<"
	} else if build.OperatorGte == op {
		return ">="
	} else if build.OperatorLte == op {
		return "<="
	} else if build.OperatorEq == op {
		return "=="
	} else if build.OperatorNeq == op {
		return "!="
	} else {
		//TODO 处理错误
	}
	return ""
}

func (b *Builder) getMatch(op build.Operator) string {
	if build.OperatorMatch == op {
		return "=="
	} else if build.OperatorNotMatch == op {
		return "!="
	} else {
		//TODO 处理错误
	}
	return ""
}
