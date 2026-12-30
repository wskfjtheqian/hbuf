package build

import (
	"hbuf/pkg/ast"
	"strings"
)

// 操作符
type Operator int

const (
	OperatorGt       Operator = 1 + iota //大于 >
	OperatorLt                           // 小于 <
	OperatorEq                           // 等于 ==
	OperatorGte                          // 大于等于 >=
	OperatorLte                          // 小于等于 <=
	OperatorNeq                          // 不等于 !=
	OperatorMatch                        // 匹配 =~
	OperatorNotMatch                     // 匹配 !~
)

// 表达式
type Expr struct {
	//操作符
	Op Operator

	//值
	Val string

	// 同一结构中的比较字段
	Ref *ast.Field
}

// 正则中的 $ 仍是正则语法。
func (e Expr) isFieldRef() bool {
	return e.Op != OperatorMatch && e.Op != OperatorNotMatch && strings.HasPrefix(strings.TrimSpace(e.Val), "$")
}

type Format struct {
	Null bool
	Val  []Expr
	Len  []Expr
}

func GetFormat(tags []*ast.Tag) *Format {
	f, _ := parseFormat(tags)
	return f
}

func parseFormat(tags []*ast.Tag) (*Format, error) {
	val, ok := GetTag(tags, "format")
	if !ok {
		return nil, nil
	}
	f := &Format{}
	for _, item := range val.KV {
		switch item.Name.Name {
		case "null":
			value := item.Values[0].Value
			f.Null = value[1:len(value)-1] == "true"
		case "val", "len":
			exprs, err := parseExpr(item.Values)
			if err != nil {
				return f, err
			}
			if item.Name.Name == "val" {
				f.Val = exprs
			} else {
				f.Len = exprs
			}
		}
	}
	return f, nil
}

func parseExpr(values []*ast.BasicLit) ([]Expr, error) {
	var exprs []Expr
	for _, value := range values {
		raw := strings.TrimLeft(value.Value[1:len(value.Value)-1], " \t")
		expr := parseExprItem(raw)
		// 引用必须是比较运算符右侧的单个字段，不能嵌入计算表达式。
		if expr.Op != OperatorMatch && expr.Op != OperatorNotMatch && strings.Contains(raw, "$") &&
			(!expr.isFieldRef() && !strings.HasPrefix(strings.TrimSpace(expr.Val), `\"`)) {
			return nil, NewError(value.Pos(), "Invalid field reference: "+raw)
		}
		if expr.Op != 0 {
			exprs = append(exprs, expr)
		}
	}
	return exprs, nil
}

func parseExprItem(value string) Expr {
	for _, op := range []struct {
		prefix string
		kind   Operator
	}{
		{">=", OperatorGte}, {"<=", OperatorLte}, {"==", OperatorEq}, {"!=", OperatorNeq},
		{">", OperatorGt}, {"<", OperatorLt}, {"=~", OperatorMatch}, {"!~", OperatorNotMatch},
	} {
		rest, ok := strings.CutPrefix(value, op.prefix)
		if !ok {
			continue
		}
		// 正则保留分隔符之后的空白。字段引用也可紧跟运算符。
		if strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, "\t") {
			return Expr{Op: op.kind, Val: rest[1:]}
		}
		if strings.HasPrefix(rest, "$") {
			return Expr{Op: op.kind, Val: rest}
		}
	}
	return Expr{}
}
