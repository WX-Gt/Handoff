# Handoff 记忆交接测试

## 工作台项目经验与 memU

工作台由 Go 和 SQLite 管理确认、停用、来源版本、项目范围和任务快照。memU 是经验排序的可选辅助索引，独立于下面的 `HANDOFF_MEMORY=mem0` 适配器。工作台不扫描 Codex 或 Claude Code 的私人会话，不安装定时任务或修改宿主指令。

已验证 [memU 源码版本 a2a264b](https://github.com/NevaMind-AI/memU/tree/a2a264b3291392fc33456b4815a099a97057beef)，其 Python 包为 3.0.0-beta.0。默认部署无需此扩展。如需启用，从仓库根目录执行以下命令，需要 Git 和 uv。已有目录不要重复克隆。

```powershell
git clone https://github.com/NevaMind-AI/memU.git .tools/memU
git -C .tools/memU checkout --detach a2a264b3291392fc33456b4815a099a97057beef
uv sync --directory .tools/memU --frozen --no-dev --no-default-groups --python 3.12 --cache-dir ../memu-cache
npm.cmd run build:team
npm.cmd run solo
```

| 设置 | 行为 |
| --- | --- |
| 默认或 `HANDOFF_MEMU=offline` | 找到 `.tools/memU/.venv/Scripts/python.exe` 并有可用经验时，首次召回启动常驻进程。离线词项向量按英文词与中文双字组合计算，不使用云端模型。 |
| `HANDOFF_MEMU=off` | 仅按匹配词、标题、正文、任务要求、反馈和选定文件路径匹配项目经验。 |
| `HANDOFF_MEMU=semantic` | 显式启用 OpenAI 兼容 embeddings 服务，须通过安全渠道配置 `HANDOFF_EMBEDDING_KEY`。可设 `HANDOFF_EMBEDDING_URL` 和 `HANDOFF_EMBEDDING_MODEL`，默认使用 OpenAI 的 v1 接口和 text-embedding-3-small。启用前确认允许向服务发送已确认经验、标题、匹配词及任务查询文本，包括要求、反馈和非凭证文件路径。可能产生费用。 |

可用 `HANDOFF_MEMU_PYTHON` 指向另一个已装该版本 memU 的 Python 可执行文件。请从项目根目录启动，确保 `memu_bridge.py` 与解释器可用。修改设置后重启服务。

检索时通过私有标准输入输出调用 `MemoryService.commit_results` 和 `progressive_retrieve`。项目 ID 与任务类型分别映射到 `user_id` 和 `agent_id`。桥接层仅返回来源标识与分数，Go 再按当前有效版本和适用范围筛选。进程忙、不可用或超时会退回 Go 匹配。索引存放于工作区数据目录的 `experience-*.sqlite3`。停用经验会阻止新快照引用它，既有缓存与历史文件可能保留副本。

验证时可运行 `node offline-browser.mjs --files-only`。设置 `$env:HANDOFF_MEMU_TEST="1"` 后运行 `go test -count=1 ./...` 可同时验证真实 memU 的离线读写和本机模拟 embeddings 接口。测试不会使用真实模型计费。

## 独立回放与 Mem0

个人与团队工作台请先读 [使用手册](USER_GUIDE.md) 第 04、06、09 章。负责人可在已认领的任务里刷新资料。刷新前需撤销仍有效的单任务凭证，刷新后资料发生变化时需重新导出离线包。下文的双角色示例针对独立适配器实验。

Go 控制任务与验收，Node.js 24.9+ 加载可选 SDK。无需 Python。在项目目录运行。默认使用本地资料回放，不访问云端。新生成的每版文档会保存当时两个角色的记忆快照。旧版本没有快照。

## 独立验证 DeepSeek Harness 与 Mem0 Platform

```powershell
$env:HANDOFF_AGENT = 'dsh'
$env:DEEPSEEK_API_KEY = '<DeepSeek 密钥>'
$env:HANDOFF_MEMORY = 'mem0'
$env:MEM0_API_KEY = '<Mem0 密钥>'
$env:HANDOFF_MEMORY_SCOPE = 'handoff-demo-project-a'
$env:HANDOFF_PORT = '8766'
$env:HANDOFF_DATA = 'data-memory'
go run .
```

以上为隔离的适配器实验，使用单独的端口和数据目录。团队工作台的启动方式见 [README](README.md)。DSH 使用官方 sdk profile，可用 HANDOFF_DSH_PATCH 指向自己的 Cordis patch 以加载测试插件，HANDOFF_DSH_MODEL 可指定模型。只加载信任的插件。项目通过 SDK 将记忆作为任务输入发给每个独立的 Harness 会话，没有修改 Harness 源码。HANDOFF_MEMORY_SCOPE 是由服务端设置的共享项目命名空间，映射到 Mem0 的 user_id，属于本地单租户约定，不能当成认证。

## 实验

1. 在测试项目内创建任务 A，用一条容易辨认的临时业务规则作为验收标准。运行后确认交付文档确实包含这条规则。
2. 批准 A 后，点击「将获批正文提交到 Mem0」。这一步会将标题、正文、任务 ID 和获批版本发送给所配置的 Mem0 服务。显示已提交不代表已完成索引。
3. 新建相关任务 B，避免在提示中复述规则。Mem0 按 B 的任务、验收标准、反馈和角色检索。检查版本内「本版记忆交接」是否出现 A 的规则，并检查研发输出是否实际采用它。一次检索最多四条；检索相关性取决于 Mem0。
4. 切换到新的空项目范围后重启，再生成一次进行负对照。范围外条目不会被注入。回放只检查路由，不能证明模型理解。
5. 提交失败时先核对 Mem0 端是否收到，再重试，避免网络中断造成重复保存。

独立回放实验未设置 HANDOFF_MEMORY 时，默认项目用内置关键词和角色匹配三份本地示例资料。个人与团队工作台另外保存已确认的项目经验，不依赖 Mem0。腾讯后端尚未实现。切换记忆提供方无需更换执行器。查验命令：

```powershell
'{"op":"probe"}' | node bridge.mjs
node memory-smoke.mjs
npm test
```

probe 验证真实 Harness 启动及 SDK 握手，不调用付费模型；memory-smoke 对本地模拟端点运行官方 Mem0 SDK，不会写入云端。


## 工作台多项目范围

默认项目继续使用 HANDOFF_MEMORY_SCOPE。新项目的读写范围为 `HANDOFF_MEMORY_SCOPE:project:项目ID`，检索后再次核对范围。本机项目规划摘要加入交接依据，刷新时重新读取。云端范围不能代替团队权限。可通过 `node memory-smoke.mjs` 在本地模拟端点验证默认和新项目的作用范围。

## 召回回归

从项目根目录运行 `go test -run 'Test(RecallCases|RecallPrecision|ApprovedRecall)$' -count=1 .`。设置 `HANDOFF_MEMU_TEST=1` 会在相同标注集上再走一遍本地 memU。内置场景说明不参与检索，用户自定义要求和约束参与检索。英文匹配词检查词边界，避免 Go 命中 Django。相同经验正文只保留排名最高的一条。详见[架构说明](.handoff/architecture.md)。
