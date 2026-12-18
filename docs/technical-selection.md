# TokenDock 技术选型

2026-12-12 · 已采用 MyGo Native UI · [实现和验证状态](development.md#验证与已知限制)

**MyGo Native UI + Go + SQLite。** 面向 Windows 和 macOS。以工具、会话和单次问答为主键，归集 Codex、Claude Code、Google Antigravity 已经写在本机的 Token 用量，另提供按模型、项目和日期查看的趋势。只处理用户明确授权且适用条款允许使用的数据。

## 用户能看到什么

| 入口 | 展示的信息 |
| --- | --- |
| 菜单栏或托盘 | 默认跟随最近一次问答。macOS 上行显示生成速度，下行显示 Token 总量。只有一项时分行显示数字和单位。Windows 使用图标和悬停提示。浮窗可切单次问答、当前会话和全局并查看预估费用。 |
| 总览 | 按项目展开跨工具会话，每一问显示使用的模型。目录变化不拆分会话。相邻问答按序号比较[生成速度、总量](usage-sources.md#速度口径)和[预估费用](pricing.md)。仅持久化显示范围。 |
| 趋势、模型和项目 | 默认进入实时趋势。按本地整分钟绘制 15 个生成速度点，也可切到今日累计用量。另有今日、近 7 天和近 30 天用量，支持按工具、模型和项目筛选。实时生成曲线在空闲时归零，缺计时处以空心点连接，展示值不参与测速。 |
| 数据来源 | 用户可以启用、暂停或清除单个来源。首次导入显示进度，旧版会话归组升级完成后再显示结果。分别说明分叉起点、计数回退、超长非用量事件与无法核算的记录。 |

[同类工具对比](metrics-comparison.md)说明了各指标的取舍。窗口在内存中分别保留各统计页的范围、筛选、展开项和滚动位置。总览按会话记住已选问答和对比图位置，示例数据使用独立的界面状态。参见[点击和返回规则](guide.md#在原处查看明细)。

项目分组参考 [CC Switch 的目录分组逻辑](https://github.com/farion1231/cc-switch/blob/fe60b3a3e416a7bfe624d1312fff8b90ef40726e/src/components/sessions/utils.ts#L218-L281)。只使用授权日志中的结构化元数据，目录摘要和用户别名决定分组，会话与问答标识决定去重和用量。详见[项目与会话](usage-sources.md#项目与会话)。

交互参考 [AgentPulse 的用量中心](https://github.com/AtoposAC/AgentPulse)、[TokenDock-MacOS 的菜单栏卡片](https://github.com/tyeom/TokenDock-MacOS) 和 [TokenDock 的 Windows 小组件](https://github.com/tyeom/TokenDock)。macOS 双行读数参考 [Stats 的速度组件](https://github.com/exelban/stats/blob/d3677f1abfeaf809d52c70f31d337f8161b9eaa1/Kit/Widgets/Speed.swift)。应用不安装 Hook、不读取登录凭据、不主动查询套餐。

## 框架取舍

| 方案 | 对常驻统计工具的价值 | 主要代价 | 建议 |
| --- | --- | --- | --- |
| [MyGo Native UI](https://mygo.run/docs) + Go | 自带托盘、原生浮窗和图表组件，界面与采集共用 Go，支持纯 Go 构建 | 1.0 仍处于 Beta，图表布局、交互和双平台细节要自行验证 | **首选** |
| [Wails 3](https://v3.wails.io/status/) + Go + Vue 3 | [托盘和附着窗口](https://v3.wails.io/features/menus/systray/)可用，复杂报表能使用 Web 图表库，Go 采集核心可沿用 | 要维护前端构建、Go 与前端的数据传递，以及两种系统 WebView 的兼容性 | 备选 |
| [Tauri 2](https://v2.tauri.app/learn/system-tray/) + Rust | 有桌面托盘，复用系统 WebView | 引入 Rust 工具链和 Web 前端，沿用 Go 采集层需要额外集成 | 暂不选 |
| [Electron](https://www.electronjs.org/docs/latest/tutorial/process-model) + TypeScript | 两端共用 Chromium，现有 Web 图表和组件选择多 | 随应用分发 Chromium 和 Node，需维护主进程与渲染进程 | 暂不选 |

首版的主要界面是[托盘弹窗](https://github.com/egoist/mygo/tree/v1.0.0-beta.11/examples/menubar-flyout)、趋势图和排行榜。[MyGo 图表](https://mygo.run/zh/docs/ui/chart)已覆盖折线、堆叠柱和键盘选择，可以省去 Web 前端。若后续以复杂交互报表为主，或双平台托盘实测出现无法接受的问题，再评估 Wails。**零注入取决于采集方式，换 UI 框架不能解决账号风险。**

## 技术栈

整个应用在本机运行。后台任务只把规范化的用量和计时记录交给 SQLite，界面按需查询汇总结果。无需独立服务端、浏览器或常驻的辅助进程。

| 层次 | 选择与边界 |
| --- | --- |
| 运行与构建 | 以 [MyGo v1.0.0-beta.11](https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.11) 为基线，库和 CLI 固定同版。[该版模块](https://github.com/egoist/mygo/blob/v1.0.0-beta.11/go.mod)要求 Go 1.27.3 起。采用纯 Go 构建和 [`mygo_nowebview`](https://mygo.run/docs/ui/windows)，排除 WebView 加载代码。 |
| 桌面界面 | 使用 [MyGo 托盘](https://mygo.run/docs/menus)、浮窗、`ui/chart` 刻度与原生绘图。用 18 pt 高的透明模板绘制 macOS 菜单栏读数，由系统着色，两项读数宽 52 pt、单项宽 32 pt，另加系统间距。界面接收会话及问答汇总、历史分桶和分钟趋势样本。虚拟列表按本机加盐标识维护行，刷新数据时保留滚动容器。关闭面板后继续本地统计，退出应用则停止全部采集。 |
| 增量读取 | [MyGo 文件监听](https://mygo.run/docs/native#watching-files)仅提示哪些位置可能变化。Go 后台任务处理日志追加、轮换、补扫和 [Zstandard 流式解压](https://pkg.go.dev/github.com/klauspost/compress/zstd)。限定并发，避免占用界面线程。 |
| 本地存储 | Go 标准库 `database/sql` 配合 [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)。单写入队列，在同一事务内更新用量记录与读取进度。记录问答起止与回复耗时，临时表跟踪变更的问答。追加时只重读受影响问答的去重结果，别名、授权、文件移除、日期或时区变化时重新汇总。 |
| 独立性 | 把来源解析、去重、统计和查询写成独立 Go 包。MyGo 只负责桌面交互和文件变化通知。新增工具只扩展读取与映射规则，不需要改总量计算。 |

## 零注入与账号边界

[工具图标](../internal/desktop/icons)来自本机应用包。Codex 使用 ChatGPT 内的 `icon-codex-light.png`，Claude Code 使用 Claude 桌面版 `electron.icns` 中的标准图标，Antigravity 使用 `icon.icns` 中的标准图标。两份 ICNS 均直接取出内置的 256 px PNG。构建时通过 `go:embed` 把三张原图写进可执行文件，界面共享解码后的位图。显示图标无需访问应用目录、系统关联或网络。

产品标识归各自权利人所有。公开分发源码或安装包前需核对图标使用许可，参见 [OpenAI 设计指南](https://openai.com/brand/)、[Anthropic 商标指南](https://assets.claude.com/f7874b435aabdaee5f836e888b4439b9b56a934b.pdf)和 [Google 品牌指南](https://about.google/brand-resource-center/guidance/)。

1. **默认关闭所有来源**。首次启动先解释目录、字段和用途，逐项授权后才只读访问。限定普通文件，拒绝越界链接、网络共享和未授权路径。只在 TokenDock 自己的应用数据目录写入设置与索引。权限不足时提示，不要求管理员权限或全盘访问。
2. **保持 AI 工具原样运行**。不改配置、环境变量和启动命令，不安装插件、Hook 或状态栏脚本。不附加进程、不截获流量、不操作其他窗口，不代用户启动 CLI、发送提示或访问内部服务。
3. **不接触身份凭据**。不要求登录或填写 API Key，不读认证文件、浏览器 Cookie 或系统凭据库。默认 Antigravity 来源自动关联项目并匹配原生计时。通过只读 SQLite 文件系统按已知会话匹配标题、工作区、父会话、步骤及计时数据。自选目录只读日志。应用默认离线。手动或每日自动同步仅下载 [models.dev 公开价表](pricing.md#同步公开价表)。不启动本地 HTTP 服务，不上传统计或会话数据。
4. **只保留统计所需信息**。会话文件可能混有源码和聊天正文。解析器在本机遍历文件，只提取允许的元数据，跳过正文、工具参数和返回值。正文不进入数据库、界面、错误日志或导出。会话名称只取专用标题字段，文本只在内存中使用。可在应用中清除本地索引，不动原始文件。
5. **有权限才开启，遇到未知格式就跳过**。缺少用量字段时不推算消耗，不改用在线请求。首版不展示实时套餐余额、倒计时或实际账单。

| 平台 | 启用前要核对的限制 |
| --- | --- |
| OpenAI | [个人使用条款](https://openai.com/policies/row-terms-of-use/)限制自动提取服务数据或输出。[服务协议](https://openai.com/policies/services-agreement/)也限制未经允许的数据提取。会话格式开源不代表所有处理方式都获授权。 |
| Anthropic | [消费者条款](https://www.anthropic.com/legal/consumer-terms)限制自动访问和抓取。[Claude Code 合规说明](https://code.claude.com/docs/en/legal-and-compliance)明确限制第三方收集、存储或转用订阅凭据。 |
| Google | [Antigravity 附加条款](https://antigravity.google/terms/)及[官方 FAQ](https://antigravity.google/docs/faq/)限制在官方运行环境外直接使用其凭据、修改或绕过运行环境等行为。 |

发布前需按实际地区、账户类型和组织政策复核。公开的文件格式或技术答复不能代替授权。可以验证统计过程是否产生平台请求，**无法承诺绝对合规或永不封号**。

## 发布前的验证计划

- 用合成样本核对[三类来源和重复计数规则](usage-sources.md)，覆盖归档、历史压缩、跨日、重复写入、格式升级和缺失字段。同一批样本全量与增量计算应相等。客户端升级时再用已获授权、移除正文的结构样本复核兼容性。
- 在断网环境验证首启、导入、查询、刷新和重启。另核对联网环境下的程序行为，确认默认无外连、选择同步时仅请求固定价表地址，没有访问凭据位置或写入源目录，测试正文标记未进入应用存储或日志。
- 使用 [MyGo 无窗口测试](https://mygo.run/docs/ui/testing)覆盖筛选与空状态，另在实机验证托盘弹出位置、切屏、缩放、休眠恢复和退出。记录大目录首次回填、热启动、空闲占用与新增记录延迟，依据结果决定是否保留该框架。
- 按 [MyGo 分发文档](https://mygo.run/docs/distribution)规划 macOS 13+ 的 Intel 与 Apple Silicon 通用 DMG，以及 Windows 10/11 x64 的安装包。Windows ARM64 可单独构建，验证通过后再列为支持。正式分发前分别处理签名及 macOS 公证。
