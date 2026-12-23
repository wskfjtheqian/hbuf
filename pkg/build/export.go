package build

import (
	"hbuf/pkg/ast"
	"regexp"
	"strconv"
	"strings"
)

// ExportColumn 保存字段样式，未指定的属性由 data 的默认值补齐。
type ExportColumn struct {
	Type, Format, Align, Vertical string
	Width, FontSize               float64
	Wrap, Bold, Italic            bool
	Font, Color, BgColor, Border  string
}

type Export struct {
	ExportColumn
	Filter                                  []string
	HeaderHeight, RowHeight                 float64
	HeaderBold                              bool
	HeaderColor, HeaderBgColor, HeaderAlign string
}

var exportColor = regexp.MustCompile("^#[0-9a-fA-F]{6}$")

// GetExport 读取导出注解，默认表头沿用蓝底白字。
func GetExport(tags []*ast.Tag) (*Export, error) {
	return readExport(tags, Export{
		HeaderBold: true, HeaderColor: "#FFFFFF", HeaderBgColor: "#4F81BD", HeaderAlign: "center",
	}, false)
}

// Field 先复制表格默认样式，再应用字段设置，允许显式关闭布尔属性。
func (e *Export) Field(field *ast.Field) (*Export, error) {
	column := e.ExportColumn
	if IsDate(field.Type) {
		if column.Width == 0 {
			column.Width = 22
		}
		if column.Align == "" {
			column.Align = "center"
		}
	}
	v, err := readExport(field.Tags, Export{ExportColumn: column}, true)
	if err != nil || v == nil {
		return v, err
	}
	// 文本格式需要写入字符串，带数字格式的 decimal 需要写入数值。
	if v.Format == "@" {
		if v.Type == "number" {
			return nil, NewError(field.Pos(), "export.type=number 与文本格式 @ 冲突")
		}
		v.Type, v.Format = "text", ""
	} else if IsDecimal(field.Type) && v.Format != "" && v.Type != "text" {
		v.Type = "number"
	}
	if v.Type == "number" && !IsNumber(field.Type) {
		return nil, NewError(field.Pos(), "export.type=number 仅支持数值字段")
	}
	if IsDate(field.Type) && v.Format == "" {
		v.Format = exportDateFormat(field.Tags)
	}
	return v, nil
}

// exportDateFormat 与 UI 表格的 $fd 保持一致，自定义格式化函数不参与继承。
func exportDateFormat(tags []*ast.Tag) string {
	const fallback = "YYYY/MM/DD HH:mm:ss"
	ui, ok := GetTag(tags, "ui")
	if !ok {
		return fallback
	}
	format, ok := GetKeyValue(ui.KV, "format")
	if !ok || len(format.Values) == 0 {
		return fallback
	}
	if len(format.Values) > 1 {
		fn, _ := strconv.Unquote(format.Values[1].Value)
		if fn != "fd" {
			return fallback
		}
	}
	if value, err := strconv.Unquote(format.Values[0].Value); err == nil && value != "" {
		return value
	}
	return fallback
}

// readExport 校验属性值和作用域，错误位置指向对应的注解。
func readExport(tags []*ast.Tag, v Export, field bool) (*Export, error) {
	tag, ok := GetTag(tags, "export")
	if !ok {
		return nil, nil
	}
	seen := make(map[string]bool)
	for _, item := range tag.KV {
		key := item.Name.Name
		if seen[key] {
			return nil, NewError(item.Pos(), "重复的 export."+key)
		}
		seen[key] = true
		if field && (strings.HasPrefix(key, "header") || key == "rowHeight") {
			return nil, NewError(item.Pos(), "export."+key+" 只能用于 data")
		}
		if len(item.Values) == 0 || key != "filter" && len(item.Values) != 1 {
			return nil, NewError(item.Pos(), "export."+key+" 需要一个值")
		}
		for _, literal := range item.Values {
			value, err := strconv.Unquote(literal.Value)
			if err != nil || value == "" || !v.set(key, value) {
				return nil, NewError(literal.Pos(), "无效的 export."+key+"="+literal.Value)
			}
		}
	}
	return &v, nil
}

// set 仅接受 Excel 支持的列宽、行高、字体和对齐方式。
func (e *Export) set(key, value string) bool {
	switch key {
	case "filter":
		e.Filter = append(e.Filter, value)
	case "type":
		e.Type = value
		return value == "auto" || value == "number" || value == "text"
	case "format":
		e.Format = value
	case "font":
		e.Font = value
	case "align", "headerAlign":
		if key == "align" {
			e.Align = value
		} else {
			e.HeaderAlign = value
		}
		return value == "left" || value == "center" || value == "right"
	case "vertical":
		e.Vertical = value
		return value == "top" || value == "center" || value == "bottom"
	case "border":
		e.Border = value
		return value == "thin" || value == "medium" || value == "thick"
	case "width", "fontSize", "headerHeight", "rowHeight":
		n, err := strconv.ParseFloat(value, 64)
		if err != nil || n <= 0 {
			return false
		}
		switch key {
		case "width":
			e.Width = n
			return n >= 1 && n <= 255
		case "fontSize":
			e.FontSize = n
			return n >= 1 && n <= 409
		case "headerHeight":
			e.HeaderHeight = n
		case "rowHeight":
			e.RowHeight = n
		}
		return n <= 409
	case "bold", "wrap", "italic", "headerBold":
		dest := map[string]*bool{"bold": &e.Bold, "wrap": &e.Wrap, "italic": &e.Italic, "headerBold": &e.HeaderBold}
		*dest[key] = value == "true"
		return value == "true" || value == "false"
	case "color", "bgColor", "headerColor", "headerBgColor":
		dest := map[string]*string{"color": &e.Color, "bgColor": &e.BgColor, "headerColor": &e.HeaderColor, "headerBgColor": &e.HeaderBgColor}
		*dest[key] = value
		return exportColor.MatchString(value)
	default:
		return false
	}
	return true
}
