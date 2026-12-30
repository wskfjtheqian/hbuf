package ts

import (
	"hbuf/pkg/ast"
	"hbuf/pkg/build"
	"strconv"
	"time"
)

func (b *Builder) printVerifyCode(dst *build.Writer, data *ast.DataType) error {
	err := b.printVerifyFieldCode(dst, data)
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

	return nil
}

func (b *Builder) printVerifyFieldCode(dst *build.Writer, data *ast.DataType) error {
	dName := build.StringToHumpName(data.Name.Name)
	err := build.EnumField(data, func(field *ast.Field, owner *ast.DataType) error {
		fName := build.StringToHumpName(field.Name.Name)
		verify, err := build.GetFieldVerify(owner, field, dst.File, b.GetDataType)
		if err != nil {
			return build.ErrorToFileError(err, b.fSet)
		}
		if nil == verify {
			return nil
		}
		dst.Import("element-plus", "type LocaleContext")
		hasRef := len(verify.Refs) > 0
		stringify := build.IsNumber(field.Type) || (!hasRef && !build.IsDate(field.Type))
		dst.Code("export const verify").Code(dName).Code("_").Code(fName).Code(" = (locale: LocaleContext, value: any")
		if hasRef {
			dst.Code(", model: ")
			b.printType(dst, data.Name, false, false, true)
			dst.Code(", fields?: readonly string[]")
		}
		dst.Code(") => (rule: any, _: any, callback: any): any => {\n")
		if hasRef {
			dst.Tab(1).Code("if (fields?.length && !fields.includes(").Code(strconv.Quote(field.Name.Name)).Code(")) return callback()\n")
		}
		if stringify {
			dst.Tab(1).Code("value = '' + value\n")
		}
		isNull := build.IsNil(field.Type)
		dateDeclared := false
		for i, val := range verify.GetFormat() {
			f := val.Format
			if nil == f {
				continue
			}
			b.getPackage(dst, val.Enum.Name, "enum", false, false, "", "")
			if isNull && 0 == i {
				if stringify {
					dst.Tab(1).Code("if (value == '' || value == 'null' || value == 'undefined') {\n")
				} else {
					dst.Tab(1).Code("if (value == null || value === '') {\n")
				}
				if !f.Null {
					b.printVerifyError(dst, val)
				} else {
					dst.Tab(2).Code("return callback();\n")
				}
				dst.Tab(1).Code("}\n")
			}
			if build.IsEnum(field.Type) {
				//dst.Tab(1).Code("if 0 < len(i.Get" + fName + "().ToName()) {\n")
				//dst.Tab(2).Code("return &hbuf.Result{Code: int(" + pack + "), Msg: " + pack + ".ToName()}\n")
				//dst.Tab(1).Code("}\n")
			} else if build.IsMap(field.Type) {

			} else if build.IsArray(field.Type) {
				for _, item := range f.Len {
					dst.Tab(1).Code("if ").Code("(!(value.length ").Code(b.getOperator(item.Op)).Code(" ").Code(item.Val).Code(")) {\n")
					b.printVerifyError(dst.Tab(1), val)
					dst.Tab(1).Code("}\n")
				}
			} else {
				t := build.GetBaseType(field.Type)
				switch t {
				case build.Int8:
					b.verifyNum(dst, val, f, "-?[0-9]\\\\d*", field.Type, "-128", "127")
				case build.Int16:
					b.verifyNum(dst, val, f, "-?[0-9]\\\\d*", field.Type, "-32768", "32767")
				case build.Int32:
					b.verifyNum(dst, val, f, "-?[0-9]\\\\d*", field.Type, "-2147483648", "2147483647")
				case build.Uint8:
					b.verifyNum(dst, val, f, "[0-9]\\\\d*", field.Type, "0", "255")
				case build.Uint16:
					b.verifyNum(dst, val, f, "[0-9]\\\\d*", field.Type, "0", "65535")
				case build.Uint32:
					b.verifyNum(dst, val, f, "[0-9]\\\\d*", field.Type, "0", "4294967295")
				case build.Float, build.Double, build.Decimal:
					reg := "^[+-]?\\\\d+(\\\\.\\\\d+)?$"
					if hasRef {
						// 数值转字符串时可能采用科学计数法。
						reg = "^[+-]?\\\\d+(\\\\.\\\\d+)?([eE][+-]?\\\\d+)?$"
					}
					b.verifyNum(dst, val, f, reg, field.Type, "", "")
				case build.Int64:
					b.verifyNum(dst, val, f, "-?[0-9]\\\\d*", field.Type, "-9223372036854775808", "9223372036854775807")
				case build.Uint64:
					b.verifyNum(dst, val, f, "[0-9]\\\\d*", field.Type, "0", "18446744073709551615")
				case build.Bool:
					for _, item := range f.Val {
						if item.Ref != nil {
							b.verifyFieldRef(dst, val, item, "value", "")
						}
					}
				case build.Date:
					if !dateDeclared {
						dst.Tab(1).Code("const val = new Date(value!);\n")
						dst.Tab(1).Code("if (isNaN(val.getTime())) {\n")
						b.printVerifyError(dst, val)
						dst.Tab(1).Code("}\n")
						dateDeclared = true
					}

					for _, item := range f.Val {
						if item.Ref != nil {
							b.verifyFieldRef(dst, val, item, "val.getTime()", ".getTime()")
							continue
						}
						parse, err := time.Parse("2006-01-02T15:04:05Z", item.Val)
						if err != nil {
							return err
						}

						dst.Tab(1).Code("if ").Code("(!(val.getTime() ").Code(b.getOperator(item.Op)).Code(" ").Code(strconv.FormatInt(parse.UnixMilli(), 10)).Code(")) {\n")
						b.printVerifyError(dst.Tab(1), val)
						dst.Tab(1).Code("}\n")
					}
				case build.String:
					for _, item := range f.Len {
						dst.Tab(1).Code("if ").Code("(!(value.length ").Code(b.getOperator(item.Op)).Code(" ").Code(item.Val).Code(")) {\n")
						b.printVerifyError(dst.Tab(1), val)
						dst.Tab(1).Code("}\n")
					}

					for _, item := range f.Val {
						if item.Ref != nil {
							b.verifyFieldRef(dst, val, item, "value", "")
						} else if item.Op == build.OperatorMatch || item.Op == build.OperatorNotMatch {
							dst.Tab(1).Code("if (")
							if item.Op == build.OperatorMatch {
								dst.Code("!new RegExp(\"").Code(item.Val).Code("\").test(value!)")
							} else {
								dst.Code("new RegExp(\"").Code(item.Val).Code("\").test(value!)")
							}
							dst.Code(") {\n")
							b.printVerifyError(dst, val)
							dst.Tab(1).Code("}\n")
						} else {
							dst.Tab(1).Code("if ").Code("(!(value").Code(b.getOperator(item.Op)).Code(" ").Code(item.Val).Code(")) {\n")
							b.printVerifyError(dst, val)
							dst.Tab(1).Code("}\n")
						}
					}
				}
			}
		}
		dst.Tab(1).Code("return callback();\n")
		dst.Code("}\n\n")
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}

// 字符串、布尔和日期使用原生比较，引用为空时仅跳过本次比较。
func (b *Builder) verifyFieldRef(dst *build.Writer, val *build.VerifyEnum, item build.Expr, left, suffix string) {
	dst.Tab(1).Code("if (")
	ref := printVerifyRefGuard(dst, item.Ref)
	dst.Code("!(").Code(left).Code(" ").Code(b.getOperator(item.Op)).Code(" ").Code(ref).Code(suffix).Code(")) {\n")
	b.printVerifyError(dst, val)
	dst.Tab(1).Code("}\n")
}

// 变更列表使用 IDL 原名，模型属性使用生成后的驼峰名。
func printVerifyRefGuard(dst *build.Writer, field *ast.Field) string {
	ref := "model." + build.StringToFirstLower(field.Name.Name)
	dst.Code("(!fields?.length || fields.includes(").Code(strconv.Quote(field.Name.Name)).Code(")) && ").Code(ref).Code(" != null && ")
	return ref
}

func (b *Builder) verifyNum(dst *build.Writer, val *build.VerifyEnum, f *build.Format, reg string, field ast.Type, min, max string) {
	dst.Tab(1).Code("if (!new RegExp(\"" + reg + "\").test(value")
	if build.IsNil(field) {
		dst.Code("!")
	}

	dst.Code(")) {\n")
	b.printVerifyError(dst, val)
	dst.Tab(1).Code("}\n")
	dst.Tab(1).Code("try {\n")
	dst.Import("decimal.js", "Decimal")
	dst.Tab(2).Code("const val = new Decimal(value!);\n")

	if 0 < len(min) {
		dst.Tab(2).Code("if (val.lessThan(new Decimal(\"").Code(min).Code("\")) || val.greaterThan(new Decimal(\"").Code(max).Code("\"))) {\n")
		dst.Tab(1)
		b.printVerifyError(dst, val)
		dst.Tab(2).Code("}\n")
	}

	for _, item := range f.Val {
		dst.Tab(2).Code("if ").Code("(")
		right := item.Val
		if item.Ref != nil {
			right = printVerifyRefGuard(dst, item.Ref) + ".toString()"
		}

		if build.OperatorGt == item.Op {
			dst.Code("!val.").Code("gt")
		} else if build.OperatorLt == item.Op {
			dst.Code("!val.").Code("lt")
		} else if build.OperatorGte == item.Op {
			dst.Code("!val.").Code("gte")
		} else if build.OperatorLte == item.Op {
			dst.Code("!val.").Code("lte")
		} else if build.OperatorEq == item.Op {
			dst.Code("!val.").Code("eq")
		} else if build.OperatorNeq == item.Op {
			dst.Code("val.").Code("eq")
		} else {
			//TODO
		}
		dst.Code("(").Code("new Decimal(").Code(right).Code("))) {\n")

		b.printVerifyError(dst.Tab(1), val)
		dst.Tab(2).Code("}\n")
	}

	dst.Tab(1).Code("} catch {\n")
	b.printVerifyError(dst, val)
	dst.Tab(1).Code("}\n")
}

func (b *Builder) printVerifyError(dst *build.Writer, val *build.VerifyEnum) {
	dst.Tab(2).Code("return callback(new Error(locale.t(")
	dst.Code(build.StringToHumpName(val.Enum.Name.Name)).Code(".")
	dst.Code(build.StringToAllUpper(val.Item.Name.Name)).Code(".toString())))\n")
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
