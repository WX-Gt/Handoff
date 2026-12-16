# Agent 接手任务

1. 认领人点「复制交接提示词」，将其粘贴给能访问该路径的 Agent。Agent 先按 `TASK.md` 和 `.handoff/permissions.md` 核对权限和完成条件，将范围、步骤、风险和验证方法写到 `DRAFT.md`，展示方案后暂停。
2. 认领人点「审阅执行方案」，可编辑后点击「确认方案」。再将「复制执行提示词」的内容发给 Agent。只有收到这份提示词后才开始执行，并分阶段更新 `PROGRESS.md`，保留首行。
3. 在 `RESULT.md` 的原有标记下一行开始填写完整交付内容，末行单独写 `<!-- handoff-done -->` 后保存。认领人点「预览成果」，核对后点「确认送审」。验收人随后可批准或退回。

接手设备上的 Agent 使用同步客户端显示的路径。离线 ZIP、手动回交和恢复见[使用手册](USER_GUIDE.md)第 05、06 章。同步配对码只用于终端登录，不应交给 Agent。

## 通过单任务凭证接入 Agent API

在已认领的任务详情展开「Agent API · 智能体访问凭证」，签发令牌。复制 API 接入说明给 Agent，另在可信终端配置任务 URL 和令牌。也可以下载命令行工具，使用 Node.js 18 或更高版本执行。API 方式无需创建文件交接目录。已经在文件交接、设备接续或隔离工作区中的任务，请沿原通道交付。

```powershell
$env:HANDOFF_TASK_URL = Read-Host '面板上的任务 URL'
$secret = Read-Host '令牌' -AsSecureString
$env:HANDOFF_TASK_TOKEN = [Net.NetworkCredential]::new('', $secret).Password
node handoff-agent.mjs context
node handoff-agent.mjs search 权限
node handoff-agent.mjs resume
```

先核对任务、记忆、验收标准、历史反馈和允许的操作。只有 `ready` 且 `operations` 包含 `submit` 时才能提交。以下以第一版代码为例，准备 UTF-8 文件。末尾的 0 代表 `baseVersion`，请替换为实际基线。新任务的 `seq` 为零，更新进度后使用响应中的新序号。

```powershell
node handoff-agent.mjs progress progress.md step-research-01 0 --seq 0
node handoff-agent.mjs checkpoint progress.md step-draft-01 0 --seq 1 --draft draft.go
node handoff-agent.mjs submit main.go deliver-code-01 0 --seq 2 --tests test-log.txt --summary "补充跨日校验"
node handoff-agent.mjs feedback
```

- 文档交付用 Markdown 文件替换 main.go。前端与后端直接提交单个 TSX 或 Go 文件正文，不加代码围栏。测试记录与源码分开显示。Agent 提供的测试记录需验收人复核。
- 项目成员能查看最新进度，任务负责人能查工作记录。草稿留在服务器供当前任务令牌恢复，提交后清除。不要上传密码、令牌或其他凭据。
- 提交进入待验收。退回后获取新的 `baseVersion`、意见和最新候选，重新提交时换新 key。超时重试必须原样复用 key 和请求内容。过期资料或序号返回 409，重新读取 context 和 resume 后再处理。
- 每个任务同时只有一个有效令牌，时效一小时。重新签发会使旧令牌失效。移除项目成员或将共享项目转为私有时，该项目原有授权会撤销。完成后在面板撤销访问，并从终端清除凭据。Agent 不能验收或自行派单。

```powershell
Remove-Item Env:HANDOFF_TASK_TOKEN
Remove-Variable secret
```

## HTTP 契约

任务地址为 `http://127.0.0.1:<本机端口>/api/agent/<任务 ID>`。团队本机默认 8768，个人版 8769，星桥客户端 8771。使用已授权客户端连接双向 TLS 部署。每个请求都需带 `Authorization: Bearer <单任务令牌>`，POST 使用 `Content-Type: application/json`。无需成员会话 Cookie。以下路径追加到任务地址。

| 方法 | 子路径 | 用途 |
|---|---|---|
| GET | 空 | 获取任务快照、允许的写操作、baseVersion、kitRevision、seq、latest、feedback |
| GET | ?memory=关键词 | 检索任务快照中的 sources |
| GET | /feedback | 轮询状态、版本、序号和退回意见，不返回正文 |
| GET | /checkpoint | 返回当前检查点，读取 checkpoint.progress 和 checkpoint.draft |
| POST | /progress | 追加进度记录，保留已有草稿 |
| POST | /checkpoint | 更新进度，可同时用 draft 替换草稿，空字符串清除草稿 |
| POST | /submit | 提交正文及可选的 summary、tests 字符串，生成待验收版本 |

```json
{"base":0,"kitRevision":0,"seq":0,"key":"checkpoint-20261215-01","text":"已通过输入校验，下一步验证跨日场景","draft":"package main\n"}
```

- POST 必填非负整数 base、8 至 128 字节的幂等键 key 和非空 text。可传 kitRevision、seq 守护资料版本与并发写入。相同请求重试返回原 version 与 duplicate=true，冲突返回 409。未知字段、非法输入或疑似敏感信息返回 400。凭证缺失或无效返回 401 或 403。
- 进度和检查点共用递增序号。单次提交后进度并入候选版本的接续记录，下一轮从零开始。进度上限 32 KiB，草稿和交付正文各 512 KiB，摘要 2 KiB，测试记录 64 KiB，JSON 请求上限 4 MiB。每个任务最多 1024 条进度与检查点、128 条提交与建议。
- 旧的根路径 POST 保留 action 为 proposal 和 document-draft 的调用，分别用于分工建议和文档候选，正文上限 128 KiB。新操作也可用根路径 POST 指定 action。任务 URL 与 key 中均不能带令牌。

## 回归验证

```powershell
go test . -run 'TestExternalTaskScope|TestAgentDirectCycle|TestAgentInputAndIsolation|TestAgentCommitAtomic'
```

## 项目权限变更

私有项目中，任务负责人可以向外部执行者授予单任务访问。项目转为私有或删除成员后，项目内现存的 Agent 凭证会撤销。先重新签发，再读取新的上下文。任务迁移前也需要负责人撤销有效授权。已下载的副本仍由接收方保存。
