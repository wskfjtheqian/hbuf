package golang

import (
	"hbuf/pkg/ast"
	"hbuf/pkg/build"
	"sort"
	"strconv"
)

// exportField 让表头、列样式和行数据共用同一份字段顺序。
type exportField struct {
	*ast.Field
	column build.ExportColumn
}

func (b *Builder) printExportCode(dst *build.Writer, data *ast.DataType) error {
	export, err := build.GetExport(data.Tags)
	if err != nil {
		return build.ErrorToFileError(err, b.fSet)
	}
	if export == nil {
		return nil
	}

	if export.Type != "" || export.Format != "" || len(export.Filter) != 0 {
		return build.ErrorToFileError(build.NewError(data.Pos(), "export.type、format、filter 只能用于字段"), b.fSet)
	}
	maps := make(map[string][]exportField)
	var lists []exportField
	err = build.EnumField(data, func(field *ast.Field, _ *ast.DataType) error {
		options, err := export.Field(field)
		if err != nil || options == nil {
			return err
		}
		if build.IsDate(field.Type) {
			options.Format, err = exportTimeFormat(options.Format, options.Type == "text")
			if err != nil {
				return build.NewError(field.Pos(), err.Error())
			}
		}
		col := exportField{field, options.ExportColumn}
		lists = append(lists, col)
		for _, key := range options.Filter {
			maps[key] = append(maps[key], col)
		}
		return nil
	})
	if err != nil {
		return build.ErrorToFileError(err, b.fSet)
	}

	if len(lists) == 0 {
		return nil
	}

	keys := build.GetMapKeys(maps)
	sort.Strings(keys)
	name := build.StringToHumpName(data.Name.Name)
	printExportHeaderCode(dst, name, keys, maps, lists)
	printExportOptionsCode(dst, name, keys, maps, lists, export)
	printExportDataCode(dst, name, keys, maps, lists)
	return nil
}

// printExportHeaderCode 按过滤条件生成多语言表头方法。
func printExportHeaderCode(dst *build.Writer, name string, keys []string, groups map[string][]exportField, fields []exportField) {
	dst.Code("// ExportHeader 返回指定语言的表头，缺少翻译时保留字段名。\n")
	dst.Code("func (g ").Code(name).Code(") ExportHeader(key string, locale string) []string {\n")
	dst.Tab(1).Code("switch key {\n")
	for _, key := range keys {
		dst.Tab(1).Code("case ").Code(strconv.Quote(key)).Code(":\n")
		printExportHeaders(dst, groups[key])
	}
	dst.Tab(1).Code("default:\n")
	printExportHeaders(dst, fields)
	dst.Tab(1).Code("}\n")
	dst.Code("}\n\n")
}

// printExportHeaders 按导出列顺序生成表头，仅替换有对应翻译的列。
func printExportHeaders(dst *build.Writer, fields []exportField) {
	labels := make(langLabels)
	dst.Tab(2).Code("headers := []string{\n")
	for _, field := range fields {
		labels.add(field.Name.Name, field.Tags)
		dst.Tab(3).Code(strconv.Quote(build.StringToHumpName(field.Name.Name))).Code(",\n")
	}
	dst.Tab(2).Code("}\n")
	if len(labels) > 0 {
		dst.Tab(2).Code("switch locale {\n")
		for _, locale := range labels.locales() {
			dst.Tab(2).Code("case ").Code(strconv.Quote(locale)).Code(":\n")
			for i, field := range fields {
				if text, ok := labels[locale][field.Name.Name]; ok {
					dst.Tab(3).Code("headers[").Code(strconv.Itoa(i)).Code("] = ").Code(strconv.Quote(text)).Code("\n")
				}
			}
		}
		dst.Tab(2).Code("}\n")
	}
	dst.Tab(2).Code("return headers\n")
}

// printExportDataCode 生成带时区和语言参数的导出方法。
func printExportDataCode(dst *build.Writer, name string, keys []string, groups map[string][]exportField, fields []exportField) {
	dst.Code("// ExportData 按指定语言导出枚举文案。\n")
	dst.Code("func (g ").Code(name).Code(") ExportData(key string, zoneOffset int32, locale string) ([]any, error) {\n")
	for _, field := range fields {
		if build.IsDate(field.Type) {
			// 管理后台传递带符号的毫秒偏移，保留西半球的负号。
			dst.Import("time")
			dst.Tab(1).Code("loc := time.FixedZone(\"\", int(zoneOffset/1000))\n")
			break
		}
	}

	dst.Tab(1).Code("switch key {\n")
	for _, key := range keys {
		dst.Tab(1).Code("case ").Code(strconv.Quote(key)).Code(":\n")
		printExportRow(dst, groups[key])
	}
	dst.Tab(1).Code("default:\n")
	printExportRow(dst, fields)
	dst.Tab(1).Code("}\n")
	dst.Code("}\n\n")
}

// printExportRow 按过滤后的字段顺序生成一行数据。
func printExportRow(dst *build.Writer, fields []exportField) {
	dst.Tab(2).Code("list := make([]any, ").Code(strconv.Itoa(len(fields))).Code(")\n")
	for i, field := range fields {
		name := build.StringToHumpName(field.Name.Name)
		getter := "g.Get" + name + "()"
		cell := "list[" + strconv.Itoa(i) + "] = "
		ident, _ := field.Type.Type().(*ast.Ident)
		composite := build.IsArray(field.Type) || build.IsMap(field.Type) || ident != nil && ident.Obj != nil && ident.Obj.Kind == ast.Data
		base := build.GetBaseType(field.Type)
		tab := 2
		if build.IsNil(field.Type) {
			dst.Tab(tab).Code("if g.").Code(name).Code(" != nil {\n")
			tab++
		} else if composite || field.column.Type == "number" && build.IsDecimal(field.Type) {
			// 每列独立声明 JSON 编码或金额转换变量。
			dst.Tab(tab).Code("{\n")
			tab++
		}

		switch {
		case composite:
			dst.Import("encoding/json/v2")
			if array, ok := field.Type.(*ast.ArrayType); ok && build.IsEnum(array.VType) {
				printExportEnumArray(dst, tab, getter, array.VType.Empty)
				getter = "value"
			}
			dst.Tab(tab).Code("bytes, err := json.Marshal(").Code(getter).Code(")\n")
			dst.Tab(tab).Code("if err != nil {\n")
			dst.Tab(tab + 1).Code("return nil, err\n")
			dst.Tab(tab).Code("}\n")
			dst.Tab(tab).Code(cell).Code("string(bytes)\n")
		case build.IsEnum(field.Type):
			dst.Tab(tab).Code(cell).Code(getter).Code(".ToLang(locale)\n")
		case build.IsDate(field.Type):
			dst.Tab(tab).Code(cell).Code(getter).Code(".In(loc)")
			if field.column.Type == "text" {
				dst.Code(".Format(").Code(strconv.Quote(field.column.Format)).Code(")")
			}
			dst.LF()
		case field.column.Type == "text" && base != build.String:
			dst.Import("fmt")
			dst.Tab(tab).Code(cell).Code("fmt.Sprint(").Code(getter).Code(")\n")
		case field.column.Type == "number" && build.IsDecimal(field.Type):
			printExportDecimal(dst, tab, getter, cell)
		case (base == build.Int64 || base == build.Uint64) && (field.column.Format != "" || field.column.Type == "number"):
			// 64 位计数超过 Excel 的 15 位精度时按文本写入。
			dst.Import("fmt")
			dst.Tab(tab).Code("if n := ").Code(getter).Code("; n >= 1_000_000_000_000_000")
			if base == build.Int64 {
				dst.Code(" || n <= -1_000_000_000_000_000")
			}
			dst.Code(" {\n")
			dst.Tab(tab + 1).Code(cell).Code("fmt.Sprint(n)\n")
			dst.Tab(tab).Code("} else {\n")
			dst.Tab(tab + 1).Code(cell).Code("n\n")
			dst.Tab(tab).Code("}\n")
		default:
			dst.Tab(tab).Code(cell).Code(getter).Code("\n")
		}
		if tab > 2 {
			dst.Tab(2).Code("}\n")
		}
	}
	dst.Tab(2).Code("return list, nil\n")
}

// printExportEnumArray 指定语言时逐项翻译，保留空元素和原有 JSON 数组格式。
func printExportEnumArray(dst *build.Writer, tab int, getter string, nullable bool) {
	dst.Tab(tab).Code("items := ").Code(getter).Code("\n")
	dst.Tab(tab).Code("var value any = items\n")
	dst.Tab(tab).Code("if locale != \"\" {\n")
	if nullable {
		dst.Tab(tab + 1).Code("labels := make([]any, len(items))\n")
	} else {
		dst.Tab(tab + 1).Code("labels := make([]string, len(items))\n")
	}
	dst.Tab(tab + 1).Code("for i, item := range items {\n")
	if nullable {
		dst.Tab(tab + 2).Code("if item == nil {\n")
		dst.Tab(tab + 3).Code("continue\n")
		dst.Tab(tab + 2).Code("}\n")
	}
	dst.Tab(tab + 2).Code("labels[i] = item.ToLang(locale)\n")
	dst.Tab(tab + 1).Code("}\n")
	dst.Tab(tab + 1).Code("value = labels\n")
	dst.Tab(tab).Code("}\n")
}
