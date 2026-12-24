package format

import (
	"bufio"
	"fmt"
	"go/printer"
	"hbuf/pkg/ast"
	"hbuf/pkg/token"
	"io"
	"maps"
	"slices"
)

// Node 按声明顺序输出 HBuf 文件。
func Node(dst io.Writer, node interface{}) error {
	if n, ok := node.(*printer.CommentedNode); ok && n != nil {
		node = n.Node
	}
	file, ok := node.(*ast.File)
	if !ok || file == nil {
		return fmt.Errorf("format: expected *ast.File, got %T", node)
	}

	w := &formatter{bufio.NewWriter(dst), file.Comments}
	packages := slices.Collect(maps.Values(file.Packages))
	slices.SortFunc(packages, func(a, b *ast.PackageSpec) int {
		return int(a.Value.Pos() - b.Value.Pos())
	})
	for _, pkg := range packages {
		w.commentsBefore(pkg.Value.Pos(), "", pkg.Doc)
		fmt.Fprintf(w, "package %s = %s", pkg.Name, pkg.Value.Value)
		w.endLine(pkg.Comment)
	}
	if len(file.Imports) != 0 && len(packages) != 0 {
		w.WriteByte('\n')
	}
	for _, imp := range file.Imports {
		w.commentsBefore(imp.Pos(), "", imp.Doc)
		fmt.Fprintf(w, "import %s", imp.Path.Value)
		w.endLine(imp.Comment)
	}
	separate := len(packages)+len(file.Imports) > 0
	for _, spec := range file.Specs {
		decl, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		if separate {
			w.WriteByte('\n')
		}
		separate = true
		w.declaration(decl)
	}
	w.commentsBefore(token.NoPos, "", nil)
	return w.Flush()
}

type formatter struct {
	*bufio.Writer
	comments []*ast.CommentGroup
}

// commentsBefore 依次输出声明前的注释，包括未绑定到节点的独立注释。
func (w *formatter) commentsBefore(pos token.Pos, indent string, doc *ast.CommentGroup) {
	for len(w.comments) > 0 && (pos == token.NoPos || w.comments[0].Pos() < pos) {
		for _, comment := range w.comments[0].List {
			fmt.Fprintln(w, indent+comment.Text)
		}
		// 独立注释与后面的声明之间保留空行，防止它变成文档注释。
		if w.comments[0] != doc && pos != token.NoPos {
			w.WriteByte('\n')
		}
		w.comments = w.comments[1:]
	}
}

// endLine 保留行尾注释，避免再次作为下一条声明的文档输出。
func (w *formatter) endLine(comment *ast.CommentGroup) {
	if len(w.comments) > 0 && w.comments[0] == comment {
		for _, c := range comment.List {
			fmt.Fprint(w, " ", c.Text)
		}
		w.comments = w.comments[1:]
	}
	w.WriteByte('\n')
}

// prefix 保留注解顺序和原始字符串字面量。
func (w *formatter) prefix(pos token.Pos, doc *ast.CommentGroup, tags []*ast.Tag, indent string) {
	for _, tag := range tags {
		w.commentsBefore(tag.Pos(), indent, doc)
		fmt.Fprintf(w, "%s[%s:", indent, tag.Name)
		for i, kv := range tag.KV {
			if i != 0 {
				w.WriteString("; ")
			}
			fmt.Fprintf(w, "%s=", kv.Name)
			for j, value := range kv.Values {
				if j != 0 {
					w.WriteString(", ")
				}
				w.WriteString(value.Value)
			}
		}
		w.WriteString("]\n")
	}
	w.commentsBefore(pos, indent, doc)
	w.WriteString(indent)
}

// declaration 输出数据、枚举和服务，保留各自的编号。
func (w *formatter) declaration(spec *ast.TypeSpec) {
	const indent = "    "
	switch typ := spec.Type.(type) {
	case *ast.DataType:
		w.prefix(typ.Pos(), typ.Doc, typ.Tags, "")
		fmt.Fprintf(w, "data %s", typ.Name)
		w.extends(typ.Extends)
		for _, field := range typ.Fields.List {
			w.prefix(field.Pos(), field.Doc, field.Tags, indent)
			fmt.Fprintf(w, "%s %s = %s", typeName(field.Type), field.Name, field.Id.Value)
			if field.Tag != nil {
				fmt.Fprint(w, " ", field.Tag.Value)
			}
			w.endLine(field.Comment)
		}
		w.commentsBefore(typ.Fields.Closing, indent, nil)
	case *ast.ServerType:
		w.prefix(typ.Pos(), typ.Doc, typ.Tags, "")
		fmt.Fprintf(w, "server %s", typ.Name)
		w.extends(typ.Extends)
		for _, method := range typ.Methods {
			w.prefix(method.Pos(), method.Doc, method.Tags, indent)
			fmt.Fprintf(w, "%s %s(%s %s) = %s", typeName(method.Result), method.Name, typeName(method.Param), method.ParamName, method.Id.Value)
			w.endLine(method.Comment)
		}
		w.commentsBefore(typ.Closing, indent, nil)
	case *ast.EnumType:
		w.prefix(typ.Name.Pos(), typ.Doc, typ.Tags, "")
		fmt.Fprintf(w, "enum %s {\n", typ.Name)
		for _, item := range typ.Items {
			w.prefix(item.Pos(), item.Doc, item.Tags, indent)
			fmt.Fprintf(w, "%s = %s", item.Name, item.Id.Value)
			w.endLine(item.Comment)
		}
		w.commentsBefore(typ.Closing, indent, nil)
	}
	w.WriteByte('}')
	w.endLine(spec.Comment)
}

// extends 输出继承项及编号，开始声明体。
func (w *formatter) extends(extends []*ast.Extends) {
	for i, parent := range extends {
		if i == 0 {
			w.WriteByte(':')
		} else {
			w.WriteString(", ")
		}
		fmt.Fprintf(w, "%s = %s", parent.Name, parent.Id.Value)
	}
	w.WriteString(" {\n")
}

// typeName 分别保留元素与容器的可空标记。
func typeName(expr ast.Expr) string {
	if id, ok := expr.(*ast.Ident); ok {
		return id.Name
	}
	typ := expr.(ast.Type)
	name := typeName(typ.Type())
	switch t := typ.(type) {
	case *ast.ArrayType:
		name += "[]"
	case *ast.MapType:
		name += "<" + typeName(t.Key) + ">"
	}
	if typ.IsEmpty() {
		name += "?"
	}
	return name
}
