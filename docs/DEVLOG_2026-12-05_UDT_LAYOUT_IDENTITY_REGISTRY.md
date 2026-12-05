# 2026-12-05 开发增量：UDT 布局自动身份注入与身份索引

## 本轮目标

上一轮增加的 `VBAUDTLayout.TypeIdentity` 仍需要调用方手工填写。本轮把已有的模块/项目声明身份体系接入 ABI 布局解析、注册和文件编解码路径。

## 实现

- `BuildVBAUDTLayout(moduleName, typeName, profile)` 从目标模块的 `udtIdentities` 自动写入根布局身份。
- 递归解析嵌套 UDT 时，每一级嵌套布局也写入其所属声明身份。
- `RegisterVBAUDTLayout` 对身份感知布局校验该身份确实属于当前上下文中已注册的同名声明。
- 布局注册表对带身份的布局使用 `identity:<declaration identity>` 索引；不再因两个模块有同名 Private UDT 而覆盖。
- 增加统一的布局查询入口，按运行时 UDT 值的名称和声明身份精确匹配。
- Random 文件 `Get`、`Put` 的 UDT、UDT 数组和动态 UDT 数组路径统一按声明身份查询布局。
- 没有声明身份的旧式 host 手工布局仍可通过名称索引，保留兼容路径；身份明确的值不会回退到另一个同名声明的布局。

## 回归测试

- 验证根布局和嵌套布局均自动携带所属模块身份。
- 两个模块各自声明同名 Private UDT 时，可以同时注册不同布局。
- 按各自运行时身份查找时命中各自布局。
- 未注册的第三种身份不能命中任何同名布局。
- 更新尾部 ABI padding 测试，断言注册表使用身份索引。

## 提交

- `23a0a5c` — resolver 自动注入声明身份。
- `9e1bf7e` — 注册表按声明身份保存布局。
- `5babad6` — Get 按身份查找布局。
- `bb32be6` — 增加自动身份和同名私有类型测试。
- `0a02b07` — Put/动态数组 Put 按身份查找布局。
- `e5f33a4` — 更新注册表索引断言。

## 验收状态

尚未在真实 Go 1.23 Runner 上执行测试。必须执行 `gofmt`、UDT 布局与 Get/Put 目标测试、`go test ./...` 和 `go vet ./...` 后才能确认。GitHub Actions 近期出现 runner 未分配的情况，不能将该状态视为测试通过。
