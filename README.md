# TokenDock

一个运行在 **macOS 菜单栏和 Windows 通知区域** 的本地 Token 统计工具。使用 MyGo Native UI、Go 和 SQLite，按 AI 工具、模型与代码项目汇总用量。

**0.1.0 开发版** · 当前开发分支为 `0.x`。下图由真实界面组件配合合成数据渲染。

![TokenDock 近 7 天用量总览](docs/images/overview.png)

[首次开启](docs/images/sources.png) · [项目统计](docs/images/projects.png) · [菜单栏与托盘](docs/images/tray.png) · [技术选型](docs/technical-selection.md) · [数据格式和计算规则](docs/usage-sources.md)

## 第一次使用

1. 打开应用，先点「查看示例」即可体验面板。示例保存在内存中，不会影响真实统计或托盘数字。
2. 在「数据来源」逐项开启允许读取的工具。「开启」使用默认目录。「选目录」只读取本次选中的一个目录。所有来源初始均为关闭。
3. 在「用量总览」选择今日、近 7 天或近 30 天，可按工具、模型和项目组合筛选。点击模型或项目行可查看对应的趋势。把不同工作目录设置成相同的「项目别名」，即可合并统计。
4. 关闭主窗口会继续在后台统计。左击菜单栏或托盘图标可打开今日用量，右击可刷新或退出。暂停保留历史结果，清除会移除该来源的授权和派生数据。更换目录前请先清除该来源。

## 支持范围

| 来源 | 默认目录和格式 | 统计规则 |
| --- | --- | --- |
| Codex | `~/.codex/sessions`、`~/.codex/archived_sessions` 中的 `rollout-*.jsonl` 及 `.jsonl.zst` | 优先逐响应计数，旧格式按可确认的累计用量差值计算。归档副本和重叠快照去重。 |
| Claude Code | `~/.claude/projects` 下的会话及子代理 JSONL | 以消息标识去重，计入新输入、缓存读取、缓存创建与输出，完整记录可替换早期记录。 |
| Google Antigravity | `~/.gemini` 下 `antigravity`、`antigravity-ide`、`antigravity-cli` 各自的 `brain` 目录 | 只核算匹配的本地 transcript 中带明确用量的已完成模型步骤。相同步骤的简版和完整版只计一次。 |

`~` 指当前用户目录，Windows 通常对应 `%USERPROFILE%`。不同版本不一定记录所有字段。没有可用数据时显示原因，缺少模型或工作目录时保留为「未知模型」或「未归属项目」。菜单栏用量旁的 `*` 表示有数据缺口、来源暂停或仍在导入。

**总量 = 输入 + 输出**。缓存读取已包含在输入内，推理已包含在输出内。缺失的细项显示「—」，仅部分可知时显示「≥」。统计只覆盖本机可读日志，不能据此推算账单、订阅余额或剩余额度。

## 本机数据与权限

- 仅以只读方式打开授权范围内匹配的普通文件。应用不安装 Hook、不修改 AI 客户端和启动配置、不代理请求、不调用 AI 接口，不需要登录、Cookie 或 API Key。
- 会话文件可能包含对话和代码。解析在本机进行，应用只保存授权目录、进度、时间、模型、项目名称、别名、加盐标识及用量等统计信息。不会把正文写进索引，也没有云同步或遥测功能。
- SQLite 索引位于 macOS 的 `~/Library/Application Support/TokenDock/usage.sqlite` 或 Windows 的 `%LOCALAPPDATA%\TokenDock\usage.sqlite`。索引使用操作系统文件权限保护，未单独加密。清除来源不会删除原始会话。
- 启用前请确认有权处理这些日志，并遵守相应的服务条款和组织政策。该设计减少与平台的交互，无法保证任何账号在所有情况下均无风险。详见[账号边界和条款链接](docs/technical-selection.md#零注入与账号边界)。

## 从源码运行

使用 Go 1.27.3 及以上版本。MyGo 库与 CLI 由 `go.mod` 固定为同一版本。首次获取 Go 依赖需要网络，之后可离线使用应用。

```sh
go mod download
go test -tags mygo_nowebview ./...
go vet -tags mygo_nowebview ./...
go run -tags mygo_nowebview ./cmd/tokendock
```

### macOS 打包

在 macOS 上运行以下命令，可在 `dist/darwin-universal` 得到适用于 Apple Silicon 和 Intel 的应用及 DMG。开发包只做本机临时签名，未公证。

```sh
CGO_ENABLED=0 GOFLAGS=-tags=mygo_nowebview go tool mygo build -platform darwin/universal -sign - -skip-notarize
```

### Windows 打包

在 Windows PowerShell 中运行以下命令。安装包需要 NSIS，MyGo 在 Windows 上可按需获取。只构建独立程序时追加 `-skip-installer`。

```powershell
$env:CGO_ENABLED = "0"
$env:GOFLAGS = "-tags=mygo_nowebview"
go tool mygo build -platform windows/amd64,windows/arm64
```

也可在装有 `makensis` 的 macOS 上交叉构建。

```sh
CGO_ENABLED=0 GOFLAGS=-tags=mygo_nowebview go tool mygo build -platform windows/amd64,windows/arm64
```

产物分别位于 `dist/windows-amd64` 和 `dist/windows-arm64`。Windows 开发包未做发布者签名。第三方声明随应用分发，更新 Go 依赖后可从仓库根目录执行 `bash scripts/notices.sh` 重新生成。

## 验证与已知限制

常规测试使用临时目录和合成记录，涵盖多来源去重、跨日、压缩归档、断点恢复、局部损坏、隐私、权限开关、筛选及项目合并。原生桌面测试需要交互式桌面，会短暂打开测试窗口。

```sh
CGO_ENABLED=1 go test -race -tags mygo_nowebview ./...
TOKENDOCK_NATIVE_SMOKE=1 go test -count=1 -tags mygo_nowebview -run '^TestNativeSmoke$' ./internal/desktop
go test -bench BenchmarkWarmScan -benchmem -run '^$' ./internal/index
```

Windows 桌面的原生测试可在 PowerShell 中单独执行。

```powershell
$env:TOKENDOCK_NATIVE_SMOKE = "1"
go test -count=1 -tags mygo_nowebview -run '^TestNativeSmoke$' ./internal/desktop
Remove-Item Env:TOKENDOCK_NATIVE_SMOKE
```

- **已验证** · macOS Apple Silicon 的原生窗口、菜单栏浮窗、关闭到后台、收到本地日志变化后更新、重新打开、撤销授权和退出。已交叉构建 Windows x64、ARM64 与 macOS Intel 版本。
- **待验证** · Windows 实机安装、托盘和卸载，Intel Mac 运行，多显示器与高缩放，更多经授权的客户端版本样本。未用个人会话测试。当前开发版不适合直接作为正式签名发行版发布。
- **读取边界** · 暂不支持网络共享、符号链接和私有会话数据库。单行超过 12 MiB 时跳过并标记异常。应用启动、系统唤醒、文件变化及每分钟会触发目录核对。缺失整个目录时保留上次成功结果，正常目录内已移除的记录会在成功核对后移出索引。
