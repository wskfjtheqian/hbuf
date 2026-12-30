# HBUF 语言说明

### 功能表说明

#### 一、包名

package 语言 = "包名"

|   语言   | 说明  |
|:------:|:---:|
|  Dart  | 不支持 |
| Golang | 支持  |
|  Java  | 支持  |

```hbuf
package go = "admin"
package java = "com.hbuf.admon"
```

#### 二、引入

import "文件名.hbuf"

```hbuf
import "public.hbuf"
```

#### 三、枚举

enum 枚举名 {  
&nbsp; &nbsp; 字段名 = ID  
}

```hbuf
enum Status {
    player = 0

    stop = 1
}
```

#### 四、数据

data 数据名:父数据 = ID {  
&nbsp; &nbsp; int32 字段名 = ID  
}

```hbuf
data Base = 0 {
    int64 id = 0

    string name = 1

    int32 age = 2
}

data Class = 1 {
    string? class_name = 0

    int32? class_no = 1
}

data Student:Base, Class = 2 {
    int32 no = 0
}
```

#### 五、服务

data 服务名:父服务 = ID {  
&nbsp; &nbsp; 返回数据 函数名（请求数据 参数名）= ID  
&nbsp; &nbsp; 方法名（请求数据 参数名）= ID  
}

```hbuf
data GetBaseResp = 0 {
    Base info = 0
}

data GetBaseReq = 1 {
    int64 id = 0
}

server BaseServer = 0 {
    GetBaseResp GetBase(GetBaseReq req) = 0
}

data GetClassResp = 2 {
    Class info = 0
}

data GetClassReq = 3 {
    int64 id = 0
}

data MessageReq = 4 {
    int64 id = 0
    
    string message = 1
}

server StudentServer:BaseServer = 0 {
    GetClassResp GetClass(GetClassReq req) = 0
    
    SendMessage(MessageReq req) = 1
}

```

#### 六、注解


marshal  序列化注解
out  出参注解
in  入参注解

##### 跨字段校验（Go、TypeScript）

在 `format:val` 中用 `$字段名` 引用同一结构或父结构中的其他字段。下面的规则要求下限为正数且不超过上限。

```hbuf
enum RangeError {
    [format:val="> 0", "<= $max_code"]
    invalidRange = 1
}

[verify:]
[ui:form="true"]
data Limits {
    [ui:form="text"]
    [verify:format="RangeError.invalidRange"]
    int32 min_code = 1

    [ui:form="text"]
    int32 max_code = 2
}
```

两端的基础类型必须相同，可空标记可以不同。数值、字符串和日期支持 `==`、`!=`、`>`、`>=`、`<`、`<=`，布尔值仅支持 `==` 和 `!=`。引用字段为 `null` 时跳过该项比较。不能引用自身，也不能在 `len` 中引用字段。正则表达式中的 `$` 保留原义。

未传变更字段或列表为空时执行全量校验。部分更新使用 IDL 原始字段名，只有两端都在列表中时才比较。只提交 `min_code` 时仍校验 `> 0`。

- Go 调用 `req.Verify(ctx, "min_code", "max_code")`。
- TypeScript 调用 `verifyLimits_MinCode(locale, model.minCode, model, fields)` 创建校验器，`fields` 可省略。生成的 Element Plus 表单会在 `maxCode` 变化时重新校验已填写的 `minCode`。
