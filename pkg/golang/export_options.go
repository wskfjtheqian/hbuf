package golang

import (
	"fmt"
	"hbuf/pkg/build"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// writeExportTypes 每个导出包只写一次别名，使各包的 ExportOptions 满足同一接口。
func writeExportTypes(dir, pkg string, written map[string]bool) error {
	path := filepath.Join(dir, "hbuf_export_options.go")
	if written[path] {
		return nil
	}
	const types = `
// ExportColumn 定义 Excel 数据列的写入类型、显示格式和样式。
type ExportColumn = struct {
	Type, Format, Align, Vertical string
	Width, FontSize              float64
	Wrap, Bold, Italic           bool
	Font, Color, BgColor, Border string
}

// ExportOption 定义工作表的表头、行高和筛选后的列配置。
type ExportOption = struct {
	HeaderHeight, RowHeight                 float64
	HeaderBold                              bool
	HeaderColor, HeaderBgColor, HeaderAlign string
	Columns                                 []ExportColumn
}
`
	if err := os.WriteFile(path, []byte("package "+pkg+"\n"+types), 0666); err != nil {
		return err
	}
	written[path] = true
	return nil
}

// printExportOptionsCode 生成表头样式和按筛选条件排列的列配置。
func printExportOptionsCode(dst *build.Writer, name string, keys []string, groups map[string][]exportField, fields []exportField, options *build.Export) {
	dst.Code("// ExportOptions 返回与导出表头和数据对应的 Excel 样式。\n")
	dst.Code("func (g ").Code(name).Code(") ExportOptions(key string) ExportOption {\n")
	dst.Tab(1).Code("options := ExportOption{\n")
	dst.Tab(2).Code(fmt.Sprintf("HeaderHeight: %g, RowHeight: %g, HeaderBold: %t,\n", options.HeaderHeight, options.RowHeight, options.HeaderBold))
	dst.Tab(2).Code(fmt.Sprintf("HeaderColor: %q, HeaderBgColor: %q, HeaderAlign: %q,\n", options.HeaderColor, options.HeaderBgColor, options.HeaderAlign))
	dst.Tab(1).Code("}\n")
	dst.Tab(1).Code("switch key {\n")
	for _, key := range keys {
		dst.Tab(1).Code("case ").Code(strconv.Quote(key)).Code(":\n")
		printExportColumns(dst, groups[key])
	}
	dst.Tab(1).Code("default:\n")
	printExportColumns(dst, fields)
	dst.Tab(1).Code("}\n")
	dst.Tab(1).Code("return options\n}\n\n")
}

// printExportColumns 空配置保留占位，只输出有值的样式属性。
func printExportColumns(dst *build.Writer, fields []exportField) {
	dst.Tab(2).Code("options.Columns = []ExportColumn{\n")
	for _, field := range fields {
		c := field.column
		if c.Type == "text" {
			c.Format = "@"
		}
		var props []string
		add := func(key string, value any) {
			if value != "" && value != 0.0 && value != false {
				props = append(props, fmt.Sprintf("%s: %#v", key, value))
			}
		}
		add("Type", c.Type)
		add("Format", c.Format)
		add("Width", c.Width)
		add("Align", c.Align)
		add("Vertical", c.Vertical)
		add("Wrap", c.Wrap)
		add("Font", c.Font)
		add("FontSize", c.FontSize)
		add("Bold", c.Bold)
		add("Italic", c.Italic)
		add("Color", c.Color)
		add("BgColor", c.BgColor)
		add("Border", c.Border)
		dst.Tab(3).Code("{").Code(strings.Join(props, ", ")).Code("},\n")
	}
	dst.Tab(2).Code("}\n")
}

var exportTimeToken = regexp.MustCompile(`\.SSS|Y+|M+|D+|H+|m+|s+|y+|d+|h+|[a-zA-Z]|[^\x00-\x7F]+`)

// exportTimeFormat 将 UI 时间标记转换成 Excel 格式，显式文本列使用 Go 时间布局。
func exportTimeFormat(format string, text bool) (string, error) {
	layouts := map[string]string{
		"YYYY": "2006", "MM": "01", "DD": "02", "HH": "15", "mm": "04", "ss": "05",
		"M": "1", "D": "2", "H": "15", "m": "4", "s": "5", ".SSS": ".000",
	}
	var err error
	// Excel 仅在小时后或秒前将 m 识别为分钟。
	if !text && strings.Contains(format, "m") && !strings.ContainsAny(format, "Hhsyd") {
		return "", fmt.Errorf("export 时间格式 %q 中的分钟需要搭配小时或秒", format)
	}
	result := exportTimeToken.ReplaceAllStringFunc(format, func(part string) string {
		if layout, ok := layouts[part]; ok {
			if text && part == "H" {
				err = fmt.Errorf("export 文本时间格式 %q 请使用 HH 表示小时", format)
			}
			if text || part == ".SSS" {
				return layout
			}
			return strings.ToLower(part)
		}
		if part[0] >= 128 {
			if text {
				return part
			}
			return strconv.Quote(part)
		}
		// Excel 原生年月日和小时标记可以直接作为单元格格式使用。
		if !text && (part == "yyyy" || part == "dd" || part == "d" || part == "hh" || part == "h") {
			return part
		}
		err = fmt.Errorf("不支持的 export 时间格式 %q，无法识别 %q", format, part)
		return ""
	})
	return result, err
}

// printExportDecimal 金额按 Excel 的 15 位有效数字回读校验，避免静默损失精度。
func printExportDecimal(dst *build.Writer, tab int, name, getter, cell string) {
	dst.Import("fmt")
	dst.Import("strconv")
	dst.Import("github.com/shopspring/decimal")
	dst.Tab(tab).Code("amount := ").Code(getter).Code("\n")
	dst.Tab(tab).Code("number := amount.InexactFloat64()\n")
	dst.Tab(tab).Code("rounded, err := decimal.NewFromString(strconv.FormatFloat(number, 'g', 15, 64))\n")
	dst.Tab(tab).Code("if err != nil || !amount.Equal(rounded) {\n")
	dst.Tab(tab + 1).Code("return nil, fmt.Errorf(").Code(strconv.Quote(name + " 超出 Excel 数值精度，请按文本导出")).Code(")\n")
	dst.Tab(tab).Code("}\n")
	dst.Tab(tab).Code(cell).Code("number\n")
}
