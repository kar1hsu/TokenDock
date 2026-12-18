# TokenDock 本地数据来源与统计口径

本页记录 [TokenDock](../README.md) 开发分支的本地采集规则。列出的目录供用户选择，格式依据公开资料和本地元数据核对，用合成数据验证。下文的 `~` 指当前用户的主目录，Windows 通常为 `%USERPROFILE%`。自定义目录需要单独授权。

## 统一统计口径

**面板显示本机已记录的 Token 总量，包含缓存命中的输入。** 每次模型响应只计一次。输入总量加输出总量得到处理量，缓存读写和推理作为其中的明细展示。缓存命中率按缓存读取量除以输入量计算。缺失可选明细时用“—”表示，只有部分记录提供了明细时用“≥”表示已知下限。不同模型的分词方式和计费规则各异，合计只反映记录量，不能换算成订阅额度、账单或统一工作量。

| 来源 | 用户可授权的本地范围 | 计入依据 |
| --- | --- | --- |
| Codex 桌面端、CLI | `~/.codex/sessions/` 与 `~/.codex/archived_sessions/` 下的会话 `.jsonl`、`.jsonl.zst` | 优先使用逐响应的 `token_usage_record`，旧版本按可确认的累计差值处理 |
| Claude Code（含 CLI） | `~/.claude/projects/` 下的会话和子代理 `.jsonl` | 有效的 `assistant` 消息及其最终 `message.usage` |
| Google Antigravity App、IDE、CLI | `~/.gemini/` 下分别为 `antigravity`、`antigravity-ide`、`antigravity-cli`，默认来源包含会话日志、项目关联和原生计时。自选目录只读日志 | 有明确用量、格式已经核实的模型步骤，按客户端标注覆盖情况 |

## 会话与问答

应用默认打开实时趋势。总览和菜单栏默认跟随最近一次可识别的问答。每条用量先按响应标识去重，再按 **工具、会话、问答** 归集。一次问答从一次用户输入发起，可有多次模型请求和工具执行。记录时间只影响排序与速度计算，跨日也不会拆开问答。同一秒内不同会话、不同问答的记录独立核算。新记录只要属于同一问，就会补入相应明细。

| 来源 | 会话和问答边界 |
| --- | --- |
| Codex | 以 `session_meta` 的 `id` 区分实际线程，以 `turn_id` 关联该线程的任务、计时和响应。后台线程按已确认的归属并入主会话。新任务缺少标识时清除上一问的上下文。 |
| Claude Code | 按 `sessionId` 区分会话，优先使用[`promptId`](https://github.com/weirdgiraffe/claude-code-sessions-explorer/blob/main/docs/JSONL-SCHEMA.md)。缺失时使用用户输入的 `uuid`。工具返回、元数据和压缩摘要不另开一问。 |
| Antigravity | 以客户端目录和会话目录区分会话，以 [`USER_INPUT` 步骤](https://github.com/google-antigravity/antigravity-cli/issues/794)的 `step_index` 标记新问答。后续带明确用量的模型步骤计入该问。 |

无法取得会话标识时，Codex 和 Claude Code 使用日志文件名的本机加盐摘要作备用标识。缺少可靠问答边界的记录只计入会话和全局合计，页面单列未归属数量。逐问对比每组最多 8 问，切换组别只改变图中显示的问答。清除来源会移除相关会话和问答，解除对它们的固定选择。

### 会话标题

标题只用于总览显示。标题相同的会话仍按各自的标识分别统计。标题缺失或无法核对时显示工具名。标题不写入 TokenDock 索引，也不参与项目归组、问答划分、速度或费用计算。

| 来源 | 允许用于命名的字段 |
| --- | --- |
| Codex | 默认目录下按会话 ID 匹配 `session_index.jsonl` 中最后一条 `thread_name`。缺少时尝试只读查询 `state_5.sqlite` 的 `threads.title`。自选目录不访问这两个文件。 |
| Claude Code（含 CLI） | 只识别主会话日志里 `custom-title` 记录的 `customTitle` 和 `ai-title` 记录的 `aiTitle`。优先使用最近的手动标题，再用自动标题。增量游标只记录标题所在的字节位置和长度，重启后定位并重新核对记录。 |
| Antigravity | 默认目录开启「关联项目」时，在当前客户端内按已匹配的会话读取 `conversation_summaries.title`。关闭关联或选用自定义目录后不读取标题。 |

提取标题时跳过消息正文、摘要和预览。工具提供的标题本身仍可能包含提问中的文字。程序只在本机使用标题，来源暂停或清除后移除对应的内存缓存。

### 项目与会话

总览按**项目 → 会话 → 问答（模型）**浏览。参考 [CC Switch 的项目分组](https://github.com/farion1231/cc-switch/blob/fe60b3a3e416a7bfe624d1312fff8b90ef40726e/src/components/sessions/utils.ts#L218-L281)，同一工作目录下的不同工具可以放在一组。项目和组内会话都按最近活动排序，「未归属项目」排在最后。相同文件夹名、不同目录仍分组展示。Windows 盘符路径忽略大小写和分隔符差异。已有项目别名也用于导航。

- [Codex](https://github.com/farion1231/cc-switch/blob/fe60b3a3e416a7bfe624d1312fff8b90ef40726e/src-tauri/src/session_manager/providers/codex.rs#L2049-L2066) 使用主线程首个有效 `session_meta.payload.cwd`。形如 `Documents/Codex/YYYY-MM-DD/<目录>` 的独立聊天，按各自的 `Documents/Codex` 归入「Codex 聊天」。
- [Claude Code](https://github.com/farion1231/cc-switch/blob/fe60b3a3e416a7bfe624d1312fff8b90ef40726e/src-tauri/src/session_manager/providers/claude.rs#L285-L292) 使用用户输入或助手用量记录里的首个有效 `cwd`。只有明确的 `relocated` 事件更改归属，以最后一条有效的 `relocatedCwd` 为准。
- Antigravity 优先使用 transcript 中用户输入和可核算模型步骤的 `cwd`。开启「关联项目」后，可用同一会话唯一的本机工作区补齐空缺。缺少可靠的目录时保留在「未归属项目」。
- 缺少会话目录时，回退到最早一条带项目的前台记录。项目只决定会话在左侧的位置。会话内切换目录或模型不拆分问答，右侧每问列出实际记录的前台模型。项目统计仍按各条用量自身的工作目录汇总。
- 同一项目、同一工具、同一分钟内有多个会话时，列表显示本机短编号。短编号来自加盐摘要，不参与归组。

### Antigravity 项目关联

- 启用默认来源时，「关联项目」和「原生计时」默认开启，可在[来源页](images/native-enabled.png)独立切换。用户指定单个 `brain` 目录时只读取该文件夹下的会话日志。暂停来源会停止两项读取。
- [关联逻辑](../internal/index/gravity_projects.go)只查询本客户端已经收录用量的会话。按 `conversation_id` 在 `brain` 同级的 `conversation_summaries.db` 中匹配 `workspace_uris` 和可选的 `parent_conversation_id`。存在标题字段时同时读取该字段，跳过摘要和对话内容。只有唯一、有效的本机文件 URI 能用于补全项目。多个工作区、远端地址、重复键或与日志冲突的目录不会用于归组。
- 同一个完整目录下的不同工具共用项目标识。不同目录即使名称相同、属于同一个客户端项目，也会分组并显示本机短码。用户可在「项目 → 项目别名」把两个目录设置为同名，合并统计。关闭关联会移除派生关系，重新开启后可复用别名。
- 有独立提问的会话保留单独入口。没有提问的子任务只有在同一客户端、同一目录内能沿明确的父子关系找到主会话时才合并。父记录不存在、关联成环或层级超过 32 层时保留单独入口。缺少主问答标识的子任务只贡献会话用量和费用，不参与前台测速，不按时间猜测所属问答。
- [回归示例](../internal/index/gravity_projects_test.go)中，同一目录有 3 个 Codex 会话、2 个 Antigravity 主会话和 5 个子任务，总览列出 5 个会话。关联前后的总用量和预估费用一致。源记录未发生变化时，补齐或撤销工作区也能更新显示。
- 项目索引使用[只读文件系统](../internal/index/gravity_native.go)打开。存在稳定的 [SQLite WAL](https://www.sqlite.org/wal.html#read_only_databases) 时，允许一并读取最多 64 MiB 的写前日志，仅使用已提交的数据。读取前后校验文件身份、大小和修改时间，不创建共享内存文件。遇到写入冲突或不支持的结构会保留上次成功结果，等待下次扫描。

### Codex 审批与子任务

[Codex 线程元数据](https://github.com/openai/codex/blob/main/codex-rs/thread-store/src/types.rs)区分线程、共享会话和父线程。TokenDock 保留每个线程的独立去重标识和累计基线，在展示时按以下规则归组。

- 优先根据 `parent_thread_id`、旧版 `source.subagent.thread_spawn.parent_thread_id` 或明确的后台线程类型识别子任务。使用共享的 `session_id` 定位主会话，缺失时采用已知父线程。独立分叉的 `forked_from_id`、同名项目或相近时间都不会单独触发合并。
- 按 `root_turn_id` 查找主问答。普通子任务增加对应问答的用量和费用，用户仍只提了一问。总览和托盘的「其中后台」是用户总量的子集。生成速度只使用前台回复的计时。晚到的后台记录不会改变主问答的模型和排序。
- 仅将 Codex 来源中明确标记为 [`codex-auto-review`](https://github.com/openai/codex/blob/8b7448bd1489ccff187abb4d59a35809f9fd020d/codex-rs/model-provider/src/provider.rs#L98-L100) 的响应识别为自动审批。忽略大小写，兼容 `openai/` 前缀。审批计入总量、缓存命中率和模型、项目排名，可按模型筛选并展开趋势。审批不参与定价覆盖率和费用估算，不产生独立问题或生成速度样本。
- 主问答未确认时，普通子任务暂时只归入会话和全局。系统审批只关联已存在的会话，找不到所属会话时计入全局、工具和日期报表的总量。补齐关联后自动更新。重复副本可提供同一线程、同一轮次缺少的关联信息，响应本身仍只计一次。

[OpenAI 的说明](https://help.openai.com/en/articles/11369540-using-codex-with-your-chatgpt-plan)明确了使用 ChatGPT 账号登录时自动审批免费且不占套餐额度。TokenDock 不读取登录状态，分类只依据来源和明确的模型标识。[Claude Code 的审批](https://code.claude.com/docs/en/permission-modes)可以使用普通模型，企业版和 API 等场景的分类请求会计入用量。[Antigravity 的 Auto 模式](https://antigravity.google/docs/permissions/)也能自动评估命令。对这两种来源保留已有的可核算记录，不按模型名或后台身份推断费用减免。

## 速度口径

| 指标 | 计算与显示 |
| --- | --- |
| 生成速度 `tok/s` | 每问优先使用已完成回复的内容 Token 与对应生成时长。会话和全局按可用样本的总 Token 除以总生成秒数。仅有整轮耗时不足以计算生成速度。 |
| 响应速度 `tok/s` | 仅能确定请求总耗时时，显示「响应速度 · 含等待」。这组数据独立加权，当前范围有生成速度时优先展示生成速度。 |
| 首字等待 | Codex 取轮次自报的 `time_to_first_token_ms`，每个已完成前台问答最多计一次。Claude Code 取首个思考块起点与请求起点之差。Antigravity 取原生首字时长。多条样本显示算术平均，悬停可查看样本数。 |
| [预估费用](pricing.md) | 按去重后每条响应的模型与缓存明细查本地价表，再按所选范围相加。未定价记录仍计入用量，按天、工具、模型、项目或问答查看时都沿用该记录的金额。 |
| 实际用量 `tok` | 全部已知输入和输出。缺时长时仍保留用量，缺少输出则注明部分数据。没有相应用量记录时等待日志写入。 |

Codex 优先取正常完成事件的 `duration_ms`，也可用对应任务的开始和结束时间。Claude Code 用可识别的用户输入时间到最终停止响应时间。完整问答耗时可以包含工具执行与等待。耗时不足 100 毫秒、未完成、缺乏计时或用量尚不完整的问答不显示该时长。Antigravity 当前支持的日志只有步骤创建时间，无法可靠获得整轮完成耗时。缺少生成和请求计时时显示「未计时」，不会借用其他回答的生成速度。

会话与全局的多问统计在生成速度提示中说明有计时的问答数。一次问答即使产生多条有计时的回复也只算一问。每条可计时回复仍按各自时长参与加权。另在费用提示中列出已定价用量记录数。未归属问答的记录不增加问数，后台响应计入费用，不影响前台测速。

### 优先使用 Codex 的回复计时

[消息完成事件](https://github.com/openai/codex/blob/640a5d9e2442628656617620ff45059c2c2aacc2/codex-rs/protocol/src/protocol.rs#L2264-L2280)中的 `content_token_count` 是客户端提供的回复内容 Token 数，可能包括结尾标记。只接受 `event_msg → item_completed → AgentMessage`，按会话和问答配对。对同一问的可用记录，计算 `Σ content_token_count × 1000 ÷ Σ (completed_at_ms − started_at_ms)`。多条回复按时长加权。

- [消息开始和结束](https://github.com/openai/codex/blob/640a5d9e2442628656617620ff45059c2c2aacc2/codex-rs/core/src/session/mod.rs#L3343-L3443)只描述对应的回复。显示的是近似内容生成速度，不能据此还原逐 Token 到达时间。工具步骤、单独的推理记录和整轮等待时间不加入这个分母。
- 只接受正数计数和完整起止时间。应用排除耗时短于 100 毫秒、长于 24 小时，或完成时间比事件时间早超过 60 秒、晚超过 1 秒的样本。
- 优先按加盐的消息标识去重，缺少标识时按起止时间的加盐摘要去重。回复可能先于用量记录落盘。它只提供速度，输入、输出、缓存和今日合计均继续取自用量记录。
- 同一问的生成计时和用量可以先后写入，反复读取同一条记录不会增加总量。总览和托盘保留选中问答的读数，直到有新问答、用户切换或来源发生变化。

### Codex 输出片段与用量关联

部分日志有 `item_completed` 起止时间却没有回复内容计数。仅在同一轮里，连续的 `Reasoning`、`AgentMessage` 片段可与紧接着写入的逐响应记录匹配。相邻间隙和用量落盘延迟不得超过 1 秒。要求有回复片段，已知含推理的输出还须有对应的推理片段。旧格式累计差值须与当次用量相符。工具执行、错误和中止会使候选计时失效。同一问已有独立内容计时时，仍优先采用这些内容计时。

### 兼容只有轮次耗时的 Codex 日志

同一问缺少回复级计时时，每条符合条件的响应取输出 Token 数减一，再将总和除以首个 Token 到结束的总秒数。这会排除已经到达的首个 Token，可能包含推理输出。已匹配到回复计时的同一轮次不再重复估算。

[Codex 协议](https://github.com/openai/codex/blob/main/codex-rs/protocol/src/protocol.rs)中的 `duration_ms` 和 `time_to_first_token_ms` 都以轮次起点为基准，[完成事件](https://github.com/openai/codex/blob/main/codex-rs/core/src/tasks/mod.rs)可能覆盖多次模型请求。TokenDock 仅在下列条件同时成立时，用两者的差值估算生成时长。

- 记录包含同一轮的开始与完成事件，期间只有一次可识别的模型响应，输出多于 1 个 Token。若同时有逐响应记录、轮次合计或旧版差值，输入和输出必须相符。
- 没有识别到工具调用、中止、错误或上下文压缩。旧版仅有累计记录时，增量还需与本次用量相符。
- 两个毫秒值可用，首个 Token 在响应记录前到达。生成时长至少 100 毫秒。日志起止差与报告耗时的偏差、用量记录至完成的延迟均不得超过生成时长的 10%，上限为 1 秒。这是本应用的保守筛选规则。

符合条件的记录显示「估算」或 `≈`。菜单栏和托盘省去近似符号，采用浮窗或悬停提示说明估算性质。其余记录仍按可确认的用量计入总数。记录可能延后写入或只在请求完成时写入，应用无法逐 Token 观测模型，也不使用两条相邻日志的时间差、文件修改时间或导入速度估算生成时长。

### Claude Code 的两类时长

参考 [CC Switch 的本地请求关联](https://github.com/farion1231/cc-switch/blob/f89bd58e65d6d42c701d3aba29a3ffb59cd4ac61/src-tauri/src/services/session_usage.rs#L410-L518)。同一 `message.id` 的多个内容块只计一条回复。起点优先匹配 `requestRef` 对应的 `api-request.id`，也可沿 `parentUuid` 回到用户消息、工具结果或重试，跳过附件。两种时间都有时选较晚者。缺失第一块、关联不明、未完成或出现错误时放弃该次估算。只缓存有限数量的摘要和数字。

- 首块类型为 `thinking` 且有有效 `thinkingDurationMs` 时，用首块结束时间减去思考时长，估计首次输出时刻。生成速度等于整条回复的输出量除以从首块开始到末块结束的秒数。思考输出可能包含在内。
- 若只能得到请求至末块结束的总时长，至少要有 200 个输出 Token、耗时 1 秒至 1 小时、速度不超过 10,000 tok/s，才纳入含等待的响应速度。该值不参与生成速度均值。
- 例子见[计时测试](../internal/usage/claude_clock_test.go)。一条请求等待 0.5 秒，思考与回复持续 4 秒，输出 240 个 Token，生成速度为 60 tok/s。

### Antigravity 原生计时

用量始终来自 transcript。默认来源的原生计时功能按客户端和会话定位同级的 `conversations/<会话>.db`，仅向 [SQLite 只读文件系统](../internal/index/gravity_native.go) 暴露一个已核对的文件句柄。拒绝链接、非本机目录和活动中的写入日志。不会遍历其他数据库、生成辅助文件或调用客户端服务。

1. 仅为 `source=MODEL` 且 `status=DONE` 的 `PLANNER_RESPONSE` 查询对应的 `steps.metadata`。核对步骤序号、创建时间、输入和输出，以及日志已有的缓存读取量。
2. 参考 [CC Switch 对原生时长字段的说明](https://github.com/farion1231/cc-switch/blob/f89bd58e65d6d42c701d3aba29a3ffb59cd4ac61/src-tauri/src/services/session_usage_agy/native_models.rs#L51-L75)，沿生成引用提取 `gen_metadata.data` 中的首字等待和流式时长。流式时长从首个 Token 到达后开始，按 `(输出量 − 1) ÷ 流式秒数` 估算。输出量和费用始终取自已去重的会话日志。
3. 无法匹配、时长异常或格式未知的步骤只保留已确认的用量。若文件正在写入，保留上次可用的计时并等待后续核对。数据库晚到或变化时只更新计时。关闭计时会删除关联序号、同步进度和该来源的计时数据。

**样本筛选**　新增的 Codex 片段、Claude 思考块和 Antigravity 流式计时要求输出至少 2 个 Token、生成时长在 100 毫秒至 1 小时之间，且按输出量计算不超过 1,500 tok/s。这是 TokenDock 用来过滤极短写入与异常样本的规则。各客户端对输出和推理的定义不同，比较速度时应尽量使用同一工具和模型。

### 独立的时间趋势

「趋势」中的实时图按事件时间归入本地钟表分钟。例如 17:21 的点从 17:21:00 开始，到 17:22:00 前结束。显示本分钟和前 14 分钟。实时趋势右侧显示今日的 Token 总量，点击可按小时查看从本地零点到当前时刻的累计曲线。

Codex 的独立消息计时按消息完成时间归入速度图。Antigravity 的计时跟随步骤日志的 `created_at`（缺少时用 `timestamp`）。例如 17:21 创建的步骤在 17:22 才写完并匹配上计时，速度会补到 17:21。应用监听会话日志的变化。若只有原生计时库晚到，下一次文件变动触发的扫描、每分钟的定期核对或手动刷新都会重试。生成与用量可能落在不同分钟，按问查看时仍属同一问。

- 普通刷新不会移动整分钟的分界。当前点会继续累计，迟到或修正的日志会更新对应的历史点。整分钟到来时，应用只移动内存中的趋势窗口。
- 来源可用时，没有消耗和计时回复的分钟在生成速度图上回到零线。连续空闲时沿零线延伸到本分钟。这个显示值不计入任何生成速度平均值。若已有计时回复但今天还没有用量记录，仍展示测速结果，总量标「待记录」。
- 有用量但缺少生成计时的分钟用[空心点](images/connected.png)连接。中间缺测点的位置由两侧相邻点确定，首尾缺测则沿用最近一侧的高度。此处理只影响绘图，悬停时可查看缺测原因或单独的响应速度。生成速度和响应速度不共用一条线。仅在整个窗口都没有生成速度样本时，才画含等待的响应速度。只有趋势页允许显示上一次有计时的分钟，并标注「上次」和具体时刻。近 15 分钟无可用计时时，若当天有记录，主图展示今日累计。
- 「今日」展示每小时的用量，近 7 天和近 30 天按自然日汇总。日期没有用量记录时，随相邻日期一起绘制[连续曲线](images/daily-project.png)，该日落在零线。悬停区分[没有记录](images/daily-missing.png)与[明确写入零](images/daily-zero.png)。
- 暂停后，该来源退出会话、托盘和生成速度趋势。已保存用量仍纳入日期统计。总览不使用历史页的筛选条件。

### 从 0.4.0 升级

使用默认来源时，首次升级会自动开启新增的项目关联。原有计时设置保持不变。0.4.0 未区分从未开启和主动关闭，因此两者均保留关闭状态。之后暂停、继续和重启都沿用用户选择。清除来源后重新开启默认来源时两项均打开。

### 从 0.3.x 升级

可直接打开原有报表。对文件指纹一致、会话归属已整理的日志，后台仅补充计时和读取进度。Antigravity 默认来源会同时启用项目关联和原生计时。选定的单个目录仍只读日志。暂停的来源在恢复后再处理。

### 从 0.2.x 升级

首次启动会在本机整理已开启来源的项目归属和诊断信息。没有旧告警且未变化的单线程 Codex 普通文件，如果首行、文件指纹和游标一致，可沿用原有用量。需要补齐关联的旧后台线程、旧告警、分叉、混合线程及压缩归档会重新解析。Claude Code 和 Antigravity 重新提取会话目录。暂停的来源在恢复后处理。升级不清空用户授权和项目别名。

### 从 0.1.x 升级

升级保留已授权的目录和项目别名。旧索引缺少问答归属和较早的回复计时，因此首次打开会在本机逐个重新索引已开启来源的日志，包括压缩归档。暂停的来源等到恢复时处理。每个文件的替换都在事务内进行，失败时保留上次成功结果。之后保留已索引回答的计时数据，供用户回看旧问答，清除对应来源时一并删除。

## 分来源规则

### Codex

- [Codex 的记录逻辑](https://github.com/openai/codex/blob/main/codex-rs/core/src/state/session.rs)同时维护本次用量、轮次累计和线程累计。使用本次 `usage`，按来源和 `response_id` 去重。存档、压缩副本、分叉继承的相同响应不重复计入。独立子代理的新响应单独计入。
- 只有旧版 `token_count` 的区间，用同一线程连续有效的 `total_token_usage` 做差。重复快照增量为零。确认从零开始才计首个累计值。遇到分叉首条快照或计数回退时，只建立新的累计起点。与逐响应记录重叠的区间只保留逐响应记录。
- [缓存命中属于输入](https://github.com/openai/codex/blob/main/codex-rs/tui/src/token_usage.rs)，[推理属于输出](https://developers.openai.com/api/docs/guides/reasoning/)。不要叠加 `last_token_usage`、上下文长度、缓存和推理明细。历史文件按 [Codex 压缩格式](https://github.com/openai/codex/blob/main/codex-rs/rollout/src/compression.rs)流式读取，不向原目录解压。

#### 如何理解来源页的记录数

[来源页](images/source-notes.png)显示的是日志记录条数。每个文件按读取进度保存分类计数，替换或清除文件索引时同步更新。以下三类记录单独列出，不能用这些数量推算遗漏的问答或 Token。

| 提示 | 处理 |
| --- | --- |
| 分叉起点 | 继承的累计值可能含原会话历史，跳过首个累计值以防重算。 |
| 计数回退 | 输入或输出累计值变小后，以新值为起点。回退处无法确认的增量不补估，实际用量可能更高。 |
| 超长非用量记录 | 超过 12 MiB 的行只检查开头最多 2 KiB 的外层类型。明确的 `compacted` 与 `response_item` 不含本工具核算的用量事件。 |

不能确认类型的超长记录、损坏的用量字段等仍保留「无法核算」提示，详情可见[分类测试](../internal/index/diagnostics_test.go)。

### Claude Code

- `claude` 命令行写入的[本机会话](https://code.claude.com/docs/en/how-claude-code-works)统一归到 Claude Code。若设置了 [`CLAUDE_CONFIG_DIR`](https://code.claude.com/docs/en/env-vars)，开启来源时可选择该目录下的 `projects` 文件夹。应用只扫描已授权目录。使用 [`--no-session-persistence`](https://code.claude.com/docs/en/cli-reference) 等方式未保存到本机的会话无法统计。
- [Claude Code 会话文件](https://code.claude.com/docs/en/how-claude-code-works)也包含用户输入、代码和工具结果。只从结构化字段提取统计信息。按 `message.id` 识别同一响应，缺失时使用 `requestId`，跨工具分块、重放、主会话和子会话去重。
- 同一响应的[中间记录可能早于完整记录](https://github.com/ccusage/ccusage/issues/888)。优先使用有输出和停止原因的记录，再按时间和输出量选择。缺少输出时保留已知输入并标明部分统计。若以后兼容 [SDK 导出](https://code.claude.com/docs/en/agent-sdk/cost-tracking)，须单独处理逐步输出占位值和最终汇总。
- 依照 [Anthropic 缓存口径](https://platform.claude.com/docs/en/build-with-claude/prompt-caching)，输入总量为 `input_tokens`、`cache_read_input_tokens` 和 `cache_creation_input_tokens` 之和。缓存写入的细分时长不再加一次。

### Google Antigravity

- 三个客户端分别匹配 `brain/<会话>/.system_generated/logs/` 下的 `transcript.jsonl` 与 `transcript_full.jsonl`。仅参考官方文档中的[路径定义](https://antigravity.google/docs/hooks/?tab=ide)和[日志格式变动](https://antigravity.google/docs/changelog/)，不注册 Hook。按客户端目录、会话和 `step_index` 去重，同一步两份日志只取一份。当前识别状态为 `DONE` 且有明确输入和输出的 `PLANNER_RESPONSE` 和 `CHECKPOINT` 步骤。缺少目录时按[项目关联规则](#antigravity-项目关联)补全，缺少模型时显示「未知模型」。
- [社区公开的脱敏样例](https://github.com/google-antigravity/antigravity-cli/issues/1533)包含已完成的 `PLANNER_RESPONSE` 步骤。部分版本的[本地记录](https://github.com/yetone/magpie/blob/main/internal/sessions/calls_agy.go)将新输入和缓存读取分列，此时两者相加得到输入总量。只有能确认语义的格式才采用这条公式，不能仅凭字段名判断。
- [官方 CLI 结构化输出](https://antigravity.google/docs/cli/headless/)的示例有独立的 `total_tokens`。若以后支持用户自行保存的这类文件，按其字段定义单独解析，同次调用的步骤与最终汇总不能相加。TokenDock 不启动 CLI，也不轮询[额度查询](https://antigravity.google/docs/cli/commands/usage/)。
- [官方仓库协作者的说明](https://github.com/google-antigravity/antigravity-cli/issues/2053#issuecomment-7276575602)指出，被动读取已有会话文件可留在本机，内部日志格式没有稳定性承诺。仅有上下文占用、积分、额度百分比或无 Token 字段时，显示“没有可核算的用量”。本机数据库匹配仅补充项目、父会话、标题和计时，不通过数据库或语言服务器补用量。

## 授权、归属与增量更新

1. **先选来源，再扫描**。限定用户选择的目录和文件模式。历史量大时先读近期记录，后台补齐旧文件。按记录时间归属日期，不能按文件修改时间划分。时间统一存为 UTC，按用户时区生成自然日，切换时区后重新聚合。
2. **按工作目录归属项目**。优先使用记录中已有的工作目录及用户指定的目录映射，不扫描代码库。以本机加盐的路径摘要区分同名目录，允许手动合并多个工作树。缺少信息时保留“未归属项目”或“未知模型”，不从对话猜测项目名。Antigravity 使用 Claude 模型时，工具仍为 Antigravity。
3. **记录与进度同时提交**。授权目录保存在本机设置中。统计库仅保存时间、可用的生成时长和整轮耗时、来源、模型、项目标识与别名、会话与问答和去重标识的加盐摘要、计数、解析版本、文件标识摘要和读取进度。项目关联开启期间另存用于归组的项目名和加盐标识摘要。原生计时开启期间另存步骤序号和核对所需的计数及文件状态。普通文件从上次完整行继续，半行等待写完。压缩文件未变化直接跳过，有变化则流式重读并去重。文件替换或截断须重新核对旧记录，避免只追加不纠正。
4. **监听失效仍可恢复**。优先监听活跃目录。启动、唤醒和定期校验时核对授权范围内的文件清单，达到监听上限时改用低频检查。暂停即停止读取。清除来源时同时移除派生记录、进度和授权设置，避免随后自动重建。

## 核算样例

[后台归组测试](../internal/index/links_test.go)用 6 个主问答、5 个普通后台线程和 1 份重复归档验证归属。每个主问答使用 120 个 Token，38 条后台响应各使用 30 个 Token。结果为 1 个会话、6 次问答、共 1,860 个 Token，其中后台 1,140 个。另一组测试先导入审批与归档，再导入 120 个用户 Token 并追加审批。审批量从 1,020 增至 3,040，合计从 1,140 增至 3,160，参与估价的用量保持 120。

下列均为合成样例。对应测试覆盖[会话与问答](../internal/index/activity_test.go)、[增量与全量对照](../internal/index/report_test.go)、[跨窗口选择](../internal/desktop/activity_test.go)、[滚动保持](../internal/desktop/scroll_test.go)、[解析](../internal/usage/parse_test.go)、[索引](../internal/index/scan_test.go)、[增量核算](../internal/index/accounting_test.go)、[固定分钟](../internal/usage/rate_test.go)、[回复计时](../internal/usage/message_test.go)、[计时补读与去重](../internal/index/messages_test.go)、[断点恢复](../internal/index/recent_test.go)、[按日连续绘图](../internal/desktop/trend_test.go)与[分档计价](../internal/usage/pricing_test.go)。

| 场景 | 期望结果 |
| --- | --- |
| 同一问中，Codex 先后完成 120 个 Token 的回复和 30 个 Token 的回复，分别耗时 2 秒和 1 秒，中间有工具调用 | 生成速度约为 `(120 + 30) ÷ (2 + 1) = 50 tok/s`，用量总数不因回复计时增加 |
| 一问中没有回复级计时，仅有一次符合条件的 Codex 响应。输入 1900，输出 81，轮次耗时 2500 毫秒，首个 Token 用时 500 毫秒 | 生成速度约为 `(81 − 1) ÷ 2 = 40 tok/s`，总量为 1,981，完整问答耗时 2.5 秒 |
| 同样的输入、输出和轮次耗时，但没有首个 Token 的时间 | 总量仍为 1,981。可显示整轮耗时，生成速度留空 |
| 同一问分两次写入 120 和 220 个 Token，完整问答耗时 120 秒，期间有工具调用 | 总量 340，完整耗时 2 分钟。即使 50 天后查看仍为一问 |
| Codex 一次输入 100，含缓存 70，输出 20，含推理 8 | 共 120。归档和压缩后重读仍为 120 |
| Codex 从零开始的累计序列为 100、100、160，最后一次发生在次日 | 首日 100，次日 60。缺少起点时标明历史不完整 |
| Claude Code 同一响应先写输出 2，最终为 12。新输入 10、读缓存 40、写缓存 5 | 最终共 67，仅算一个响应 |
| Antigravity 已验证分列格式中新输入 10、读缓存 90、输出 8，两份日志各写了一次 | 共 108。同样数值若格式语义无法确定，则标为未核实 |
| 同一项目有上述三条独立响应，分别为 120、67 和 108。其中 Antigravity 也使用 Claude 模型 | 项目合计 295。按工具拆分仍是三条，按模型筛选不能把 Antigravity 再计入 Claude Code |
| 只有额度剩余 65%，或者某来源没有使用量字段 | 不折算 Token，合计注明缺少该来源 |
| 首次扫描中断、重复启动、文件最后一行未写完 | 恢复后与同一批完整记录的一次性核算相等，不会重复或漏掉最后一行 |
