package golang

import (
	"hbuf/pkg/ast"
	"hbuf/pkg/build"
	"hbuf/pkg/scanner"
	"regexp"
	"strconv"
	"strings"
)

type cache struct {
	min int
	max int
}

type databaseField struct {
	text    string
	typ     string
	comment string
}

func printDatabaseField(dst *build.Writer, tab int, list ...databaseField) {
	txtLen := 0
	typLen := 0
	for _, item := range list {
		if len(item.text) > txtLen {
			txtLen = len(item.text)
		}
		if len(item.typ) > typLen {
			typLen = len(item.typ)
		}
	}
	for i, item := range list {
		if i == 0 {
			dst.Code("\n")
		}
		dst.Tab(tab).Code(build.StringFillRight(item.text, ' ', txtLen))
		dst.Code(build.StringFillRight(item.typ, ' ', typLen+1))
		dst.Code("//").Code(item.comment).Code("\n")
	}
}

func getCache(name string, tags []*ast.Tag) *cache {
	val, ok := build.GetTag(tags, "cache")
	if !ok {
		return nil
	}

	c := &cache{
		min: 2 * 60 * 60,
		max: 3 * 60 * 60,
	}
	if nil != val.KV {
		for _, item := range val.KV {
			if "min" == item.Name.Name {
				val, err := strconv.Atoi(item.Values[0].Value[1 : len(item.Values[0].Value)-1])
				if err != nil {
					//TODO 添加错误处理
					return nil
				}
				c.min = val
			} else if "max" == item.Name.Name {
				val, err := strconv.Atoi(item.Values[0].Value[1 : len(item.Values[0].Value)-1])
				if err != nil {
					//TODO 添加错误处理
					return nil
				}
				c.max = val
			}
		}
	}
	return c
}

func (b *Builder) printDatabaseCode(dst *build.Writer, typ *ast.DataType) error {
	db, wFields, key, err := b.getDBField(typ)
	if db == nil || nil != err {
		return nil
	}
	c := getCache(typ.Name.Name, typ.Tags)

	fdb := db
	fields := wFields
	fType := typ
	if 0 < len(db.Table) {
		table := b.build.GetDataType(b.getFile(typ.Name), db.Table)
		if nil == table {
			return nil
		}
		typ = table.Decl.(*ast.TypeSpec).Type.(*ast.DataType)
		db, fields, key, err = b.getDBField(typ)
		if nil != err {
			return nil
		}
		if db == nil {
			return nil
		}
	}

	if 0 == len(fdb.Table) || (0 != len(fdb.Table) && (strings.ToLower(fdb.Get) == "self" ||
		strings.ToLower(fdb.Map) == "self" ||
		strings.ToLower(fdb.List) == "self" ||
		strings.ToLower(fdb.ListAsync) == "self")) {
		b.printField(dst, fType, db, wFields)
		err := b.printScanData(dst, fType, db, wFields, key)
		if err != nil {
			return err
		}
		b.printNameData(dst, fType)
	}
	join := len(fdb.Join) > 0 && strings.ToLower(fdb.Join[0]) == "true"
	if join {
		err := b.printJoin(dst, typ, db, fType, c)
		if err != nil {
			return err
		}
	}

	val := strings.ToLower(fdb.List)
	if "self" == val || "parent" == val {
		w := wFields
		f := fields
		if "self" == val {
			f = wFields
		}
		b.printListData(dst, typ, val, db, w, f, fType, c)
	}

	val = strings.ToLower(fdb.ListAsync)
	if "self" == val || "parent" == val {
		w := wFields
		f := fields
		if "self" == val {
			f = wFields
		}
		b.printListAsyncData(dst, typ, val, db, w, f, fType, c)
	}

	if 0 < len(fdb.Map) {
		ks := strings.Split(fdb.Map, ":")
		if 1 < len(ks) {
			val = strings.ToLower(ks[1])
			if ("self" == val || "parent" == val) && 0 < len(ks[0]) {
				w := wFields
				f := fields
				if "self" == val {
					f = wFields
				}
				b.printMapData(dst, val, typ, db, w, f, fType, ks[0], c)
			}
		}
	}

	if fdb.Count != nil {
		if err := b.printCountData(dst, typ, db, wFields, fType, fields, c, fdb.Count); err != nil {
			return err
		}
	}

	// 实体写入必须按主键定位，只有独立的条件请求可以显式允许全表写入。
	var writeWhere *build.Writer
	if fdb.Del || fdb.Remove || fdb.Update != "" || fdb.Set != "" || fdb.Change != "" {
		w := wFields
		if typ == fType && key != nil {
			pk := *key.DB
			pk.Where = []string{"AND " + primaryColumn(key) + " = ?"}
			w = []*build.DBField{{DB: &pk, Field: key.Field}}
		}
		writeWhere = b.getWhere(dst, w, typ == fType || !fdb.AllowAll)
	}

	if fdb.Del {
		b.printDeleteData(dst, db, writeWhere, fType, nil != c)
	}

	if fdb.Remove {
		b.printRemoveData(dst, db, writeWhere, fType, nil != c)
	}

	val = strings.ToLower(fdb.Insert)
	if "self" == val || "parent" == val {
		w := wFields
		f := fields
		if "self" == val {
			f = wFields
		}
		b.printInsertData(dst, typ, val, db, w, f, fType, key, c)
	}

	val = strings.ToLower(fdb.Inserts)
	if "self" == val || "parent" == val {
		f := fields
		if "self" == val {
			f = wFields
		}
		b.printInsertBatchData(dst, typ, db, f, key, nil != c)
	}

	val = strings.ToLower(fdb.Update)
	if "self" == val || "parent" == val {
		f := fields
		if "self" == val {
			f = wFields
		}
		b.printUpdateData(dst, typ, val, db, writeWhere, f, fType, c)
	}

	val = strings.ToLower(fdb.Set)
	if "self" == val || "parent" == val {
		f := fields
		if "self" == val {
			f = wFields
		}
		b.printSetData(dst, typ, val, db, writeWhere, f, fType, c)
	}

	isTemp := false
	val = strings.ToLower(fdb.Change)
	if "self" == val || "parent" == val {
		f := fields
		if "self" == val {
			f = wFields
		}
		if typ == fType {
			isTemp = true
		}
		b.printUpdateChange(dst, typ, val, db, writeWhere, f, fType, c)
	}

	val = strings.ToLower(fdb.Changes)
	if "self" == val || "parent" == val {
		f := fields
		if "self" == val {
			f = wFields
		}
		if typ == fType {
			isTemp = true
		}
		b.printUpdateChanges(dst, typ, val, db, key, f, fType, c)
	}

	if isTemp {
		b.printChangesFields(dst, fType)
	}

	val = strings.ToLower(fdb.Get)
	if "self" == val || "parent" == val {
		w := wFields
		f := fields
		if "self" == val {
			f = wFields
		}
		if typ == fType {
			key.DB.Where = []string{"AND id = ?"}
			w = []*build.DBField{key}
		}
		b.printGetData(dst, typ, val, db, w, f, fType, c)
	}
	return nil
}

func (b *Builder) getDBField(typ *ast.DataType) (*build.DB, []*build.DBField, *build.DBField, error) {
	db := build.GetDB(typ.Name.Name, typ.Tags)
	if db == nil {
		return nil, nil, nil, nil
	}

	var fields []*build.DBField
	var key *build.DBField
	err := build.EnumField(typ, func(field *ast.Field, data *ast.DataType) error {
		db := build.GetDB(field.Name.Name, field.Tags)
		if db != nil {
			f := build.DBField{
				Field: field,
				DB:    db,
			}
			fields = append(fields, &f)
			if nil == key || db.Key {
				key = &f
			}
		}
		return nil
	})
	if nil != err {
		return nil, nil, nil, err
	}
	return db, fields, key, nil
}

func (b *Builder) printField(dst *build.Writer, typ *ast.DataType, db *build.DB, fields []*build.DBField) error {
	join := len(db.Join) > 0 && strings.ToLower(db.Join[0]) == "true"

	uName := build.StringToHumpName(typ.Name.Name)
	lName := build.StringToFirstLower(typ.Name.Name)
	dst.Code("type ").Code(uName).Code("Field uint16\n\n")

	if join {
		dst.Code("func ").Code(uName).Code("FieldBy(")
		err := build.EnumField(typ, func(field *ast.Field, data *ast.DataType) error {
			db1 := build.GetDB(field.Name.Name, field.Tags)
			if db1 == nil {
				return nil
			}
			table := b.GetDataType(b.getFile(typ.Name), field.Type.Type().(*ast.Ident).Name)
			if nil == table {
				return nil
			}

			dst.Code("_").Code(build.StringToFirstLower(field.Name.Name)).Code(" []").Code(build.StringToHumpName(table.Name)).Code("Field, ")
			return nil
		})
		if err != nil {
			return err
		}

		dst.Code(") []").Code(uName).Code("Field {\n")
		dst.Tab(1).Code("var result []").Code(uName).Code("Field\n")
		var before string
		err = build.EnumField(typ, func(field *ast.Field, data *ast.DataType) error {
			db1 := build.GetDB(field.Name.Name, field.Tags)
			if db1 == nil {
				return nil
			}
			table := b.GetDataType(b.getFile(typ.Name), field.Type.Type().(*ast.Ident).Name)
			if nil == table {
				return nil
			}

			dst.Tab(1).Code("for _, field := range _").Code(build.StringToFirstLower(field.Name.Name)).Code(" {\n")
			dst.Tab(2).Code("result = append(result, ").Code(uName).Code("Field(field)")
			if len(before) > 0 {
				dst.Code(" + ").Code(uName).Code("Field(").Code(build.StringToFirstLower(before)).Code("FieldCount)")
			}
			dst.Code(")\n")
			dst.Tab(1).Code("}\n")
			before = table.Name
			return nil
		})
		if err != nil {
			return err
		}

		dst.Tab(1).Code("return result\n")
		dst.Tab(0).Code("}\n\n")
		return nil
	}
	dst.Code("const ").Code(lName).Code("FieldCount uint = ").Code(strconv.Itoa(len(fields))).Code("\n\n")
	dst.Code("func (f ").Code(uName).Code("Field) Name() string {\n")
	dst.Tab(1).Code("return ").Code(lName).Code("FieldNames[f]\n")
	dst.Code("}\n\n")

	dst.Code("func (f ").Code(uName).Code("Field) DbName() string {\n")
	dst.Tab(1).Code("return ").Code(lName).Code("FieldDbNames[f]\n")
	dst.Code("}\n\n")

	list := make([]databaseField, len(fields))
	for i, field := range fields {
		item := databaseField{
			text:    uName + "Field_" + build.StringToHumpName(field.Field.Name.Name) + " ",
			comment: strings.ReplaceAll(field.Field.Doc.Text(), "\n", ""),
		}
		if 0 == i {
			item.typ = uName + "Field = iota"
		}
		list[i] = item
	}

	dst.Code("const (")
	printDatabaseField(dst, 1, list...)
	dst.Code(")\n\n")

	dst.Code("var ").Code(lName).Code("FieldDbNames = [")
	dst.Code(lName).Code("FieldCount").Code("]string{")
	list = make([]databaseField, len(fields))
	for i, field := range fields {
		item := databaseField{
			text:    "\"" + field.DB.Name + "\",",
			comment: strings.ReplaceAll(field.Field.Doc.Text(), "\n", ""),
		}
		list[i] = item
	}
	printDatabaseField(dst, 1, list...)
	dst.Code("}\n\n")

	dst.Code("var ").Code(lName).Code("FieldNames = [")
	dst.Code(lName).Code("FieldCount").Code("]string{")
	list = make([]databaseField, len(fields))
	for i, field := range fields {
		item := databaseField{
			text:    "\"" + field.Field.Name.Name + "\",",
			comment: strings.ReplaceAll(field.Field.Doc.Text(), "\n", ""),
		}
		list[i] = item
	}

	printDatabaseField(dst, 1, list...)
	dst.Code("}\n\n")

	dst.Code("var ").Code(lName).Code("FieldDbGets = [")
	dst.Code(lName).Code("FieldCount").Code("]string{")
	for i, field := range fields {
		get := field.DB.Get
		if len(get) == 0 {
			get = field.DB.Name
		}

		item := databaseField{
			text:    "\"" + get + "\",",
			comment: strings.ReplaceAll(field.Field.Doc.Text(), "\n", ""),
		}
		list[i] = item
	}
	printDatabaseField(dst, 1, list...)
	dst.Code("}\n\n")

	dst.Code("func ").Code(uName).Code("FieldsByDbName(fields ...string) []").Code(uName).Code("Field {\n")
	dst.Tab(1).Code("list := make([]").Code(uName).Code("Field, 0, ").Code(lName).Code("FieldCount)\n")
	dst.Tab(1).Code("for _, item := range fields {\n")
	dst.Tab(2).Code("switch item {\n")
	for _, field := range fields {
		dst.Tab(2).Code("case \"").Code(field.DB.Name).Code("\":\n")
		dst.Tab(3).Code("list = append(list, ").Code(uName).Code("Field_").Code(build.StringToHumpName(field.Field.Name.Name)).Code(")\n")
	}
	dst.Tab(2).Code("}\n")
	dst.Tab(1).Code("}\n")
	dst.Tab(1).Code("return list\n")
	dst.Code("}\n\n")

	dst.Code("func ").Code(uName).Code("FieldsByName(fields ...string) []").Code(uName).Code("Field {\n")
	dst.Tab(1).Code("list := make([]").Code(uName).Code("Field, 0, ").Code(lName).Code("FieldCount)\n")
	dst.Tab(1).Code("for _, item := range fields {\n")
	dst.Tab(2).Code("switch item {\n")
	for _, field := range fields {
		dst.Tab(2).Code("case \"").Code(field.Field.Name.Name).Code("\":\n")
		dst.Tab(3).Code("list = append(list, ").Code(uName).Code("Field_").Code(build.StringToHumpName(field.Field.Name.Name)).Code(")\n")
	}
	dst.Tab(2).Code("}\n")
	dst.Tab(1).Code("}\n")
	dst.Tab(1).Code("return list\n")
	dst.Code("}\n\n")

	return nil
}

func (b *Builder) printScanData(dst *build.Writer, typ *ast.DataType, db *build.DB, fields []*build.DBField, key *build.DBField) error {
	join := len(db.Join) > 0 && strings.ToLower(db.Join[0]) == "true"

	name := build.StringToHumpName(typ.Name.Name)
	_, scan, _ := b.getItemAndValue(fields, "self")
	dst.Code("func (val *").Code(name).Code(") DbScanColumns(columns ...").Code(name).Code("Field) []any {\n")
	if join {
		dst.Tab(1).Code("var result []any\n")
		var before string
		err := build.EnumField(typ, func(field *ast.Field, data *ast.DataType) error {
			db1 := build.GetDB(field.Name.Name, field.Tags)
			if db1 == nil {
				return nil
			}
			table := b.GetDataType(b.getFile(typ.Name), field.Type.Type().(*ast.Ident).Name)
			if nil == table {
				return nil
			}

			fName := build.StringToHumpName(field.Name.Name)
			dst.Tab(1).Code("result = append(result, val.").Code(fName).Code(".DbScanColumns(utl.Slice(columns, func(i int, v ").Code(name).Code("Field) ").Code(table.Name).Code("Field {\n")
			dst.Tab(2).Code("return ").Code(table.Name).Code("Field(v)")
			if len(before) > 0 {
				dst.Code(" - ").Code(table.Name).Code("Field(").Code(build.StringToFirstLower(before)).Code("FieldCount)")
			}
			dst.Code("\n")
			dst.Tab(1).Code("})...)...)\n")
			before = table.Name
			return nil
		})
		if err != nil {
			return err
		}
	} else {

		dst.Tab(1).Code("if len(columns) == 0 {\n")
		dst.Tab(2).Code("return []any{" + scan.String() + "}\n")
		dst.Tab(1).Code("}\n")

		dst.Tab(1).Code("result := make([]any, 0, len(columns))\n")
		dst.Tab(1).Code("for _, field := range columns {\n")
		dst.Tab(2).Code("switch field {\n")
		for _, field := range fields {
			fieldName := build.StringToHumpName(field.Field.Name.Name)
			dst.Tab(2).Code("case ").Code(name).Code("Field_").Code(fieldName).Code(":\n")
			dst.Tab(3).Code("result = append(result, ").Code(b.converter(field, "val")).Code(")\n")
		}

		dst.Tab(2).Code("default:\n")
		dst.Tab(2).Code("}\n")
		dst.Tab(1).Code("}\n")
	}
	dst.Tab(1).Code("return result\n")
	dst.Code("}\n")
	dst.Code("\n")

	dst.Code("func (val *").Code(name).Code(") DbScanNames(columns ...").Code(name).Code("Field) []string {\n")
	if join {
		dst.Tab(1).Code("var result []string\n")
		var before string
		err := build.EnumField(typ, func(field *ast.Field, data *ast.DataType) error {
			db1 := build.GetDB(field.Name.Name, field.Tags)
			if db1 == nil {
				return nil
			}
			table := b.GetDataType(b.getFile(typ.Name), field.Type.Type().(*ast.Ident).Name)
			if nil == table {
				return nil
			}

			as := db1.Name
			if len(as) == 0 {
				as = build.StringToUnderlineName(field.Name.Name)
			}

			fName := build.StringToHumpName(field.Name.Name)
			dst.Tab(1).Code("for _, name := range val.").Code(fName).Code(".DbScanNames(utl.Slice(columns, func(i int, v ").Code(name).Code("Field) ").Code(table.Name).Code("Field {\n")
			dst.Tab(2).Code("return ").Code(table.Name).Code("Field(v)")
			if len(before) > 0 {
				dst.Code(" - ").Code(table.Name).Code("Field(").Code(build.StringToFirstLower(before)).Code("FieldCount)")
			}
			dst.Code("\n")
			dst.Tab(1).Code("})...) {\n")
			dst.Tab(2).Code("result = append(result, \"").Code(as).Code(".\"+name)\n")
			dst.Tab(1).Code("}\n")
			before = table.Name
			return nil
		})
		if err != nil {
			return err
		}
	} else {
		dst.Tab(1).Code("if len(columns) == 0 {\n")
		dst.Tab(2).Code("return ").Code(build.StringToFirstLower(name)).Code("FieldDbGets[:]\n")
		dst.Tab(1).Code("}\n")

		dst.Tab(1).Code("result := make([]string, 0, len(columns))\n")
		dst.Tab(1).Code("for _, field := range columns {\n")
		dst.Tab(2).Code("if int(field) < len(").Code(build.StringToFirstLower(typ.Name.Name)).Code("FieldNames) {\n")
		dst.Tab(3).Code("result = append(result, ").Code(build.StringToFirstLower(typ.Name.Name)).Code("FieldDbGets[field])\n")

		dst.Tab(2).Code("}\n")
		dst.Tab(1).Code("}\n")
	}
	dst.Tab(1).Code("return result\n")
	dst.Code("}\n")
	dst.Code("\n")
	return nil
}

func (b *Builder) printNameData(dst *build.Writer, typ *ast.DataType) {
	name := build.StringToHumpName(typ.Name.Name)
	dst.Code("func (val *" + name + ") DbName() string {\n")
	dst.Tab(1).Code("return `" + build.StringToUnderlineName(typ.Name.Name) + "`\n")
	dst.Code("}\n")
	dst.Code("\n")
}

func (b *Builder) getItemAndValue(fields []*build.DBField, key string) ([]string, strings.Builder, strings.Builder) {
	var item []string
	scan := strings.Builder{}
	ques := strings.Builder{}
	isFist := true
	for _, field := range fields {
		get := ""
		if field.DB.Get == "-" {
			continue
		} else if 0 < len(field.DB.Get) {
			get = strings.ReplaceAll(field.DB.Get, "?", build.StringToUnderlineName(field.DB.Name))
		} else if "self" == key {
			get = build.StringToUnderlineName(field.DB.Name)
		} else {
			continue
		}
		build.StringToUnderlineName(field.DB.Name)
		if !isFist {
			scan.WriteString(", ")
			ques.WriteString(", ")
		}
		isFist = false
		item = append(item, get)
		scan.WriteString(b.converter(field, "val"))
		ques.WriteString("?")
	}
	return item, scan, ques

}

// primaryColumn 保留未标注主键的旧表默认使用 id 的约定。
func primaryColumn(key *build.DBField) string {
	if key.DB.Key {
		return key.DB.Name
	}
	return "id"
}

// isWriteCondition 排除脚手架生成的默认条件和空片段。
func isWriteCondition(text string) bool {
	condition := strings.ToLower(strings.Join(strings.Fields(text), ""))
	switch strings.TrimPrefix(condition, "and") {
	case "", "1=1", "true", "is_deleted=0":
		return false
	}
	return true
}

// getWhere 只统计实际加入 SQL 的业务条件，写入语句自带的默认条件不参与判断。
func (b *Builder) getWhere(dst *build.Writer, fields []*build.DBField, write bool) *build.Writer {
	where := build.NewWriter()
	where.Packages = dst.Packages
	guard := write
	if write {
		for _, field := range fields {
			if !build.IsNil(field.Field.Type) && len(field.DB.Where) == 1 && isWriteCondition(field.DB.Where[0]) {
				guard = false
				break
			}
		}
	}
	if guard {
		where.Import("errors")
		where.Tab(1).Code("hasWhere := false\n")
	}
	for _, field := range fields {
		text := field.DB.Where
		name := "g." + build.StringToHumpName(field.Field.Name.Name)
		for i, item := range text {
			if strings.TrimSpace(item) == "" {
				continue
			}
			condition, index := "", ""
			if build.IsNil(field.Field.Type) {
				condition = "nil != " + name
			}
			if len(text) > 1 && build.IsArray(field.Field.Type) {
				index = "[" + strconv.Itoa(i) + "]"
				if condition != "" {
					condition += " && " + strconv.Itoa(i) + " < len(" + name + ")"
				} else if write && i == 0 {
					where.Import("errors")
					where.Tab(1).Code("if len(" + name + ") < " + strconv.Itoa(len(text)) + " { return 0, 0, errors.New(\"incomplete WHERE range\") }\n")
				}
				if (condition != "" || write) && field.Field.Type.(*ast.ArrayType).VType.Empty {
					if condition != "" {
						condition += " && "
					}
					condition += "nil != " + name + index
				}
			}
			if condition != "" {
				where.Tab(1).Code("if " + condition + " {\n")
			}
			if write && index == "" && build.IsArray(field.Field.Type) && field.DB.Converter == "" {
				where.Import("errors")
				where.Tab(1).Code("if len(" + name + ") == 0 { return 0, 0, errors.New(\"empty WHERE list\") }\n")
			}
			_ = b.printParam(where, item, field, fields, index, "\ts", "g")
			if guard && isWriteCondition(item) {
				where.Tab(1).Code("hasWhere = true\n")
			}
			if condition != "" {
				where.Tab(1).Code("}\n")
			}
		}
	}
	if guard {
		where.Tab(1).Code("if !hasWhere { return 0, 0, errors.New(\"missing WHERE condition\") }\n")
	}
	return where
}

// printGroup 共用列表和计数的分组条件，可选字段为空时不产生分组。
func (b *Builder) printGroup(dst *build.Writer, fields []*build.DBField) bool {
	found := false
	for _, field := range fields {
		if field.DB.Group == "" {
			continue
		}
		if !found {
			dst.Tab(1).Code("var group db.Builder\n")
			dst.Tab(1).Code("group.Del(\",\")\n")
			found = true
		}
		if build.IsNil(field.Field.Type) {
			dst.Tab(1).Code("if nil != g." + build.StringToHumpName(field.Field.Name.Name) + " {\n")
		}
		dst.Tab(1).Code("group.T(\",\")")
		_ = b.printParam(dst, field.DB.Group, field, fields, "", "", "g")
		if build.IsNil(field.Field.Type) {
			dst.Tab(1).Code("}\n")
		}
	}
	return found
}

func (b *Builder) getParamWhere(dst *build.Writer, fields []*build.DBField, page, orderBy, groupBy bool, dName string) *build.Writer {
	where := b.getWhere(dst, fields, false)

	if groupBy && b.printGroup(where, fields) {
		where.Tab(1).Code("if !group.IsEmpty() {\n")
		where.Tab(2).Code("s.T(\"GROUP BY \").Join(&group)\n")
		where.Tab(1).Code("}\n")
	}

	if orderBy {
		temp := false
		for _, field := range fields {
			order := field.DB.Order
			if 0 < len(order) {
				temp = true
				break
			}
		}
		if temp {
			where.Tab(1).Code("order := db.NewBuilder()\n")
			for _, field := range fields {
				order := field.DB.Order
				if 0 < len(order) {
					if !build.IsArray(field.Field.Type) {
						tab := 0
						if build.IsNil(field.Field.Type) {
							tab = 1
							where.Tab(tab).Code("if nil != g.").Code(build.StringToHumpName(field.Field.Name.Name)).Code(" {\n")
						}
						where.Tab(tab + 1).Code("if !order.IsEmpty() {\n")
						where.Tab(tab + 2).Code("order.T(\", \")\n")
						where.Tab(tab + 1).Code("}\n")
						where.Tab(tab + 1).Code("order")
						_ = b.printParam(where, order, field, fields, "", "", "g")
						if build.IsNil(field.Field.Type) {
							where.Tab(tab).Code("}\n")
						}
					} else {
						where.Tab(1).Code("for i := 0; i < len(g.").Code(build.StringToHumpName(field.Field.Name.Name)).Code("); i += 2 {\n")
						where.Tab(2).Code("if strings.ToUpper(g.").Code(build.StringToHumpName(field.Field.Name.Name)).Code("[i+1]) == \"DESC\" || strings.ToUpper(g.").Code(build.StringToHumpName(field.Field.Name.Name)).Code("[i+1]) == \"ASC\" {\n")
						where.Tab(3).Code("if !order.IsEmpty() {\n")
						where.Tab(4).Code("order.T(\", \")\n")
						where.Tab(3).Code("}\n")
						where.Tab(3).Code("order.T(g.").Code(build.StringToHumpName(field.Field.Name.Name)).Code("[i]).T(\" \").T(strings.ToUpper(g.").Code(build.StringToHumpName(field.Field.Name.Name)).Code("[i+1]))\n")
						where.Tab(2).Code("}\n")
						where.Tab(1).Code("}\n")
					}
				}
			}
			where.Tab(1).Code("if !order.IsEmpty() {\n")
			where.Tab(2).Code("s.T(\"ORDER BY \").Join(order)\n")
			where.Tab(1).Code("}\n")
		}
	}

	if page {
		if limit, ok := b.getLimit(fields); ok {
			limitName := build.StringToHumpName(limit.Field.Name.Name)
			if offset, ok := b.getOffset(fields); ok {
				offsetName := build.StringToHumpName(offset.Field.Name.Name)
				if build.IsNil(offset.Field.Type) || build.IsNil(limit.Field.Type) {
					if !build.IsNil(offset.Field.Type) {
						where.Tab(1).Code("if nil != g." + limitName + " {\n")
					} else if !build.IsNil(limit.Field.Type) {
						where.Tab(1).Code("if nil != g." + offsetName + " {\n")
					} else {
						where.Tab(1).Code("if nil != g." + offsetName + " && nil != g." + limitName + " {\n")
					}
					where.Tab(2).Code("s.T(\" LIMIT " + offset.DB.Offset + ", " + limit.DB.Limit + "\")")
					where.Code(".P(g." + offsetName + ", g." + limitName + ")\n")
					where.Tab(1).Code("}\n")
				} else {
					where.Tab(1).Code("s.T(\" LIMIT " + offset.DB.Offset + ", " + limit.DB.Limit + "\")")
					where.Code(".P(g." + offsetName + ", g." + limitName + ")\n")
				}

			} else {

				if build.IsNil(limit.Field.Type) {
					where.Tab(1).Code("if nil != g." + limitName + " {\n")
					where.Tab(2).Code("s.T(\" LIMIT " + limit.DB.Limit + "\")")
					where.Code(".P(g." + limitName + ")\n")
					where.Tab(1).Code("}\n")
				} else {
					where.Tab(1).Code("s.T(\" LIMIT " + limit.DB.Limit + "\")")
					where.Code(".P(g." + limitName + ")\n")
				}
			}
		}
	}
	return where
}

func (b *Builder) findField(fields []*build.DBField, name string) *build.DBField {
	for _, item := range fields {
		if item.Field.Name.Name == name {
			return item
		}
	}
	return nil
}

var paramRex = regexp.MustCompile(`(\?{\w+})|(\${\w+})|\$|\?`)

func (b *Builder) printParam(buf *build.Writer, text string, self *build.DBField, fields []*build.DBField, array, tab, object string) error {
	match := paramRex.FindAllStringSubmatchIndex(text, -1)
	buf.Code(tab)
	if nil != match {
		var index = 0
		for _, item := range match {
			if 0 < item[0] {
				buf.Code(".T(\"")
				buf.Code(text[index:item[0]])
				buf.Code("\")")
			}
			t := text[item[0]:item[1]]
			if t == "$" || (2 < len(t) && "${" == t[0:2]) {
				field := self
				if t != "$" {
					field = b.findField(fields, t[2:len(t)-1])
				}

				buf.Code(".T(")
				if build.IsNil(field.Field.Type) {
					buf.Code("*").Code(object).Code(".")
				} else {
					buf.Code(object).Code(".")
				}
				buf.Code(build.StringToHumpName(field.Field.Name.Name))
				buf.Code(")")

			} else if t == "?" || (2 < len(t) && "?{" == t[0:2]) {
				field := self
				temp := array
				if t != "?" {
					field = b.findField(fields, t[2:len(t)-1])
					temp = ""
				}
				if nil == field {
					return scanner.Error{
						//Pos: b.Position(data.Name.Pos()),
						Msg: "Invalid name: " + t[2:len(t)-1],
					}
				}
				if 0 == len(field.DB.Converter) && build.IsArray(field.Field.Type) && 0 == len(temp) {
					buf.Code(".L(\",\", ")
					buf.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hutl", "utl")
					buf.Code("utl.ToAnyList(").Code(object).Code("." + build.StringToHumpName(field.Field.Name.Name) + ")...")
				} else {
					buf.Code(".V(")
					buf.Code(b.converter(field, object))
					buf.Code(temp)
				}
				buf.Code(")")
			}
			index = item[1]
		}
		if index < len(text) {
			buf.Code(".T(\"")
			buf.Code(text[index:])
			buf.Code("\")")
		}
	} else {
		buf.Code(".T(\"")
		buf.Code(text)
		buf.Code("\")")
	}
	buf.Code("\n")
	return nil
}

func (b *Builder) printJoin(dst *build.Writer, typ *ast.DataType, db *build.DB, fType *ast.DataType, c *cache) error {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	fName := build.StringToHumpName(fType.Name.Name)

	dst.Code("func (g " + fName + ") DbJoin(ctx context.Context) *db.Builder {\n")
	dst.Tab(1).Code("s := db.NewBuilder()\n")
	isFast := true
	err := build.EnumField(typ, func(field *ast.Field, data *ast.DataType) error {
		db1 := build.GetDB(field.Name.Name, field.Tags)
		if db1 == nil {
			return nil
		}
		table := b.GetDataType(b.getFile(typ.Name), field.Type.Type().(*ast.Ident).Name)
		if nil == table {
			return nil
		}
		typ := table.Decl.(*ast.TypeSpec).Type.(*ast.DataType)
		dName := build.StringToUnderlineName(typ.Name.Name)
		if len(db1.Join) > 0 {
			dst.Tab(1).Code("s").Code(".T(\"").Code(db1.Join[0]).Code(" JOIN\")\n")
		}
		name := db1.Name
		if len(name) == 0 {
			name = build.StringToUnderlineName(field.Name.Name)
		}
		if isFast {
			dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(dName).Code("\")\n")
			isFast = false
		} else {
			dst.Tab(1).Code("schema, table = db.SchemaTable(ctx, \"").Code(dName).Code("\")\n")
		}

		dst.Tab(1).Code("s.T(schema).T(\".\").T(table)").Code(".T(\"AS ").Code(name).Code("\")")
		if len(db1.Join) > 1 {
			dst.Code(".T(\"").Code(db1.Join[1]).Code("\")")
		}
		dst.Code("\n")
		return nil
	})
	if err != nil {
		return err
	}

	dst.Tab(1).Code("return s\n")
	dst.Code("}\n\n")

	dst.Code("func (g " + fName + ") DbWhere() *db.Builder {\n")
	dst.Tab(1).Code("s := db.NewBuilder()\n")
	index := 0
	err = build.EnumField(typ, func(field *ast.Field, data *ast.DataType) error {
		db1 := build.GetDB(field.Name.Name, field.Tags)
		if db1 == nil {
			return nil
		}
		name := db1.Name
		if len(name) == 0 {
			name = build.StringToUnderlineName(field.Name.Name)
		}

		if index == 0 {
			dst.Tab(1).Code("s.T(\"").Code(name).Code(".is_deleted = 0\")\n")
		} else {
			dst.Tab(1).Code("s.T(\"AND ").Code(name).Code(".is_deleted = 0\")\n")
		}
		index++
		return nil
	})
	if err != nil {
		return err
	}
	dst.Tab(1).Code("return s\n")
	dst.Code("}\n\n")
	return nil
}

func (b *Builder) printListData(dst *build.Writer, typ *ast.DataType, key string, db *build.DB, wFields []*build.DBField, fields []*build.DBField, fType *ast.DataType, c *cache) {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	fName := build.StringToHumpName(fType.Name.Name)
	dName := build.StringToHumpName(typ.Name.Name)
	if typ != fType {
		key = "self"
	} else if "self" == key {
		dName = fName
	}
	w := b.getParamWhere(dst, wFields, true, true, true, dName)
	dst.AddImports(w.GetImports())

	dst.Code("func (g " + fName + ") DbList(ctx context.Context, columns ...").Code(dName).Code("Field) ([]").Code(dName).Code(", error) {\n")
	dst.Tab(1).Code("var val ").Code(dName).Code("\n")
	dst.Tab(1).Code("s := db.NewBuilder()\n")

	dst.Import("strings")
	dst.Tab(1).Code("s.T(\"SELECT \").T(strings.Join(val.DbScanNames(columns...), \", \")).T(\" FROM \")\n")
	join := len(db.Join) > 0 && strings.ToLower(db.Join[0]) == "true"
	if join {
		dst.Tab(1).Code("s.Join(val.DbJoin(ctx))\n")
		dst.Tab(1).Code("s.T(\"WHERE\")").Code(".Join(val.DbWhere())\n")
	} else {
		dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(db.Name).Code("\")\n")
		dst.Tab(1).Code("s.T(schema).T(\".\").T(table)\n")
		dst.Tab(1).Code("s.T(\"WHERE is_deleted = 0\")\n")
	}

	dst.Code(w.GetCode().String())

	tab := 0
	if nil != c && !join {
		tab = 1
		dst.Import("math/rand")
		dst.Import("time")

		dst.Tab(1).Code("return db.SaveCache(ctx, schema, table, s, time.Duration(rand.Intn(").Code(strconv.Itoa(c.max))
		dst.Code("-").Code(strconv.Itoa(c.min)).Code(")+").Code(strconv.Itoa(c.min)).Code(")*time.Second, ")
		dst.Code("func(ctx context.Context) ([]").Code(dName).Code(", error) {\n")
	}
	dst.Import("database/sql")
	dst.Tab(tab + 1).Code("var ret []").Code(dName).Code("\n")
	dst.Tab(tab + 1).Code("_, err := s.Query(ctx, func(rows *sql.Rows) (bool, error) {\n")
	dst.Tab(tab + 2).Code("var val ").Code(dName).Code("\n")
	dst.Tab(tab + 2).Code("err := rows.Scan(val.DbScanColumns(columns...)...)\n")
	dst.Tab(tab + 2).Code("if err == nil {\n")
	dst.Tab(tab + 3).Code("ret = append(ret, val)\n")
	dst.Tab(tab + 2).Code("}\n")
	dst.Tab(tab + 2).Code("return true, err\n")
	dst.Tab(tab + 1).Code("})\n")

	dst.Tab(tab + 1).Code("return ret, err\n")
	if nil != c && !join {
		dst.Tab(1).Code("})\n")
	}
	dst.Code("}\n")
	dst.Code("\n")
}

func (b *Builder) printListAsyncData(dst *build.Writer, typ *ast.DataType, key string, db *build.DB, wFields []*build.DBField, fields []*build.DBField, fType *ast.DataType, c *cache) {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	fName := build.StringToHumpName(fType.Name.Name)
	dName := build.StringToHumpName(typ.Name.Name)
	if typ != fType {
		key = "self"
	} else if "self" == key {
		dName = fName
	}
	w := b.getParamWhere(dst, wFields, true, true, true, dName)
	dst.AddImports(w.GetImports())

	dst.Code("func (g " + fName + ") DbListAsync(ctx context.Context, fn func(ctx context.Context, ret *").Code(dName).Code(") (bool, error), columns ...").Code(dName).Code("Field) error {\n")
	dst.Tab(1).Code("var val ").Code(dName).Code("\n")
	dst.Tab(1).Code("s := db.NewBuilder()\n")

	dst.Import("strings")
	dst.Tab(1).Code("s.T(\"SELECT \").T(strings.Join(val.DbScanNames(columns...), \", \")).T(\" FROM \")\n")
	join := len(db.Join) > 0 && strings.ToLower(db.Join[0]) == "true"
	if join {
		dst.Tab(1).Code("s.Join(val.DbJoin(ctx))\n")
		dst.Tab(1).Code("s.T(\"WHERE\")").Code(".Join(val.DbWhere())\n")
	} else {
		dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(db.Name).Code("\")\n")
		dst.Tab(1).Code("s.T(schema).T(\".\").T(table)\n")
		dst.Tab(1).Code("s.T(\"WHERE is_deleted = 0\")\n")
	}
	dst.Code(w.GetCode().String())

	tab := 0
	dst.Import("database/sql")
	dst.Tab(tab + 1).Code("_, err := s.Query(ctx, func(rows *sql.Rows) (bool, error) {\n")
	dst.Tab(tab + 2).Code("var val ").Code(dName).Code("\n")
	dst.Tab(tab + 2).Code("err := rows.Scan(val.DbScanColumns(columns...)...)\n")
	dst.Tab(tab + 2).Code("if err != nil {\n")
	dst.Tab(tab + 3).Code("return false, err\n")
	dst.Tab(tab + 2).Code("}\n")
	dst.Tab(tab + 2).Code("return fn(ctx, &val)\n")
	dst.Tab(tab + 1).Code("})\n")

	dst.Tab(1).Code("return err\n")
	dst.Code("}\n")
	dst.Code("\n")
}

func (b *Builder) printMapData(dst *build.Writer, key string, typ *ast.DataType, db *build.DB, wFields []*build.DBField, fields []*build.DBField, fType *ast.DataType, keyName string, c *cache) {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	kType, KName, ok := b.getKey(dst, fields, keyName)
	if !ok {
		return
	}
	fName := build.StringToHumpName(fType.Name.Name)
	dName := build.StringToHumpName(typ.Name.Name)
	if typ != fType {
		key = "self"
	} else if "self" == key {
		dName = fName
	}
	w := b.getParamWhere(dst, wFields, true, true, true, dName)
	dst.AddImports(w.GetImports())
	dst.AddImports(kType.GetImports())
	dst.AddImports(KName.GetImports())

	dst.Code("func (g " + fName + ") DbMap(ctx context.Context, columns ...").Code(dName).Code("Field) (map[" + kType.String() + "]*").Code(dName).Code(", error) {\n")
	dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(db.Name).Code("\")\n")
	dst.Tab(1).Code("s := db.NewBuilder()\n")

	dst.Tab(1).Code("var val ").Code(dName).Code("\n")
	dst.Tab(1).Code("s.T(\"SELECT \").T(strings.Join(val.DbScanNames(columns...), \", \")).T(\" FROM \").T(schema).T(\".\").T(table).T(\" WHERE is_deleted = 0\")\n")
	dst.Code(w.GetCode().String())

	tab := 0
	if nil != c {
		tab = 1
		dst.Import("math/rand")
		dst.Import("time")

		dst.Tab(1).Code("return db.SaveCache(ctx, schema, table, s, time.Duration(rand.Intn(").Code(strconv.Itoa(c.max))
		dst.Code("-").Code(strconv.Itoa(c.min)).Code(")+").Code(strconv.Itoa(c.min)).Code(")*time.Second,")
		dst.Code(" func(ctx context.Context) (map[").Code(kType.String()).Code("]*").Code(dName).Code(", error) {\n")
	}
	dst.Import("database/sql")
	dst.Tab(tab + 1).Code("ret := make(map[" + kType.String() + "]*").Code(dName).Code(")\n")
	dst.Tab(tab + 1).Code("_, err := s.Query(ctx, func(rows *sql.Rows) (bool, error) {\n")
	dst.Tab(tab + 2).Code("var val ").Code(dName).Code("\n")
	dst.Tab(tab + 2).Code("err := rows.Scan(val.DbScanColumns(columns...)...)\n")
	dst.Tab(tab + 2).Code("if err == nil {\n")
	dst.Tab(tab + 3).Code("ret[val.Get" + build.StringToHumpName(KName.String()) + "()] = &val\n")
	dst.Tab(tab + 2).Code("}\n")
	dst.Tab(tab + 2).Code("return true, err\n")
	dst.Tab(tab + 1).Code("})\n")
	dst.Tab(tab + 1).Code("return ret, err\n")
	if nil != c {
		dst.Tab(1).Code("})\n")
	}
	dst.Code("}\n")
	dst.Code("\n")
}

func (b *Builder) printCountData(dst *build.Writer, typ *ast.DataType, db *build.DB, wFields []*build.DBField, fType *ast.DataType, fFields []*build.DBField, c *cache, count *ast.BasicLit) error {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	fName := build.StringToHumpName(fType.Name.Name)

	w := b.getWhere(dst, wFields, false)
	dst.AddImports(w.GetImports())

	dst.Code("func (g " + fName + ") DbCount(ctx context.Context) (int64, error) {\n")
	join := len(db.Join) > 0 && strings.ToLower(db.Join[0]) == "true"
	if join {
		dName := build.StringToHumpName(typ.Name.Name)
		dst.Tab(1).Code("var v ").Code(dName).Code("\n")
	} else {
		dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(db.Name).Code("\")\n")
	}

	dst.Tab(1).Code("s := db.NewBuilder()\n")
	grouped := b.printGroup(dst, wFields)
	if grouped {
		dst.Tab(1).Code("if !group.IsEmpty() {\n")
		dst.Tab(2).Code("s.T(\"SELECT COUNT(1) FROM (SELECT 1 FROM \")\n")
		dst.Tab(1).Code("} else {\n")
	}
	dst.Tab(1).Code("s.T(\"SELECT COUNT(\")")

	err := b.printCount(dst, count, wFields, "", "")
	if err != nil {
		return err
	}

	dst.Code(".T(\") FROM \")")
	if grouped {
		dst.Code("\n\t}\n\ts")
	}
	if join {
		dst.Code(".Join(v.DbJoin(ctx)).T(\"WHERE\").Join(v.DbWhere())\n")
	} else {
		dst.Code(".T(schema).T(\".\").T(table).T(\" WHERE is_deleted = 0\")\n")
	}
	dst.Code(w.GetCode().String())
	if grouped {
		dst.Tab(1).Code("if !group.IsEmpty() {\n")
		dst.Tab(2).Code("s.T(\"GROUP BY \").Join(&group).T(\") AS grouped\")\n")
		dst.Tab(1).Code("}\n")
	}

	tab := 0
	if nil != c && !join {
		tab = 1
		dst.Import("math/rand")
		dst.Import("time")

		dst.Tab(1).Code("return db.SaveCache(ctx, schema, table, s, time.Duration(rand.Intn(").Code(strconv.Itoa(c.max))
		dst.Code("-").Code(strconv.Itoa(c.min)).Code(")+").Code(strconv.Itoa(c.min)).Code(")*time.Second,")
		dst.Code(" func(ctx context.Context) (int64, error) {\n")
	}
	dst.Import("database/sql")
	dst.Tab(tab + 1).Code("var val int64\n")
	dst.Tab(tab + 1).Code("_, err := s.Query(ctx, func(rows *sql.Rows) (bool, error) {\n")
	dst.Tab(tab + 2).Code("return false, rows.Scan(&val)\n")
	dst.Tab(tab + 1).Code("})\n")
	dst.Tab(tab + 1).Code("return val, err\n")
	if nil != c && !join {
		dst.Tab(1).Code("})\n")
	}
	dst.Code("}\n")
	dst.Code("\n")
	return nil
}

func (b *Builder) printCount(buf *build.Writer, count *ast.BasicLit, fields []*build.DBField, array, tab string) error {
	text := strings.Trim(count.Value, "\"")
	match := paramRex.FindAllStringSubmatchIndex(text, -1)
	buf.Code(tab)
	if nil != match {
		var index = 0
		for _, item := range match {
			if 0 < item[0] {
				buf.Code(".T(\"")
				buf.Code(text[index:item[0]])
				buf.Code("\")")
			}
			t := text[item[0]:item[1]]
			if t == "$" || (2 < len(t) && "${" == t[0:2]) {
				field := b.findField(fields, t[2:len(t)-1])
				if nil == field {
					return build.NewError(count.Pos()+1, "Not find field: "+text)
				}
				buf.Code(".T(").Code("g.Get").Code(build.StringToHumpName(field.Field.Name.Name)).Code("())")
			} else if t == "?" || (2 < len(t) && "?{" == t[0:2]) {
				field := b.findField(fields, t[2:len(t)-1])
				if nil == field {
					return build.NewError(count.Pos()+1, "Not find field: "+text)
				}
				buf.Code(".V(").Code("g.").Code(build.StringToHumpName(field.Field.Name.Name)).Code(")")
			}

			index = item[1]
		}
		if index < len(text) {
			buf.Code(".T(\"")
			buf.Code(text[index:])
			buf.Code("\")")
		}
	} else {
		buf.Code(".T(\"")
		buf.Code(text)
		buf.Code("\")")
	}
	return nil
}

func (b *Builder) printDeleteData(dst *build.Writer, db *build.DB, w *build.Writer, fType *ast.DataType, c bool) {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	fName := build.StringToHumpName(fType.Name.Name)

	dst.AddImports(w.GetImports())

	dst.Code("func (g " + fName + ") DbDel(ctx context.Context) (int64, int64, error) {\n")
	dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(db.Name).Code("\")\n")
	dst.Tab(1).Code("s := db.NewBuilder()\n")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/htime")
	dst.Tab(1).Code("s.T(\"UPDATE \").T(schema).T(\".\").T(table).T(\" SET is_deleted = 1, delete_time = \").V(htime.NowTime()).T(\" WHERE is_deleted = 0\")\n")
	dst.Code(w.GetCode().String())

	if c {
		dst.Tab(1).Code("return db.ClearCache(ctx, schema, table, s.Exec)\n")
	} else {
		dst.Tab(1).Code("return s.Exec(ctx)\n")
	}
	dst.Code("}\n\n")
}

func (b *Builder) printRemoveData(dst *build.Writer, db *build.DB, w *build.Writer, fType *ast.DataType, c bool) {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	fName := build.StringToHumpName(fType.Name.Name)

	dst.AddImports(w.GetImports())

	dst.Code("func (g " + fName + ") DbRemove(ctx context.Context) (int64, int64, error) {\n")
	dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(db.Name).Code("\")\n")
	dst.Tab(1).Code("s := db.NewBuilder()\n")
	dst.Tab(1).Code("s.T(\"DELETE FROM \").T(schema).T(\".\").T(table).T(\" WHERE 1 = 1\")\n")
	dst.Code(w.GetCode().String())

	if c {
		dst.Tab(1).Code("return db.ClearCache(ctx, schema, table, s.Exec)\n")
	} else {
		dst.Tab(1).Code("return s.Exec(ctx)\n")
	}
	dst.Code("}\n\n")
}

func (b *Builder) printInsertData(dst *build.Writer, typ *ast.DataType, val string, db *build.DB, wFields []*build.DBField, fields []*build.DBField, fType *ast.DataType, key *build.DBField, c *cache) {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	fName := build.StringToHumpName(fType.Name.Name)
	if typ != fType {
		val = "parent"
	}
	w := b.getParamWhere(dst, wFields, false, false, false, "")
	dst.AddImports(w.GetImports())

	dst.Code("func (g " + fName + ") DbInsert(ctx context.Context, action db.InsertAction) (int64, int64, error) {\n")
	dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(db.Name).Code("\")\n")
	dst.Tab(1).Code("s := db.NewBuilder()\n")
	dst.Tab(1).Code("v := db.NewBuilder()\n")
	dst.Tab(1).Code("s.T(action.String()).T(schema).T(\".\").T(table).T(\" (\").Del(\",\")\n")
	dst.Tab(1).Code("v.T(\"VALUES(\").Del(\",\")\n")

	for _, field := range fields {
		set := ""
		if 0 < len(field.DB.Set) {
			set = field.DB.Set
		} else if "self" == val {
			set = "?"
		} else {
			continue
		}

		tag := 0
		name := build.StringToHumpName(field.Field.Name.Name)
		if build.IsNil(field.Field.Type) && !field.DB.Force {
			dst.Tab(1).Code("if nil != g.")
			dst.Code(name)
			dst.Code(" {\n")
			tag = 1
		}

		dst.Tab(tag + 1).Code("s.T(\",\").T(\"").Code(field.DB.Name).Code("\")\n")
		dst.Tab(tag + 1).Code("v.T(\",\")")
		_ = b.printParam(dst, set, field, fields, "", "", "g")
		if tag > 0 {
			dst.Tab(1).Code("}\n")
		}
		dst.Code("\n")
	}
	dst.Tab(1).Code("s.T(\") \")\n")
	dst.Tab(1).Code("v.T(\") \")\n")
	dst.Tab(1).Code("s.Join(v)\n")
	if nil != c {
		dst.Tab(1).Code("return db.ClearCache(ctx, schema, table, s.Exec)\n")
	} else {
		dst.Tab(1).Code("return s.Exec(ctx)\n")
	}
	dst.Code("}\n\n")
}

func (b *Builder) printInsertBatchData(dst *build.Writer, typ *ast.DataType, db *build.DB, fields []*build.DBField, key *build.DBField, isCache bool) {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	name := build.StringToHumpName(typ.Name.Name)
	dst.Code("func (g " + name + ") DbInsertBatch(ctx context.Context, action db.InsertAction, list ...*" + name + ") (int64, int64, error) {\n")
	dst.Tab(1).Code("if nil == list || 0 == len(list) {\n")
	dst.Tab(2).Code("return 0, 0, nil\n")
	dst.Tab(1).Code("}\n\n")

	dst.Tab(1).Code("limit := int(db.BatchLimit(ctx))\n")
	dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(db.Name).Code("\")\n\n")

	dst.Tab(1).Code("exec := func(ctx context.Context) (total int64, lastId int64, err error) {\n")
	dst.Tab(2).Code("for j := 0; j < len(list); j += limit {\n")
	dst.Tab(3).Code("s := db.NewBuilder()\n")
	dst.Tab(3).Code("s.T(action.String()).T(schema).T(\".\").T(table).T(\" (")
	isFist := true
	for _, field := range fields {
		if !isFist {
			dst.Code(", ")
		}
		isFist = false
		dst.Code(field.DB.Name)
	}
	dst.Code(") VALUES\")\n")
	dst.Tab(3).Code("end := min(j+limit, len(list))\n")
	dst.Tab(3).Code("for i, val := range list[j:end] {\n")
	dst.Tab(4).Code("if 0 != i {\n")
	dst.Tab(5).Code("s.T(\",\")\n")
	dst.Tab(4).Code("}\n")
	dst.Tab(4).Code("s.T(\"(\").L(\",\", ")
	isFist = true
	for _, field := range fields {
		if !isFist {
			dst.Code(", ")
		}
		isFist = false
		dst.Code(b.converter(field, "val"))
	}
	dst.Code(").T(\")\")\n")
	dst.Tab(3).Code("}\n")
	dst.Tab(3).Code("count, id, err := s.Exec(ctx)\n")
	dst.Tab(3).Code("if err != nil {\n")
	dst.Tab(4).Code("return 0, 0, err\n")
	dst.Tab(3).Code("}\n")
	dst.Tab(3).Code("total += count\n")
	dst.Tab(3).Code("lastId = id\n")

	dst.Tab(2).Code("}\n")
	dst.Tab(2).Code("return\n")
	dst.Tab(1).Code("}\n")

	if isCache {
		dst.Tab(1).Code("return db.ClearCache(ctx, schema, table, exec)\n")
	} else {
		dst.Tab(1).Code("return exec(ctx)\n")
	}
	dst.Code("}\n\n")
}

func (b *Builder) printUpdateData(dst *build.Writer, typ *ast.DataType, key string, db *build.DB, w *build.Writer, fields []*build.DBField, fType *ast.DataType, c *cache) {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	fName := build.StringToHumpName(fType.Name.Name)
	object := "g"
	dst.AddImports(w.GetImports())

	dst.Code("func (g " + fName + ") DbUpdate(ctx context.Context")
	if key == "parent" {
		object = "d"
		dst.Code(", d *").Code(build.StringToHumpName(typ.Name.Name))
	}
	dst.Code(") (int64, int64, error) {\n")
	dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(db.Name).Code("\")\n")
	dst.Tab(1).Code("s := db.NewBuilder()\n")
	dst.Tab(1).Code("s.T(\"UPDATE \").T(schema).T(\".\").T(table).T(\" SET \").Del(\",\")\n")

	set, optional := b.printSet(typ, fields, typ == fType || key == "parent", SetWhereNil, object)
	if optional {
		dst.Tab(1).Code("isChange := false\n")
	}
	dst.AddImports(set.GetImports())
	dst.Code(set.String())

	dst.Tab(1).Code("s.T(\"WHERE 1 = 1 \")\n")
	dst.Code(w.String())
	if optional {
		dst.Tab(1).Code("if !isChange { return 0, 0, nil }\n")
	}
	dst.Code("\n")
	if nil != c {
		dst.Tab(1).Code("return db.ClearCache(ctx, schema, table, s.Exec)\n")
	} else {
		dst.Tab(1).Code("return s.Exec(ctx)\n")
	}
	dst.Code("}\n\n")
}

func (b *Builder) printSetData(dst *build.Writer, typ *ast.DataType, key string, db *build.DB, w *build.Writer, fields []*build.DBField, fType *ast.DataType, c *cache) {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	fName := build.StringToHumpName(fType.Name.Name)
	dst.AddImports(w.GetImports())

	object := "g"
	dst.Code("func (g " + fName + ") DbSet(ctx context.Context")
	if key == "parent" {
		object = "d"
		dst.Code(", d *").Code(build.StringToHumpName(typ.Name.Name))
	}
	dst.Code(") (int64, int64, error) {\n")
	dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(db.Name).Code("\")\n")
	dst.Tab(1).Code("s := db.NewBuilder()\n")
	dst.Tab(1).Code("s.T(\"UPDATE \").T(schema).T(\".\").T(table).T(\" SET \").Del(\",\")\n")

	set, _ := b.printSet(typ, fields, typ == fType || key == "parent", SetWhereNot, object)
	dst.AddImports(set.GetImports())
	dst.Code(set.String())

	dst.Tab(1).Code("s.T(\"WHERE 1 = 1 \")\n")
	dst.Code(w.String())
	dst.Code("\n")
	if nil != c {
		dst.Tab(1).Code("return db.ClearCache(ctx, schema, table, s.Exec)\n")
	} else {
		dst.Tab(1).Code("return s.Exec(ctx)\n")
	}
	dst.Code("}\n\n")
}

func (b *Builder) printUpdateChange(dst *build.Writer, typ *ast.DataType, key string, db *build.DB, w *build.Writer, fields []*build.DBField, fType *ast.DataType, c *cache) {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	uName := build.StringToHumpName(fType.Name.Name)
	dst.AddImports(w.GetImports())

	object := "g"
	dst.Code("func (g " + uName + ") DbUpdateChange(ctx context.Context")
	if key == "parent" {
		object = "d"
		dst.Code(", d *").Code(build.StringToHumpName(typ.Name.Name))
	}
	dst.Code(") (int64, int64, error) {\n")
	dst.Tab(1).Code("if len(" + object + ".changeFields) == 0 { return 0, 0, nil }\n")
	dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(db.Name).Code("\")\n")
	dst.Tab(1).Code("s := db.NewBuilder()\n")
	dst.Tab(1).Code("s.T(\"UPDATE \").T(schema).T(\".\").T(table).T(\" SET \").Del(\",\")\n")

	dst.Tab(1).Code("isChange := false\n")
	set, _ := b.printSet(typ, fields, typ == fType || key == "parent", SetWhereChange, object)
	dst.AddImports(set.GetImports())
	dst.Code(set.String())

	dst.Tab(1).Code("s.T(\"WHERE 1 = 1 \")\n")
	dst.Code(w.String())
	dst.Code("\n")
	dst.Tab(1).Code("if !isChange {\n")
	dst.Tab(2).Code("return 0, 0, nil\n")
	dst.Tab(1).Code("}\n")
	if nil != c {
		dst.Tab(1).Code("return db.ClearCache(ctx, schema, table, s.Exec)\n")
	} else {
		dst.Tab(1).Code("return s.Exec(ctx)\n")
	}
	dst.Code("}\n\n")

	if typ == fType {

	}
}
func (b *Builder) printChangesFields(dst *build.Writer, fType *ast.DataType) {
	uName := build.StringToHumpName(fType.Name.Name)

	lName := build.StringToFirstLower(fType.Name.Name)
	dst.Code("func (g *" + uName + ") DbSetChangeFields(fields ...").Code(uName).Code("Field) {\n")

	dst.Tab(1).Code("g.changeFields = make([]bool, ").Code(lName).Code("FieldCount)\n")
	dst.Tab(1).Code("for _, item := range fields {\n")
	dst.Tab(2).Code("g.changeFields[item] = true\n")
	dst.Tab(1).Code("}\n")
	dst.Code("}\n\n")

	dst.Code("func (g *" + uName + ") DbAllChangeFields() {\n")
	dst.Tab(1).Code("g.changeFields = make([]bool, ").Code(lName).Code("FieldCount)\n")
	dst.Tab(1).Code("for i := 0; i < int(").Code(lName).Code("FieldCount); i++ {\n")
	dst.Tab(2).Code("g.changeFields[i] = true\n")
	dst.Tab(1).Code("}\n")
	dst.Code("}\n\n")

	dst.Code("func (g *" + uName + ") DbClearChangeFields() {\n")
	dst.Tab(1).Code("g.changeFields = make([]bool, ").Code(lName).Code("FieldCount)\n")
	dst.Code("}\n\n")
}
func (b *Builder) printUpdateChanges(dst *build.Writer, typ *ast.DataType, val string, db *build.DB, key *build.DBField, fields []*build.DBField, fType *ast.DataType, c *cache) {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	uName := build.StringToHumpName(fType.Name.Name)
	dst.Code("func (g ").Code(uName).Code(") DbUpdateChanges(ctx context.Context")
	if val == "parent" {
		dst.Code(", list ...").Code(build.StringToHumpName(typ.Name.Name))
	} else {
		dst.Code(", list ...").Code(uName)
	}
	dst.Code(") (int64, int64, error) {\n")

	//dst.Tab(1).Code("isChange := false\n")
	//set := b.printSet(typ, fields, typ == fType || key == "parent", SetWhereChange, object)
	//dst.AddImports(set.GetImports())
	//dst.Code(set.String())
	//
	//dst.Tab(1).Code("s.T(\"WHERE 1 = 1 \")\n")
	//dst.Code(w.String())
	//dst.Code("\n")

	lName := build.StringToFirstLower(fType.Name.Name)
	dst.Tab(1).Code("builder := make(map[").Code(uName).Code("Field]*db.Builder, ").Code(lName).Code("FieldCount)\n")
	dst.Tab(1).Code("ids := make([]any, 0, len(list))\n")
	dst.Tab(1).Code("for i := 0; i < int(").Code(lName).Code("FieldCount); i++ {\n")
	dst.Tab(2).Code("builder[").Code(uName).Code("Field(i)] = db.NewBuilder()\n")
	dst.Tab(1).Code("}\n")

	dst.Tab(1).Code("for _, item := range list {\n")
	dst.Tab(2).Code("if len(item.changeFields) == 0 { continue }\n")
	dst.Tab(2).Code("isChange := false\n")
	keyName := build.StringToHumpName(key.Field.Name.Name)
	//allSet := typ == fType || key == "parent"
	for _, field := range fields {
		//set := ""
		//if 0 < len(field.DB.Set) {
		//	set = field.DB.Name + " = " + field.DB.Set
		//} else if allSet {
		//	set = field.DB.Name + " = ?"
		//} else {
		//	continue
		//}
		if field == key {
			continue
		}
		name := build.StringToHumpName(field.Field.Name.Name)
		dst.Tab(2).Code("if item.changeFields[").Code(uName).Code("Field_").Code(name).Code("] {\n")
		dst.Tab(3).Code("isChange = true\n")
		dst.Tab(3).Code("builder[").Code(uName).Code("Field_").Code(name).Code("].T(\"WHEN\").V(&item.").Code(keyName).Code(").T(\"THEN\").V(&item.").Code(name).Code(")\n")
		//_ = b.printParam(dst, set, field, fields, "", "", object)

		dst.Tab(2).Code("}\n")
	}

	dst.Tab(2).Code("if isChange {\n")
	if build.IsNil(key.Field.Type) {
		dst.Import("errors")
		dst.Tab(3).Code("if item.").Code(keyName).Code(" == nil { return 0, 0, errors.New(\"missing primary key\") }\n")
	}
	dst.Tab(3).Code("ids = append(ids, &item.").Code(keyName).Code(")\n")
	dst.Tab(2).Code("}\n")
	dst.Tab(1).Code("}\n")

	dst.Tab(1).Code("if len(ids) == 0 {\n")
	dst.Tab(2).Code("return 0, 0, nil\n")
	dst.Tab(1).Code("}\n")

	dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(db.Name).Code("\")\n")
	dst.Tab(1).Code("s := db.NewBuilder()\n")
	dst.Tab(1).Code("s.T(\"UPDATE \").T(schema).T(\".\").T(table).T(\" SET \").Del(\",\")\n")

	dst.Tab(1).Code("for i := 0; i < int(").Code(lName).Code("FieldCount); i++ {\n")
	dst.Tab(2).Code("if val, ok := builder[").Code(uName).Code("Field(i)]; ok && !val.IsEmpty() {\n")
	dst.Tab(3).Code("s.T(\", \").T(").Code(uName).Code("Field(i).DbName()).T(\"= CASE ").Code(primaryColumn(key)).Code("\").Join(val).T(\"ELSE\").T(").Code(uName).Code("Field(i).DbName()).T(\"END\")\n")
	dst.Tab(2).Code("}\n")
	dst.Tab(1).Code("}\n")

	dst.Tab(1).Code("s.T(\"WHERE 1 = 1 \")\n")
	dst.Tab(1).Code("s.T(\"AND ").Code(primaryColumn(key)).Code(" IN(\").L(\",\", ids...).T(\")\")\n")
	if nil != c {
		dst.Tab(1).Code("return db.ClearCache(ctx, schema, table, s.Exec)\n")
	} else {
		dst.Tab(1).Code("return s.Exec(ctx)\n")
	}
	dst.Code("}\n\n")
}

type SetWhere int

const (
	SetWhereNot    = 0
	SetWhereNil    = 1
	SetWhereChange = 2
)

func (b *Builder) printSet(typ *ast.DataType, fields []*build.DBField, allSet bool, where SetWhere, object string) (*build.Writer, bool) {
	uName := build.StringToHumpName(typ.Name.Name)
	dst := build.NewWriter()
	optional := where == SetWhereNil
	for _, field := range fields {
		if !field.DB.Key && (allSet || field.DB.Set != "") && (!build.IsNil(field.Field.Type) || field.DB.Force) {
			optional = false
			break
		}
	}
	for _, field := range fields {
		if field.DB.Key {
			continue
		}
		set := ""
		if 0 < len(field.DB.Set) {
			set = field.DB.Name + " = " + field.DB.Set
		} else if allSet {
			set = field.DB.Name + " = ?"
		} else {
			continue
		}

		isWhere := false
		name := build.StringToHumpName(field.Field.Name.Name)
		if where == SetWhereChange {
			isWhere = true
			dst.Tab(1).Code("if ").Code(object).Code(".changeFields[").Code(uName).Code("Field_").Code(name).Code("] {\n")
			dst.Tab(2).Code("isChange = true\n")
			dst.Tab(1)
		} else if where == SetWhereNil && build.IsNil(field.Field.Type) && !field.DB.Force {
			isWhere = true
			dst.Tab(1).Code("if nil != ").Code(object).Code(".")
			dst.Code(name)
			dst.Code(" {\n")
			dst.Tab(1)
		}

		if optional {
			dst.Tab(1).Code("isChange = true\n")
		}
		dst.Tab(1).Code("s.T(\",\")")
		_ = b.printParam(dst, set, field, fields, "", "", object)

		if isWhere {
			dst.Tab(1).Code("}\n")
		}
	}
	return dst, optional
}

func (b *Builder) printGetData(dst *build.Writer, typ *ast.DataType, key string, db *build.DB, wFields []*build.DBField, fields []*build.DBField, fType *ast.DataType, c *cache) {
	dst.Import("context")
	dst.Import("github.com/wskfjtheqian/hbuf_golang/pkg/hsql", "db")

	fName := build.StringToHumpName(fType.Name.Name)
	dName := build.StringToHumpName(typ.Name.Name)
	if typ == fType {
		key = "self"
	} else if "self" == key {
		dName = fName
	} else {
		key = "self"
	}

	w := b.getParamWhere(dst, wFields, false, true, true, dName)
	dst.AddImports(w.GetImports())

	dst.Code("func (g ").Code(fName).Code(") DbGet(ctx context.Context, columns ...").Code(dName).Code("Field) (*").Code(dName).Code(", error) {\n")
	dst.Tab(1).Code("schema, table := db.SchemaTable(ctx, \"").Code(db.Name).Code("\")\n")
	dst.Tab(1).Code("s := db.NewBuilder()\n")
	dst.Import("strings")
	dst.Tab(1).Code("var val *").Code(dName).Code("\n")

	dst.Tab(1).Code("s.T(\"SELECT \").T(strings.Join(val.DbScanNames(columns...), \", \")).T(\" FROM \").T(schema).T(\".\").T(table).T(\" WHERE is_deleted = 0\")\n")
	dst.Code(w.GetCode().String())
	dst.Tab(1).Code("s.T(\" LIMIT 1\")\n")

	tab := 0
	if nil != c {
		tab = 1
		dst.Import("math/rand")
		dst.Import("time")

		dst.Tab(1).Code("return db.SaveCache(ctx, schema, table, s, time.Duration(rand.Intn(").Code(strconv.Itoa(c.max))
		dst.Code("-").Code(strconv.Itoa(c.min)).Code(")+").Code(strconv.Itoa(c.min)).Code(")*time.Second,")
		dst.Code(" func(ctx context.Context) (*").Code(dName).Code(", error) {\n")
	}
	dst.Import("database/sql")
	dst.Tab(tab + 1).Code("_, err := s.Query(ctx, func(rows *sql.Rows) (bool, error) {\n")
	dst.Tab(tab + 2).Code("val = &").Code(dName).Code("{}\n")
	dst.Tab(tab + 2).Code("return false, rows.Scan(val.DbScanColumns(columns...)...)\n")
	dst.Tab(tab + 1).Code("})\n")
	dst.Tab(tab + 1).Code("return val, err\n")
	if nil != c {
		dst.Tab(1).Code("})\n")
	}
	dst.Code("}\n")
	dst.Code("\n")

}
