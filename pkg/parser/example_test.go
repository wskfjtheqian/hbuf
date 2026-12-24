// Copyright 2012 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package parser_test

import (
	"fmt"
	"hbuf/pkg/parser"
	"hbuf/pkg/token"
)

func ExampleParseFile() {
	const src = `package go = "example"
import "public.hbuf"

// 用户信息
[db:name="users"; get="self"]
data User {
    int64? id = 1
}
`
	f, err := parser.ParseFile(token.NewFileSet(), "user.hbuf", src, parser.AllErrors|parser.ParseComments)
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println("package go =", f.Packages["go"].Value.Value)
	for _, imp := range f.Imports {
		fmt.Println("import", imp.Path.Value)
	}
	for _, comment := range f.Comments {
		fmt.Print(comment.Text())
	}
	fmt.Println(f.Scope.Lookup("User").Name)

	// Output:
	// package go = "example"
	// import "public.hbuf"
	// 用户信息
	// User
}
