# TokenDock

在 **macOS 菜单栏和 Windows 通知区域** 查看生成速度和 Token 总量，在浮窗与面板查看预估费用。TokenDock 用 MyGo Native UI、Go 和 SQLite 在本机按会话和问答归集 Codex、Claude Code 和 Antigravity 的记录。

**0.3.2 开发版** · 当前开发分支为 `0.x`。以下预览使用合成数据。

![实时趋势中固定显示生成速度与今日总量，工具明细列出今日预估费用](docs/images/trends.png)

[项目与会话](docs/images/overview.png) · [菜单栏与托盘](docs/images/tray.png) · [按问比较费用](docs/images/compare-cost.png) · [近 7 天趋势](docs/images/history.png) · [项目统计](docs/images/projects.png) · [首次开启](docs/images/first-launch.png)

[同类工具对照与指标建议](docs/metrics-comparison.md) · [预估费用与价表](docs/pricing.md) · [数据格式和计算规则](docs/usage-sources.md) · [技术选型](docs/technical-selection.md)

## 按项目、会话和问答查看

首次开启来源后，**单次问答**跟随最近一条可识别的回答。同一问的多次模型调用归在一起，即使跨分钟、跨日或穿插工具调用。界面以项目、工具、时间和问答序号帮助辨认会话，不显示对话正文。

- 左侧展开项目，查看各工具的独立会话。项目按最近活动排列，缺少目录的会话放在末尾的「未归属项目」。同一会话中途切换目录仍只出现一次。「项目统计」按每笔用量的实际目录归账，详见[归属规则](docs/usage-sources.md#项目与会话)。
- 选中会话，右侧显示合计和每一问使用的模型。一问内切换过模型时，点该问或悬停查看完整列表。选择任意问答即可固定查看，点「回到最新」恢复跟随。切换会话再回来，列表位置、对比图和选过的问题会保留。
- Codex 有明确父子关系的审批和子任务归回主会话。能确认所属问答时，后台用量计入该问的总量，并在「其中后台」列出。后台轮次不增加问数，后台耗时不参与测速。同项目、同工具、同一分钟的独立会话用本机短编号区分。
- 选择「生成速度」「用量」或「预估费用」可[按问对比](docs/images/comparison.png)。每根柱子对应一问，选择柱子会同步更新上方明细。
- 切换到「当前会话」或「全局」可分别查看该会话或全部已开启来源的合计。总览和托盘共享选择。退出时只记住范围，重新打开时不再固定上次的会话或问答。
- 日志缺少可靠的问答标识时，相关用量只计入会话和全局合计。没有时长的记录仍计入总量。

## 在原处查看明细

| 点击位置 | 会发生什么 |
| --- | --- |
| 总览中的项目、会话、问答 | 点项目只展开或收起会话。点会话显示会话合计。点一问或一根柱子查看该问的模型、生成速度、用量和预估费用。 |
| [模型行](docs/images/model-detail.png)或[项目行](docs/images/project-detail.png) | 在该行下方展开趋势，再点一次收起。可同时展开多行。展开期间保留行序，切换日期或筛选后保留仍有记录的明细。 |
| 趋势中的工具行 | 上方图表只看选中的工具。各工具的行和占比保留，方便比较。再点选中行即可取消工具筛选。 |
| 输入、输出或缓存卡片 | 实时页展示今日截至当前的累计数据，历史页沿用所选日期。用「返回速度」或「返回总量」恢复主图。 |
| 筛选条件 | 点「应用筛选」才生效。「取消」、按 Esc 或点弹窗外可放弃修改。三个统计页各自记住时间范围和筛选。 |
| 右上角的更新时间或「部分数据」 | 先查看来源状态。点「管理来源」进入来源页，可返回先前页面。 |
| 托盘中的「打开面板」 | 恢复上次查看的页面。关闭窗口后这些浏览状态留在内存中，退出应用后清空。 |

## 怎么看速度、总量和费用

![macOS 菜单栏的双行、单项和图标状态](docs/images/menubar.png)

| 指标 | 如何理解 |
| --- | --- |
| **生成速度** `86 tok/s` | 优先使用 Codex 独立计时的回复，内容 Token 总数除以对应生成秒数，排除工具等待。按时长加权，悬停可查看计时覆盖。缺少可靠时长的[单问](docs/images/untimed.png)和[会话](docs/images/session-untimed.png)仍将生成速度留在左侧，显示「— 未计时」。 |
| **Token 总量** `10,627 tok` | 输入加输出，包括缓存与推理。总览和托盘跟随所选问答、会话或全局。实时趋势展示今日总量，日期统计跟随当前筛选范围。 |
| **预估费用** `$0.0237` | 对去重后的每条响应，分别按模型的普通输入、缓存读取、缓存写入和输出价估算。悬停查看分项和定价覆盖。缺少单价时保留 Token，部分金额标 `*`。详见[计算示例及限制](docs/pricing.md)。 |

macOS 菜单栏上行显示生成速度，下行显示 Token 总量。只有一个读数时，数字和单位分两行。没有数据或隐藏读数时只显示图标。指向图标或打开[浮窗](docs/images/tray.png)可核对估算标识、统计范围和记录时间。读数随所选问答更新，跨分钟或跨日也会保留。详见[速度口径](docs/usage-sources.md#速度口径)。

## 时间趋势

启动应用或进入示例时默认打开「趋势 → 实时」。关闭窗口后从托盘重新打开，会回到刚才的页面。

- 左侧生成速度按自然分钟绘制最近 15 个点。普通刷新不移动整分钟边界，当前点和迟到的记录可以更新。上次测速值标注时刻。[空闲分钟沿零线延伸](docs/images/idle-line.png)，[有用量但缺少计时的点](docs/images/gaps.png)以[空心点连接](docs/images/connected.png)，连线只辅助阅读，缺测点不参与测速。
- 右侧「今日总量」可切到今日累计曲线。近 15 分钟没有可用计时时，主图自动展示今日累计用量。手动选定总量后，新计时不会把图切回速度。
- 「今日」按小时展示用量。「近 7 天」和「近 30 天」按天展示，[项目、模型和主趋势的曲线](docs/images/daily-project.png)覆盖整个日期范围。没有记录的天回到零线，悬停区分「暂无可核算记录」和明确记录的 0。聚焦后可用方向键查看各点。

## 第一次使用

1. 打开应用，先点「查看示例」即可体验面板。示例保存在内存中，不会影响真实统计或托盘数字。
2. 在[数据来源](docs/images/sources.png)逐项开启允许读取的工具。「开启」使用默认目录。「选目录」只读取本次选中的一个目录。所有来源初始均为关闭。
3. 点顶部「总览」查看会话。在「趋势」「模型」「项目」里可切换实时、今日、近 7 天或近 30 天。把不同工作目录设置成相同的「项目别名」，即可合并统计。
4. 关闭主窗口后继续在后台统计。左击菜单栏或托盘图标打开浮窗，右击可刷新或退出。macOS 可在「更多选项」里选择「隐藏菜单栏读数」，只保留图标。Windows 可悬停查看生成速度、用量和预估费用。
5. 暂停会从总览、托盘和生成速度趋势中移除对应来源，历史日期统计保留。清除会移除该来源的授权和派生数据。更换目录前请先清除该来源。

升级时先从托盘菜单退出旧版，再打开新版。首次启动会整理已开启来源的项目归属，并重新分类旧的解析提示。授权和项目别名保留，无需清空索引。之后按增量更新。

[来源页](docs/images/source-notes.png)分别列出分叉起点、计数回退与可跳过的超长非用量记录。悬停可查看原因。继承的累计值和回退时无法确认的差额不计入新增用量。提示条数不能直接换算为遗漏的问答或 Token 数。

## 支持范围

| 来源 | 默认目录和格式 | 统计规则 |
| --- | --- | --- |
| Codex | `~/.codex/sessions`、`~/.codex/archived_sessions` 中的 `rollout-*.jsonl` 及 `.jsonl.zst` | 优先逐响应计数，旧格式按可确认的累计用量差值计算。归档副本和重叠快照去重。 |
| Claude Code | `~/.claude/projects` 下的会话及子代理 JSONL | 以消息标识去重，计入新输入、缓存读取、缓存创建与输出，完整记录可替换早期记录。 |
| Google Antigravity | `~/.gemini` 下 `antigravity`、`antigravity-ide`、`antigravity-cli` 各自的 `brain` 目录 | 只核算匹配的本地 transcript 中带明确用量的已完成模型步骤。相同步骤的简版和完整版只计一次。 |

`~` 指当前用户目录，Windows 通常对应 `%USERPROFILE%`。不同版本不一定记录所有字段。没有可用数据时显示原因，缺少模型或工作目录时保留为「未知模型」或「未归属项目」。面板中的「部分数据」可以打开来源详情。

**总量 = 输入 + 输出**。缓存读取已包含在输入内，推理已包含在输出内。缺失的细项显示「—」，仅部分可知时显示「≥」。统计只覆盖本机可读日志，不能据此推算账单、订阅余额或剩余额度。

## 本机数据与权限

- 日志统计仅以只读方式打开授权范围内匹配的普通文件。应用不安装 Hook、不修改 AI 客户端和启动配置、不代理请求、不调用 AI 接口，不需要登录、Cookie 或 API Key。
- [三款浅色图标](internal/desktop/icons)随程序内置。macOS、Windows 和深浅色界面共用同一套图片，只有 CLI 时也可显示。程序无需查找已安装应用或联网获取图标。
- 会话文件可能包含对话和代码。应用在本机解析，保存授权目录、进度、时间和耗时、模型、项目名和别名、会话与问答等标识的加盐摘要及用量。不会把正文写进索引，也没有云同步或遥测功能。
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

常规测试使用临时目录和合成记录，涵盖多来源去重、跨日、压缩归档、断点恢复、局部损坏、隐私、权限开关、筛选及项目合并。[交互测试](internal/desktop/navigation_test.go)覆盖连续点击、取消筛选、切页恢复、托盘唤回和列表末尾展开。原生桌面测试需要交互式桌面，会短暂打开测试窗口。

```sh
CGO_ENABLED=1 go test -race -tags mygo_nowebview ./...
TOKENDOCK_NATIVE_SMOKE=1 go test -count=1 -tags mygo_nowebview -run '^TestNativeSmoke$' ./internal/desktop
go test -bench 'Benchmark(WarmScan|ActivityRefresh)' -benchmem -run '^$' ./internal/index
```

Windows 桌面的原生测试可在 PowerShell 中单独执行。

```powershell
$env:TOKENDOCK_NATIVE_SMOKE = "1"
go test -count=1 -tags mygo_nowebview -run '^TestNativeSmoke$' ./internal/desktop
Remove-Item Env:TOKENDOCK_NATIVE_SMOKE
```

- **已验证** · macOS Apple Silicon 的原生窗口、菜单栏浮窗、关闭到后台、收到本地日志变化后更新、重新打开、撤销授权和退出。已交叉构建 Windows x64、ARM64 与 macOS Intel 版本。
- **待验证** · Windows 实机安装、托盘和卸载，Intel Mac 运行，多显示器与高缩放，更多经授权的客户端版本样本。当前开发版不适合直接作为正式签名发行版发布。
- **读取边界** · 暂不支持网络共享、符号链接和私有会话数据库。单行超过 12 MiB 时跳过。仅当 Codex 行首能确认属于压缩或消息事件时归入说明，其余超长行仍报警。应用启动、系统唤醒、文件变化及每分钟会触发目录核对。缺失整个目录时保留上次成功结果，正常目录内已移除的记录会在成功核对后移出索引。
