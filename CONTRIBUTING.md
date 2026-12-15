# 参与 Handoff

欢迎提交能复现的问题、部署反馈和小范围改进。修改前请阅读[项目约定](.handoff/rules.md)和[架构说明](.handoff/architecture.md)。涉及访问控制、越权或凭证泄露的问题请按[安全说明](SECURITY.md)私下报告。

## 开发环境

当前主要验证环境为 Windows x64、Node.js 24、Go 1.24 及以上和 Microsoft Edge。Linux 支持构建服务端。Windows 端如无法运行 npm，可改用 `npm.cmd`。在根目录执行以下命令。

```sh
npm ci
npm run build:team
go test ./...
go vet ./...
```

工作台前端的入口是 `team-entry.tsx`。Go 嵌入 `public/` 和使用手册，前端改动需重新构建并重启。旧版 `npm run build` 构建的是另一个入口。

- 修改任务状态、权限或记忆匹配时，补上相应的 Go 测试。优先覆盖旧版本、跨项目和重复提交。
- 修改交互时，在装有 Edge 的 Windows 设备执行 `npm run test:handoff`。只验证文件交接时可先构建工作台，再运行 `node offline-browser.mjs --files-only`。
- 端到端测试使用临时目录。请勿将测试脚本指向真实团队或复用真实账号。浏览器复制测试会使用系统剪贴板，请在隔离桌面执行。
- 可选模型与检索服务的测试需要单独配置。不要把真实提示词、凭据或工作区写入测试夹具。

## 提交改动

每个拉取请求尽量只解决一个问题。说明复现步骤、预期结果、实际验证命令，以及有无配置、数据格式或升级步骤变化。界面截图只使用虚构数据。

提交前检查 `git diff --cached --check` 和 `git diff --cached --name-only`。不要包含安装目录、运行数据、下载的开发工具或生成的 JavaScript。项目代码使用 [Apache-2.0](LICENSE)。
