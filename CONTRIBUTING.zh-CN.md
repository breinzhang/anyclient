# 参与贡献

感谢你的关注。本文说明一个改动要怎样做才能被合并。架构与约定的更多细节见
[docs/DEVELOPMENT.md](docs/DEVELOPMENT.md)。

[English](CONTRIBUTING.md) | 简体中文

## 开始之前

- 修 Bug 请先[提一个 issue](../../issues/new/choose)（如果还没有的话），先对齐方案再写代码。
- 较大的改动先在 issue 或草稿 PR 里说明思路。
- 安全问题请按 [SECURITY.md](SECURITY.md) 处理，不要公开提 issue。

## 开发环境

需要 Go 1.26 及以上、Node.js 22 及以上、Wails v3 CLI 和 Task，见 README 的[开发](README.zh-CN.md#开发)一节。
CI 跑的检查如下：

```sh
go test -race ./internal/...
golangci-lint run ./internal/...
cd frontend && npm run build
```

## 约定

- **绑定。** 修改 `internal/` 下的 Go 服务后，执行 `wails3 task common:generate:bindings`，并把
  `frontend/bindings` 下的生成结果一起提交。前端只通过这些生成的函数调用 Go。
- **连接状态。** 每个服务的「使用中」连接保存在 `frontend/src/lib/state.ts`，视图 watch 它，不自己另存一份。
- **未选择连接。** 服务方法的第一个参数是连接名。连接名为空表示尚未选择连接：后端返回错误，视图展示空态，
  而不是弹报错框。
- **错误。** Go 侧用 `fmt.Errorf("...: %w", err)` 包上上下文。
- **界面。** `<script setup>` 配合 Naive UI。列表要有加载态和空态，危险操作要二次确认。让布局和字段名自己把
  事情说清楚，规则类信息放进校验失败的报错消息，而不是常驻的灰字说明。
- **测试。** 修 Bug 或在 `internal/` 下新增逻辑时补上测试。集成测试使用 4566 端口的 LocalStack，
  没有运行时会自动跳过。
- **变更记录。** 用户能察觉的改动，在 [CHANGELOG.md](CHANGELOG.md) 的 `Unreleased` 下加一行。
  `npm run release:version -- <版本号>` 会把这一节变成该版本的发布说明。

## Pull Request

1. Fork 仓库，从 `main` 拉出分支。
2. 一个 PR 只做一件事。
3. 填写 PR 模板，CI 需要通过。

依据 [Apache License 2.0](LICENSE)，有意提交的贡献都按该许可证授权，不需要另外签署协议。

## 行为准则

参与本项目请遵守[行为准则](CODE_OF_CONDUCT.md)。
