package golang

import (
	"hbuf/pkg/ast"
	"hbuf/pkg/build"
	"sort"
	"strconv"
)

// langLabels 按语言和字段名或枚举项名保存展示文案。
type langLabels map[string]map[string]string

// add 取 lang 的第一条文案，按原始字面量解析转义和反引号。
func (labels langLabels) add(name string, tags []*ast.Tag) {
	tag, ok := build.GetTag(tags, "lang")
	if !ok {
		return
	}
	for _, item := range tag.KV {
		if len(item.Values) == 0 {
			continue
		}
		text, err := strconv.Unquote(item.Values[0].Value)
		if err != nil || text == "" {
			continue
		}
		locale := build.StringToFirstLower(item.Name.Name)
		if labels[locale] == nil {
			labels[locale] = make(map[string]string)
		}
		labels[locale][name] = text
	}
}

// locales 固定语言分支的生成顺序。
func (labels langLabels) locales() []string {
	keys := build.GetMapKeys(labels)
	sort.Strings(keys)
	return keys
}
