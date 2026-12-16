# 部署 Handoff

[返回首页](../README.md) · [使用手册](../USER_GUIDE.md) · [安全边界](../SECURITY.md)

**只有一台电脑时，请先用[单机启动命令](../README.md#快速开始)。** 下文以一台 Ubuntu x86-64 协调机和两台 Windows x64 设备为例，适用于可信私有网络的演示环境。把示例地址 `10.20.0.10` 换成协调机实际的私网 IPv4。不要把数据库、用户目录或证书放进源码目录。

```text
Windows 负责人 ─ WebView2 ─ 127.0.0.1:8771 ─┐
                                          ├─ 双向 TLS ─ 协调机 10.20.0.10:18771 ─ SQLite
Windows 成员   ─ WebView2 ─ 127.0.0.1:8771 ─┘
```

工作区选择、交接文件和本机 Agent 在成员设备上。协调机保存项目数据、任务进度、候选版本和交付物。浏览器不能直接替代带设备证书的本机代理。`HANDOFF_SYNC_ADDR` 和 Runner 是独立的可选服务，以下流程无需启用。

## 1. 在 Ubuntu 构建协调服务

准备 Git、Go 1.24+、Node.js 24.9+、npm、OpenSSL 和 systemd。命令使用 Bash，在有 sudo 权限的普通用户下运行。Windows 和 Linux 需使用同一版源码。

```bash
git clone https://github.com/WX-Gt/Handoff.git
cd Handoff
git rev-parse HEAD
npm ci
npm run build:team
test -s public/team.js
go build -trimpath -o handoff .
```

构建时会嵌入前端、使用手册和命令行工具。示例使用本地记忆和文件交接，服务端运行时无需另装 Node.js。使用 Mem0 需要另外部署 Node.js、`bridge.mjs` 和对应依赖，参见[记忆配置](../MEMORY.md)。

## 2. 准备三套证书

已有内部 CA 时，服务端证书需要包含协调机 IP 的 SAN 并支持服务端认证。每台 Windows 设备独立签发客户端认证证书。文件名按下表准备。

小规模演示可在 Ubuntu 上运行以下命令。输出目录必须尚不存在。请使用私有位置，脚本会在退出时删除临时签发私钥。

```bash
export LAB="$HOME/handoff-lab-certs"
bash deploy/issue-demo-certs.sh 10.20.0.10 "$LAB"
```

| 目录 | 内容 | 分发位置 |
| --- | --- | --- |
| `server/` | `ca.pem`、`server.pem`、`server.key` | 仅协调机 |
| `lead/` | `ca.pem`、`client.pem`、`client.key` | 仅负责人设备 |
| `member/` | 另一套同名文件 | 仅成员设备 |

脚本校验证书用途并打印到期时间。演示设备证书有效期 89 天。请通过受控渠道逐台传送各自的文件，不分发整个目录。演示 CA 不保留续签密钥。设备遗失、地址变更或证书即将过期时，使用新目录重新签发并更换整套材料。

## 3. 安装 Linux 服务

以下命令用于全新安装。已有实例请先按第 6 节备份，避免覆盖配置和证书。使用专用系统账号，静态文件和可写数据分开保存。

```bash
sudo useradd --system --user-group --home-dir /var/lib/handoff --shell /usr/sbin/nologin handoff
sudo install -d -m 755 /opt/handoff
sudo install -d -m 700 -o handoff -g handoff /var/lib/handoff
sudo install -d -m 750 -g handoff /etc/handoff /etc/handoff/tls
sudo install -m 755 handoff /opt/handoff/handoff
sudo install -m 640 -g handoff "$LAB"/server/{ca.pem,server.pem,server.key} /etc/handoff/tls/
sudo install -m 600 deploy/server.env.example /etc/handoff/server.env
sudoedit /etc/handoff/server.env
```

核对[配置模板](server.env.example)中的 `HANDOFF_TEAM_IP` 与证书 IP 一致。只允许已授权设备访问 TCP 18771。保持 `HANDOFF_TEAM=1` 和 `HANDOFF_REVIEW_BY_CREATOR=1`，后者也是 Windows 注册脚本的实例检查条件。无需设置 `HANDOFF_MODE=solo`。

```bash
sudo install -m 644 deploy/handoff.service /etc/systemd/system/handoff.service
sudo systemctl daemon-reload
sudo systemctl enable --now handoff.service
sudo systemctl is-active handoff.service
sudo journalctl -u handoff.service -n 30 --no-pager
```

预期状态为 `active`。确认任务库在 `/var/lib/handoff/data` 下创建。获批的共享项目 Markdown 文档写到 `/var/lib/handoff/published`。私有项目不会写到这一共享位置。服务单元仅开放 `/var/lib/handoff` 作为持久化写入位置，变更目录时需同步调整权限和 [systemd 单元](handoff.service)。

## 4. 在 Windows 构建客户端

准备 Git、Go 1.24+、Windows PowerShell、.NET Framework 4.8、WebView2 Runtime。构建脚本首次运行会从 NuGet 下载固定版本的 SDK 并校验 SHA-256。下列命令仅需在构建机运行一次。

```powershell
git clone https://github.com/WX-Gt/Handoff.git
Set-Location Handoff
git rev-parse HEAD
.\deploy\lab\Build-Desktop.ps1
go build -trimpath -o .tools/desktop/general/handoff-client.exe ./cmd/handoff-client
Get-ChildItem .tools\desktop\general
```

将 `.tools\desktop\general` 下的全部文件复制到每台设备自己的 `%LOCALAPPDATA%\Handoff\Client`。保留 SDK 的许可及声明文件。分发前确认目录里没有账号、证书、日志或构建机自己的 `server.local.txt`。随后各自放入第 2 节的三个设备文件，确保与 `handoff-client.exe` 同级。

在每台设备上用**将来使用客户端的 Windows 用户**执行以下命令。先注册负责人，再注册成员，第二台设备将名字替换为不同的成员名。

```powershell
Set-Location "$env:LOCALAPPDATA\Handoff\Client"
Set-Content -LiteralPath .\server.local.txt -Encoding ascii -Value 'https://10.20.0.10:18771'
.\Connect.ps1 -Enroll '项目负责人'
.\Shortcut.ps1
.\Workspace.Desktop.exe
```

- 地址不要带末尾斜线。若设置了 `HANDOFF_CLUSTER_URL`，会优先使用它。
- 首次注册自动生成密码，保存在该 Windows 用户保护的 `account.xml` 中。切勿复制已注册设备的安装目录。已有账号不要重复执行注册。
- 桌面窗口与后台 `handoff-client.exe` 是两个进程。正常使用时保留代理运行。模型 CLI 仅在需要本机模型功能时安装并登录。
- 第一个注册的账号负责默认项目。团队版可新建私有项目并邀请指定成员。

## 5. 验证一次跨设备交付

1. 负责人发布一项文档任务。成员在另一台设备登录、找到该项目并认领。
2. 成员点「复制交接提示词」，确认路径位于自己的 `%APPDATA%\Handoff\Transfers\<批次目录>\work\TASK.md`，实际可读。首次接手后旧协调机目录停止接收该批次的变更。
3. 先将方案写入 `DRAFT.md` 并暂停。认领人审阅、确认方案后，再给 Agent 发送执行提示词。
4. 在同目录的 `PROGRESS.md` 保留首行，在下方补充进度并保存。检查点通常在数秒内同步。桌面端重启后重新打开任务以恢复同步。
5. 保留 `RESULT.md` 首行，第二行起写正文，末行单独写 `<!-- handoff-done -->`。检查任务仍处于交接中。由认领人点击「预览成果 → 确认送审」，此时发布人应看到待验收版本。由发布人点击通过后再检查共享文档写回目录。

默认文件交接不会自动把项目源码整目录上传。使用「复制本机目录说明」时，请独立确认 Agent 能访问该工作区，并核对任务授权。

## 6. 备份、更新和回滚

先让所有执行设备保存工作并确认检查点已到达。单独备份各设备上尚未回传的交接文件和项目源码。协调机数据库不包含这些未同步的内容。

```bash
sudo systemctl stop handoff.service
backup="/var/backups/handoff-$(date +%Y%m%d-%H%M%S)"
sudo install -d -m 700 "$backup"
sudo cp -a /var/lib/handoff "$backup/state"
sudo cp -a /etc/handoff "$backup/config"
sudo cp -a /opt/handoff/handoff "$backup/binary"
sudo cp -a /etc/systemd/system/handoff.service "$backup/unit"
```

备份含私钥、会话和任务数据，仅限授权管理员访问。更新时先构建并核对新版本，再替换 `/opt/handoff/handoff` 并运行 `sudo systemctl start handoff.service`。如修改了服务单元，先执行 `sudo systemctl daemon-reload`。

Windows 端先关闭旧窗口，确认没有运行中的任务，退出该安装目录对应的代理。保留 `account.xml`、设备证书和地址配置，替换应用文件，再重新打开客户端。**旧窗口仍可能运行旧的 JavaScript**，请重新复制提示词并验证本机路径。

恢复时先停机，保留故障现场和升级后的新增数据，将备份的程序、配置、服务单元与整个数据目录作为同一组恢复，保留原属主与权限。重载服务后用第 5 节复验。先在隔离环境演练，避免直接用旧数据库覆盖新增交付。

## 7. 常见问题

| 现象 | 优先检查 |
| --- | --- |
| 页面空白或 `team.js` 不存在 | 在 Go 构建前执行 `npm run build:team`，重新构建并替换服务 |
| 只有协调机能访问 | 确认团队模式、TLS 目录、实际私网 IP 和端口，单机模式只监听回环地址 |
| TLS 连接失败 | 确认证书链、证书有效期、IP SAN 和两端时钟，检查客户端目录下的 `client.log` |
| 注册或登录失败 | 查看本机 `login.txt`，确认用户名尚未注册、8771 未被其他实例占用、发布人验收已开启。注册失败也可能留下 `account.xml`，核对账号后再处理 |
| 提示词路径为空或是服务器路径 | 重新打开桌面端，确认本机代理与协调服务同时升级。不要手工把 Linux 路径替换成盘符 |
| 结果没有送审 | 先确认方案，待结果出现后由认领人预览并确认送审。若没有出现预览，检查客户端登录、当前批次、UTF-8 编码、首行回交标记和末行完成标记。不要并行编辑两个副本 |

## Windows 本机工作区

更新时需要同时部署包含新版界面的协调服务和每台 Windows 设备的 `handoff-client.exe`，重启代理后重新打开桌面窗口。Windows 单机版直接重新构建主程序。普通浏览器沿用网页目录授权。

代理在回环地址处理 `POST /api/local/workspace`。协调服务只接收项目访问校验请求。每次选择都由 Windows 系统文件夹选择器确认，页面不能提交任意绝对路径来要求扫描。每个 Windows 用户的关联记录保存在 `%LOCALAPPDATA%\Workspace\Folders`，按客户端工作目录、服务、成员和项目隔离，包含明文目录路径、目录标识和记录版本。请勿将此目录打包或同步。Git 信任记录独立管理。

## 主 Agent 规划

协调服务启动时自动创建 SQLite 表 `project_plans`，已有项目无需迁移文件即可继续使用。项目规划使用 `POST /api/planning`，仅项目负责人可用，复用项目权限、会话绑定、规划快照与任务看板。

Windows 团队代理另行处理 `POST /api/local/planning`。本机模式先向协调服务取得并核对规划依据，再在临时目录调用已登录的 Codex 或 Claude Code。CLI 可经系统路径或 `HANDOFF_CODEX_EXE`、`HANDOFF_CLAUDE_EXE` 指定。安装检测不代表账号已登录或额度充足。升级时需要同时更新 Windows 代理和嵌入界面的协调服务。外部 Agent 和本地模板无需安装 CLI。

Windows 下调用 Codex 执行任务或生成规划时，如果没有显式设置 `HTTPS_PROXY`、`HTTP_PROXY` 或 `ALL_PROXY`，Handoff 会在每次启动时读取当前用户已启用的 Windows 静态代理。仅将适用于 HTTPS 请求的本机回环 HTTP 代理传给 Codex 子进程，保留 `NO_PROXY`。配置了 PAC 地址、相关域名在例外列表中或代理需要凭据时，不自动填入。不会修改系统网络设置。若出现「Codex 请求超时」，请先核对本机代理是否运行，调整系统设置后可直接重试。手动更换代理环境变量后，需要让后台代理进程重新加载环境。

Windows 桌面端「设置 → 使用代理网络」按本机账号保存在 WebView 本地。该设置作用于通过 `/api/local/planning` 运行的本机 Codex 和 Claude Code。开启时依次检查 HTTPS_PROXY、ALL_PROXY、HTTP_PROXY 及 Windows 本机代理。关闭时为子进程移除代理环境变量并设置 NO_PROXY 为星号。规划入口的检测对标准服务域名执行匿名 HEAD，不跟随重定向。HTTP 401、405 仅作为网络可达信号，CLI 登录状态独立检查。检测不验证额度。每次生成前检查，结果限同一会话、项目、引擎和代理选项，30 秒内仅供下一次生成复用。请同时部署新版界面和 Windows 代理。
