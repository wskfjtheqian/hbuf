package build

import (
	"hbuf/pkg/ast"
	"slices"
	"strings"
)

type VerifyEnum struct {
	Name   string
	Enum   *ast.EnumType
	Item   *ast.EnumItem
	Format *Format
}

type Verify struct {
	format []*VerifyEnum
	fields string
	Refs   []*ast.Field
}

func (v *Verify) GetFormat() []*VerifyEnum {
	return v.format
}
func (v *Verify) GetFields() string {
	return v.fields
}

// GetFieldVerify 解析当前字段的规则，并收集表单需要监听的引用字段。
func GetFieldVerify(data *ast.DataType, field *ast.Field, file *ast.File, getType func(*ast.File, string) *ast.Object) (*Verify, error) {
	// 继承字段使用声明文件的 import 解析枚举。
	if data.Name != nil && data.Name.Obj != nil {
		if declared, ok := data.Name.Obj.Data.(*ast.File); ok {
			file = declared
		}
	}
	v, err := GetVerify(field.Tags, file, getType)
	if err != nil || v == nil {
		return v, err
	}
	for _, item := range v.format {
		item.Format, err = parseFormat(item.Item.Tags)
		if err != nil {
			return nil, err
		}
		if item.Format == nil {
			continue
		}
		for _, expr := range item.Format.Len {
			if expr.isFieldRef() {
				return nil, NewError(field.Name.Pos(), "Field references require format:val: "+expr.Val)
			}
		}
		for i, expr := range item.Format.Val {
			if !expr.isFieldRef() {
				continue
			}
			ref, err := resolveFieldRef(data, field, expr)
			if err != nil {
				return nil, err
			}
			item.Format.Val[i].Ref = ref
			if !slices.Contains(v.Refs, ref) {
				v.Refs = append(v.Refs, ref)
			}
		}
	}
	return v, nil
}

// resolveFieldRef 仅允许引用本结构及其父结构中类型兼容的其他字段。
func resolveFieldRef(data *ast.DataType, field *ast.Field, expr Expr) (*ast.Field, error) {
	name := strings.TrimSpace(expr.Val)[1:]
	if name == field.Name.Name {
		return nil, NewError(field.Name.Pos(), "Cannot compare field with itself: "+name)
	}
	var ref *ast.Field
	EnumField(data, func(peer *ast.Field, _ *ast.DataType) error {
		if peer.Name.Name == name {
			ref = peer
		}
		return nil
	})
	if ref == nil {
		return nil, NewError(field.Name.Pos(), "Unknown comparison field: "+expr.Val)
	}
	typ := GetBaseType(field.Type)
	comparable := IsNumber(field.Type) || typ == String || typ == Date ||
		typ == Bool && (expr.Op == OperatorEq || expr.Op == OperatorNeq)
	if !comparable || typ != GetBaseType(ref.Type) {
		return nil, NewError(field.Name.Pos(), "Incompatible comparison fields: "+field.Name.Name+" and "+name)
	}
	return ref, nil
}

func GetVerify(tags []*ast.Tag, file *ast.File, getType func(file *ast.File, name string) *ast.Object) (*Verify, error) {
	val, ok := GetTag(tags, "verify")
	if !ok {
		return nil, nil
	}

	v := &Verify{
		format: make([]*VerifyEnum, 0),
	}
	for _, item := range val.KV {
		if "format" == item.Name.Name {
			for _, i := range item.Values {
				format := i.Value[1 : len(i.Value)-1]
				if 0 == len(format) {
					return nil, NewError(i.Pos()+1, "Not set format")
				}
				temp := strings.Split(format, ".")
				if len(temp) != 2 || temp[0] == "" || temp[1] == "" {
					return nil, NewError(i.Pos()+1, "Not find enum field:"+format)
				}

				object := getType(file, temp[0])
				if nil == object {
					return nil, NewError(i.Pos()+1, "Not find enum object: "+format)
				}

				if _, ok := object.Decl.(*ast.TypeSpec); !ok {
					return nil, NewError(i.Pos()+1, "Not a valid enumeration type: "+format)
				}

				em, ok := object.Decl.(*ast.TypeSpec).Type.(*ast.EnumType)
				if !ok {
					return nil, NewError(i.Pos()+1, "Not a valid enumeration type: "+format)
				}

				ei := getEnumItem(em, temp[1])
				if nil == ei {
					return nil, NewError(i.Pos()+1, "Not a valid enumeration field: "+format)
				}
				v.format = append(v.format, &VerifyEnum{
					Enum: em,
					Item: ei,
					Name: item.Name.Name,
				})
			}
		} else if "fields" == item.Name.Name {
			v.fields = item.Values[0].Value[1 : len(item.Values[0].Value)-1]
		}
	}
	return v, nil
}

func getEnumItem(em *ast.EnumType, name string) *ast.EnumItem {
	for _, item := range em.Items {
		if item.Name.Name == name {
			return item
		}
	}
	return nil
}
