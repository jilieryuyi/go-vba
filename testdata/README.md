# 测试样例目录约定

本目录存放可重复使用的 VBA 源码样例。测试驱动代码位于 Go 测试包或 `tests/` 下；样例应尽可能短小，并且每个样例聚焦一个明确行为。

## 目录规划

- `lexer/`：Token 序列和源码位置样例
- `parser/`：语法结构和诊断样例
- `semantic/`：名称解析、作用域和模块选项样例
- `runtime/`：值、转换、数组、过程和对象语义样例
- `compatibility/`：有参考环境证据的对照用例
- `regression/`：缺陷修复后的最小复现样例

## 用例 ID

采用稳定且可读的 ID，例如 `LEX-IDENT-001`、`PARSE-EXPR-001`、`RT-BYREF-001`。ID 一经发布不因文件移动而改变。

## 用例说明模板

每个需要记录行为依据的用例，使用以下字段：

```yaml
id: PARSE-EXPR-001
title: arithmetic precedence
category: parser
status: planned
vba_baseline: pending
source: |
  Sub Main()
      Debug.Print 1 + 2 * 3
  End Sub
expected:
  kind: ast
  summary: multiplication binds more tightly than addition
reference:
  product: Microsoft VBA
  version: pending
  platform: pending
  evidence: pending
notes: []
```

## 状态说明

- `planned`：已规划，尚未实现测试。
- `implemented-unverified`：测试代码已建立，但参考行为尚未核验。
- `verified`：预期结果已在记录的参考环境中确认。
- `known-difference`：GoVBA 与参考环境存在已知差异。

不得将猜测的预期结果标为 `verified`。参考环境不可用时，应明确记录证据缺口。
