// Copyright 2012 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package scanner

import (
	"fmt"
	"hbuf/pkg/token"
)

func ExampleScanner_Scan() {
	src := []byte(`package go = "example"
// 用户信息
data User {
    string? name = 1
}
`)
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s Scanner
	s.Init(file, src, nil, ScanComments)

	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		fmt.Printf("%s %s %q\n", fset.Position(pos), tok, lit)
	}

	// Output:
	// 1:1 package "package"
	// 1:9 IDENT "go"
	// 1:12 = ""
	// 1:14 STRING "\"example\""
	// 1:23 ; "\n"
	// 2:1 COMMENT "// 用户信息"
	// 3:1 data "data"
	// 3:6 IDENT "User"
	// 3:11 { ""
	// 4:5 IDENT "string"
	// 4:11 ? ""
	// 4:13 IDENT "name"
	// 4:18 = ""
	// 4:20 INT "1"
	// 4:21 ; "\n"
	// 5:1 } ""
	// 5:2 ; "\n"
}
