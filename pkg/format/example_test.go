package format

import (
	"bytes"
	"fmt"
	"hbuf/pkg/parser"
	"hbuf/pkg/token"
	"os"
	"testing"
)

func ExampleNode() {
	const src = `package go="example"
import "public.hbuf"
enum Status{
Enabled=1
}
[export:]
data User:Base=1,Audit=2{
  // 姓名
  [lang:zhCn="姓名";en="Name"]
  [export:filter="all","short"]
  string? name=1
  string?[]? aliases=2
  Status?<string>? states=3
}
server UserServer:BaseServer=1{
[tag:auth="manageApi"]
User GetUser(GetUserReq req)=5
}
`
	file, err := parser.ParseFile(token.NewFileSet(), "user.hbuf", src, parser.ParseComments)
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := Node(os.Stdout, file); err != nil {
		fmt.Println(err)
	}

	// Output:
	// package go = "example"
	//
	// import "public.hbuf"
	//
	// enum Status {
	//     Enabled = 1
	// }
	//
	// [export:]
	// data User:Base = 1, Audit = 2 {
	//     // 姓名
	//     [lang:zhCn="姓名"; en="Name"]
	//     [export:filter="all", "short"]
	//     string? name = 1
	//     string?[]? aliases = 2
	//     Status?<string>? states = 3
	// }
	//
	// server UserServer:BaseServer = 1 {
	//     [tag:auth="manageApi"]
	//     User GetUser(GetUserReq req) = 5
	// }
}

// TestNodeRoundTrip 检查多语言包、可空类型和字段标签在重复格式化后保持不变。
func TestNodeRoundTrip(t *testing.T) {
	const src = `package ts = "client"
package go = "server"

// 独立注释

[export:]
data Page {
    // 预留字段

    // 列表
    int64?[]? ids = 1 ` + "`json:\"ids\"`" + ` // 编号
}
`
	input := src
	for i := 0; i < 2; i++ {
		f, err := parser.ParseFile(token.NewFileSet(), "page.hbuf", input, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		var dst bytes.Buffer
		if err := Node(&dst, f); err != nil {
			t.Fatal(err)
		}
		if got := dst.String(); got != src {
			t.Fatalf("格式化结果不符\n%s", got)
		}
		input = dst.String()
	}
}
