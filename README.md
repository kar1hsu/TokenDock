<p align="center">
  <img src="resources/icon.png" width="88" height="88" alt="">
</p>

<h1 align="center">TokenDock</h1>

<p align="center">
  <strong>在本机查看 AI 编程工具的生成速度、Token 用量和预估费用。</strong><br>
  Codex &nbsp;·&nbsp; Claude Code &nbsp;·&nbsp; Google Antigravity
</p>

<p align="center">
  <a href="https://github.com/kar1hsu/TokenDock/releases/tag/v0.5.0"><code>v0.5.0</code></a> &nbsp; <code>macOS 13+</code> &nbsp; <code>Windows x64 / ARM64</code> &nbsp; <code>本地只读</code>
</p>

<p align="center">
  <a href="README.en.md">English</a> &nbsp;·&nbsp;
  <a href="#快速开始">下载与上手</a> &nbsp;·&nbsp;
  <a href="docs/guide.md">使用指南</a> &nbsp;·&nbsp;
  <a href="docs/pricing.md">计价规则</a> &nbsp;·&nbsp;
  <a href="docs/development.md">构建与测试</a>
</p>

TokenDock 是一款常驻 **macOS 菜单栏和 Windows 托盘** 的 AI 编程用量统计工具。写代码时看最近一次问答的生成速度和 Token 总量，复盘时按 **项目 → 会话 → 问答** 找到具体用了哪些模型、哪一问花费最高。

![TokenDock 实时趋势，左侧显示生成速度和今日总量，右侧显示预估费用、输入、输出和缓存命中率，下方列出各工具的预估费用](docs/images/trends.png)

<p align="center">
  <a href="docs/images/overview.png">会话明细</a> &nbsp;·&nbsp;
  <a href="docs/images/compare-cost.png">逐问费用</a> &nbsp;·&nbsp;
  <a href="docs/images/model-detail.png">模型分析</a> &nbsp;·&nbsp;
  <a href="docs/images/daily-project.png">项目趋势</a> &nbsp;·&nbsp;
  <a href="docs/images/sources.png">数据来源</a>
</p>

## 快速开始

| 系统 | 安装包 | 便携版 |
| --- | --- | --- |
| macOS 13+ · Apple Silicon 与 Intel | [通用版 DMG](https://github.com/kar1hsu/TokenDock/releases/download/v0.5.0/tokendock-0.5.0-macos-universal.dmg) | — |
| Windows · x64 | [EXE](https://github.com/kar1hsu/TokenDock/releases/download/v0.5.0/tokendock-0.5.0-windows-x64-setup.exe) | [ZIP](https://github.com/kar1hsu/TokenDock/releases/download/v0.5.0/tokendock-0.5.0-windows-x64.zip) |
| Windows · ARM64 | [EXE](https://github.com/kar1hsu/TokenDock/releases/download/v0.5.0/tokendock-0.5.0-windows-arm64-setup.exe) | [ZIP](https://github.com/kar1hsu/TokenDock/releases/download/v0.5.0/tokendock-0.5.0-windows-arm64.zip) |

[发布说明](https://github.com/kar1hsu/TokenDock/releases/tag/v0.5.0) · [SHA-256 校验值](https://github.com/kar1hsu/TokenDock/releases/download/v0.5.0/SHA256SUMS.txt)

macOS 版本采用临时签名，尚未公证。Windows 版本未签名。两者都可能触发系统安全提示。使用便携版时，请先完整解压 ZIP，再运行 `TokenDock.exe`。

<details>
<summary>从源码运行（需要 Go 1.27.3 或更高版本）</summary>

```sh
git clone https://github.com/kar1hsu/TokenDock.git
cd TokenDock
go run -tags mygo_nowebview ./cmd/tokendock
```

</details>

1. **先看示例**。首次启动选择[查看示例](docs/images/first-launch.png)，无需授权。本文截图均使用合成数据。
2. **选择来源**。在「来源」中开启需要的工具，或选择自己的日志目录。所有来源默认关闭。
3. **查看最近一问**。点击菜单栏或托盘图标，切换「单次问答」「当前会话」或「全局」。打开「总览」可以固定某一问，点「回到最新」恢复跟随。

需要打包时，参阅 [macOS 通用版](docs/development.md#macos-打包) 和 [Windows 安装包](docs/development.md#windows-打包) 的构建说明。已在 Apple Silicon 上验证原生交互。Intel Mac 和 Windows 已完成交叉构建，待实机验证。

## 从最近一问到整个项目

<p align="center">
  <img src="docs/images/menubar.png" width="300" alt="macOS 菜单栏可同时显示生成速度与总量，也可显示单项或仅保留图标"><br><br>
  <img src="docs/images/tray.png" width="348" alt="托盘浮窗显示第 100 问的生成速度、总用量、预估费用与后台用量">
</p>

| 想了解什么 | 在哪里看 |
| --- | --- |
| 上一问生成得快吗？ | **托盘**固定把生成速度放在左侧。缺少计时时显示「未计时」，用量仍然保留。 |
| 一次提问调用了几个模型？ | **总览**按问答归集多次模型调用。同一问跨日也不拆开。可归属的 Codex 子任务计入该问，并单列后台用量。 |
| 今天用了多少 Token？ | **趋势**默认展示最近 15 分钟的生成速度。点「今日总量」可看当天累计曲线，也可切换今日、近 7 天和近 30 天。 |
| 哪个项目或模型花费最高？ | **项目 / 模型**按行列出用量、缓存命中率和预估费用。点击行可就地展开趋势，用项目别名合并不同工作目录。 |

## 支持范围与统计口径

**Antigravity 默认来源**自动关联项目并匹配原生计时。升级后，即使旧版曾单独关闭其中一项，两项也会随默认来源启用。已暂停的来源保持暂停，自选目录仍只读所选文件夹内的日志。

| 本地来源 | 用量依据 | 生成速度 |
| --- | --- | --- |
| <img src="internal/desktop/icons/codex.png" width="20" alt=""> **Codex** 桌面端与 CLI | 会话、归档及压缩日志中的响应记录或可核算的累计差值 | 优先用消息计时，缺少内容计数时校验同次响应的输出片段 |
| <img src="internal/desktop/icons/claude.png" width="20" alt=""> **Claude Code**（含 CLI） | 会话与子代理日志，按响应去重并优先采用最终用量 | 由首个思考块和结束时间估算。只有请求总时长时标注「响应速度 · 含等待」 |
| <img src="internal/desktop/icons/antigravity.png" width="20" alt=""> **Google Antigravity** App、IDE 与 CLI | 本地 transcript 中已完成且用量明确的模型步骤 | 使用默认目录时自动匹配本机流式时长，估算生成速度和首字等待 |

- **跨工具项目**按完整工作目录分组。Antigravity 的主会话会和同目录的 Codex、Claude Code 会话一起显示，已确认的子任务用量归入父会话。同名目录有独立短码，设置相同的[项目别名](docs/guide.md#按项目会话和问答查看)即可合并统计。
- **[会话标题](docs/images/session-titles.png)** 在总览中显示。Codex、Claude Code 和 Antigravity 只使用工具提供的标题，缺失时显示工具名。改名不会改变统计或当前选择。
- **生成速度**按可计时的输出 Token 与对应生成时长计算，单位为 `tok/s`。可在详情中核对[计时覆盖与估算条件](docs/usage-sources.md#速度口径)。仅有请求总耗时的回复单独统计。首字等待可在问答详情和托盘提示中查看。
- **Token 总量**等于输入加输出。缓存读写已含在输入中，推理已含在输出中。缓存命中率按读取量占输入量的比例计算。
- **Codex 自动审批**（`codex-auto-review`）在[模型列表](docs/images/system-usage.png)中按用量排名，计入总量和缓存命中率。费用显示「不计价」，不会增加问答次数或影响生成速度。
- **预估费用**按每条响应的模型、缓存读写、长上下文及可识别的 Codex Fast 档位计算。悬停可核对加价与定价覆盖，部分金额标注 `*`。点击右侧费用可查看[费用趋势](docs/images/cost-trend.png)。实际扣费以服务商账单为准。
- **模型定价**默认使用[本地价表](docs/pricing.md)。在「模型 → [模型定价](docs/images/pricing.png)」可修改单价、立即同步或开启每日自动同步。同步仅下载 [models.dev](https://github.com/anomalyco/models.dev) 公开价表，不发送本机模型列表、用量和会话。手动价格优先，更新价格会重算历史预估。

## 本地数据与隐私

各来源初始关闭。使用默认目录时，Codex 会匹配本地标题索引，Antigravity 会匹配工作区、父会话、标题和计时。[来源页](docs/images/native-enabled.png)显示已关联的会话、子任务和计时覆盖情况。「选目录」只授权所选日志文件夹。Claude Code 在授权日志中识别专用标题记录。标题只在内存中显示，不从首条提问、对话摘要或消息预览取名。**无需登录、API Key、代理或 Hook**。程序不修改 AI 客户端，不上传数据，也不将标题和对话正文写入索引。

会话日志本身可能包含代码和对话。本地 SQLite 索引保存用量、计时、项目名、授权目录和加盐后的标识摘要，受系统文件权限保护，未单独加密。暂停会保留历史统计，清除会移除授权及对应索引，原始日志保持不变。启用前请确认服务条款与组织政策允许处理相关记录。[查看目录和权限边界](docs/guide.md#本机数据与权限)

---

使用 Go、[MyGo Native UI](https://github.com/egoist/mygo) 和 SQLite 构建。`main` 为默认分支，开发在 [`0.x`](https://github.com/kar1hsu/TokenDock/tree/0.x) 进行。

[技术选型](docs/technical-selection.md) · [同类工具对照](docs/metrics-comparison.md) · [数据源与去重规则](docs/usage-sources.md) · [第三方声明](resources/THIRD_PARTY_NOTICES.txt)
