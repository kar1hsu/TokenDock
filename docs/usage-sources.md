# TokenDock 本地数据来源与统计口径

本页记录 [TokenDock](../README.md) 0.1.2 的本地采集规则。列出的目录供用户选择，格式依据公开资料整理，用合成日志验证。下文的 `~` 指当前用户的主目录，Windows 通常为 `%USERPROFILE%`。自定义目录需要单独授权。

## 统一统计口径

**面板显示本机已记录的 Token 总量，包含缓存命中的输入。** 每次模型响应只计一次。输入总量加输出总量得到处理量，缓存读写和推理作为其中的明细展示。缓存命中率按缓存读取量除以输入量计算。缺失可选明细时用“—”表示，只有部分记录提供了明细时用“≥”表示已知下限。不同模型的分词方式和计费规则各异，合计只反映记录量，不能换算成订阅额度、账单或统一工作量。

| 来源 | 用户可授权的本地范围 | 计入依据 |
| --- | --- | --- |
| Codex 桌面端、CLI | `~/.codex/sessions/` 与 `~/.codex/archived_sessions/` 下的会话 `.jsonl`、`.jsonl.zst` | 优先使用逐响应的 `token_usage_record`，旧版本按可确认的累计差值处理 |
| Claude Code | `~/.claude/projects/` 下的会话和子代理 `.jsonl` | 有效的 `assistant` 消息及其最终 `message.usage` |
| Google Antigravity App、IDE、CLI | `~/.gemini/` 下分别为 `antigravity`、`antigravity-ide`、`antigravity-cli`，只匹配下文的会话日志 | 有明确用量、格式已经核实的模型步骤，按客户端标注覆盖情况 |

## 速度口径

「实时」采用日志内记录的事件时间。当前值覆盖过去 60 秒，左端开放、右端闭合，趋势图向前展示 15 个连续的 60 秒窗口。各窗口均使用同一套来源授权、去重和筛选规则。日期分界不截断速度窗口，今日用量仍从本地零点开始计算。

| 指标 | 计算与显示 |
| --- | --- |
| 生成速度 `tok/s` | 优先按已完成回复的内容 Token 总数除以对应总秒数。只有缺少这种计时时，才尝试用单次响应的轮次耗时估算。 |
| 消耗速度 `tok/min` | 窗口内的输入加输出。含缓存读取，部分输出缺失时只计已知值，注明数据不完整。可用来源在该分钟没有新记录时为 0。 |

### 优先使用 Codex 的回复计时

[消息完成事件](https://github.com/openai/codex/blob/640a5d9e2442628656617620ff45059c2c2aacc2/codex-rs/protocol/src/protocol.rs#L2264-L2280)中的 `content_token_count` 是客户端提供的回复内容 Token 数，可能包括结尾标记。只接受 `event_msg → item_completed → AgentMessage`，按 `completed_at_ms` 分配时间窗口。对同一筛选范围内的每个窗口，计算 `Σ content_token_count × 1000 ÷ Σ (completed_at_ms − started_at_ms)`。多条回复按时长加权。

- [消息开始和结束](https://github.com/openai/codex/blob/640a5d9e2442628656617620ff45059c2c2aacc2/codex-rs/core/src/session/mod.rs#L3343-L3443)只描述对应的回复。显示的是近似内容生成速度，不能据此还原逐 Token 到达时间。工具步骤、单独的推理记录和整轮等待时间不加入这个分母。
- 只接受正数计数和完整起止时间。应用排除耗时短于 100 毫秒、长于 24 小时，或完成时间比事件时间早超过 60 秒、晚超过 1 秒的样本。
- 优先按加盐的消息标识去重，缺少标识时按起止时间的加盐摘要去重。回复可能先于用量记录落盘。它只提供速度，输入、输出、缓存和今日合计均继续取自用量记录。
- 最近 60 秒没有生成速度时，菜单栏收起该读数。浮窗和总览可显示近 15 分钟内最后一个有计时的窗口，附「几分钟前」。这条旧读数不进入当前分钟的统计。

### 兼容只有轮次耗时的 Codex 日志

窗口内缺少回复级计时时，每条符合条件的响应取输出 Token 数减一，再将总和除以首个 Token 到结束的总秒数。这会排除已经到达的首个 Token，可能包含推理输出。已匹配到回复计时的同一轮次不再重复估算。

[Codex 协议](https://github.com/openai/codex/blob/main/codex-rs/protocol/src/protocol.rs)中的 `duration_ms` 和 `time_to_first_token_ms` 都以轮次起点为基准，[完成事件](https://github.com/openai/codex/blob/main/codex-rs/core/src/tasks/mod.rs)可能覆盖多次模型请求。TokenDock 仅在下列条件同时成立时，用两者的差值估算生成时长。

- 记录包含同一轮的开始与完成事件，期间只有一次可识别的模型响应，输出多于 1 个 Token。若同时有逐响应记录、轮次合计或旧版差值，输入和输出必须相符。
- 没有识别到工具调用、中止、错误或上下文压缩。旧版仅有累计记录时，增量还需与本次用量相符。
- 两个毫秒值可用，首个 Token 在响应记录前到达。生成时长至少 100 毫秒。日志起止差与报告耗时的偏差、用量记录至完成的延迟均不得超过生成时长的 10%，上限为 1 秒。这是本应用的保守筛选规则。

符合条件的记录显示「估算」或 `≈`。其余记录仍按可确认的用量参与消耗速度。当前支持的 Claude Code 和 Antigravity 格式只计算消耗速度。记录可能延后写入或只在请求完成时写入，应用无法逐 Token 观测模型，也不使用两条相邻日志的时间差、文件修改时间或导入速度估算生成时长。

开启来源时只读本机已有文件。暂停后该来源立即退出速度统计，已保存的用量仍计入历史。程序在内存中按记录过期时间更新速度，不逐秒扫描目录。新增的回复计时只写入近期样本，后续 Codex 扫描会清理超过 15 分钟的计时，已核算用量不受影响。

0.1.0 和 0.1.1 的索引可原位升级。只对近 15 分钟活跃且仍能安全续读的旧版 Codex 普通日志补查末尾最多 16 MiB 的计时。跳过开头的半行，不因补查重新计入用量。旧压缩归档和长时间未修改的文件无需为本次升级全部重读。

## 分来源规则

### Codex

- [Codex 的记录逻辑](https://github.com/openai/codex/blob/main/codex-rs/core/src/state/session.rs)同时维护本次用量、轮次累计和线程累计。使用本次 `usage`，按来源和 `response_id` 去重。存档、压缩副本、分叉继承的相同响应不重复计入。独立子代理的新响应单独计入。
- 只有旧版 `token_count` 的区间，用同一会话连续有效的 `total_token_usage` 做差。重复快照增量为零。确认从零开始才计首个累计值。计数回退、缺少基线或继承关系不清时，重新建基线并提示缺口。与逐响应记录重叠的区间只保留逐响应记录。
- [缓存命中属于输入](https://github.com/openai/codex/blob/main/codex-rs/tui/src/token_usage.rs)，[推理属于输出](https://developers.openai.com/api/docs/guides/reasoning/)。不要叠加 `last_token_usage`、上下文长度、缓存和推理明细。历史文件按 [Codex 压缩格式](https://github.com/openai/codex/blob/main/codex-rs/rollout/src/compression.rs)流式读取，不向原目录解压。

### Claude Code

- [Claude Code 会话文件](https://code.claude.com/docs/en/how-claude-code-works)也包含用户输入、代码和工具结果。只从结构化字段提取统计信息。按 `message.id` 识别同一响应，缺失时使用 `requestId`，跨工具分块、重放、主会话和子会话去重。
- 同一响应的[中间记录可能早于完整记录](https://github.com/ccusage/ccusage/issues/888)。优先使用有输出和停止原因的记录，再按时间和输出量选择。缺少输出时保留已知输入并标明部分统计。若以后兼容 [SDK 导出](https://code.claude.com/docs/en/agent-sdk/cost-tracking)，须单独处理逐步输出占位值和最终汇总。
- 依照 [Anthropic 缓存口径](https://platform.claude.com/docs/en/build-with-claude/prompt-caching)，输入总量为 `input_tokens`、`cache_read_input_tokens` 和 `cache_creation_input_tokens` 之和。缓存写入的细分时长不再加一次。

### Google Antigravity

- 三个客户端分别匹配 `brain/<会话>/.system_generated/logs/` 下的 `transcript.jsonl` 与 `transcript_full.jsonl`。仅参考官方文档中的[路径定义](https://antigravity.google/docs/hooks/?tab=ide)和[日志格式变动](https://antigravity.google/docs/changelog/)，不注册 Hook。按客户端目录、会话和 `step_index` 去重，同一步两份日志只取一份。当前识别状态为 `DONE` 且有明确输入和输出的 `PLANNER_RESPONSE` 和 `CHECKPOINT` 步骤。日志中没有工作目录或模型时保留未归属状态。
- [社区公开的脱敏样例](https://github.com/google-antigravity/antigravity-cli/issues/1533)包含已完成的 `PLANNER_RESPONSE` 步骤。部分版本的[本地记录](https://github.com/yetone/magpie/blob/main/internal/sessions/calls_agy.go)将新输入和缓存读取分列，此时两者相加得到输入总量。只有能确认语义的格式才采用这条公式，不能仅凭字段名判断。
- [官方 CLI 结构化输出](https://antigravity.google/docs/cli/headless/)的示例有独立的 `total_tokens`。若以后支持用户自行保存的这类文件，按其字段定义单独解析，同次调用的步骤与最终汇总不能相加。TokenDock 不启动 CLI，也不轮询[额度查询](https://antigravity.google/docs/cli/commands/usage/)。
- [官方仓库协作者的说明](https://github.com/google-antigravity/antigravity-cli/issues/2053#issuecomment-7276575602)指出，被动读取已有会话文件可留在本机，内部日志格式没有稳定性承诺。仅有上下文占用、积分、额度百分比或无 Token 字段时，显示“没有可核算的用量”。不读取内部数据库或连接语言服务器补数。

## 授权、归属与增量更新

1. **先选来源，再扫描**。限定用户选择的目录和文件模式。历史量大时先读近期记录，后台补齐旧文件。按记录时间归属日期，不能按文件修改时间划分。时间统一存为 UTC，按用户时区生成自然日，切换时区后重新聚合。
2. **按工作目录归属项目**。优先使用记录中已有的工作目录及用户指定的目录映射，不扫描代码库。以本机加盐的路径摘要区分同名目录，允许手动合并多个工作树。缺少信息时保留“未归属项目”或“未知模型”，不从对话猜测项目名。Antigravity 使用 Claude 模型时，工具仍为 Antigravity。
3. **记录与进度同时提交**。授权目录保存在本机设置中。统计库仅保存时间、可用的生成时长、来源、模型、项目标识与别名、去重标识摘要、计数、解析版本、文件标识摘要和读取进度。普通文件从上次完整行继续，半行等待写完。压缩文件未变化直接跳过，有变化则流式重读并去重。文件替换或截断须重新核对旧记录，避免只追加不纠正。
4. **监听失效仍可恢复**。优先监听活跃目录。启动、唤醒和定期校验时核对授权范围内的文件清单，达到监听上限时改用低频检查。暂停即停止读取。清除来源时同时移除派生记录、进度和授权设置，避免随后自动重建。

## 核算样例

下列均为合成样例。对应测试覆盖[解析](../internal/usage/parse_test.go)、[索引](../internal/index/scan_test.go)、[增量核算](../internal/index/accounting_test.go)、[速度窗口](../internal/usage/rate_test.go)、[回复计时](../internal/usage/message_test.go)、[计时补读与去重](../internal/index/messages_test.go)与[断点恢复](../internal/index/recent_test.go)。

| 场景 | 期望结果 |
| --- | --- |
| 同一分钟内，Codex 先后完成 120 个 Token 的回复和 30 个 Token 的回复，分别耗时 2 秒和 1 秒，中间有工具调用 | 生成速度约为 `(120 + 30) ÷ (2 + 1) = 50 tok/s`，用量总数不因回复计时增加 |
| 最近 60 秒没有回复级计时，仅有一次符合条件的 Codex 响应。输入 1900，输出 81，轮次耗时 2500 毫秒，首个 Token 用时 500 毫秒 | 生成速度约为 `(81 − 1) ÷ 2 = 40 tok/s`，消耗速度为 `1981 tok/min` |
| 同样的输入、输出和轮次耗时，但没有首个 Token 的时间 | 优先显示 `1981 tok/min`。生成速度留空 |
| Codex 一次输入 100，含缓存 70，输出 20，含推理 8 | 共 120。归档和压缩后重读仍为 120 |
| Codex 从零开始的累计序列为 100、100、160，最后一次发生在次日 | 首日 100，次日 60。缺少起点时标明历史不完整 |
| Claude Code 同一响应先写输出 2，最终为 12。新输入 10、读缓存 40、写缓存 5 | 最终共 67，仅算一个响应 |
| Antigravity 已验证分列格式中新输入 10、读缓存 90、输出 8，两份日志各写了一次 | 共 108。同样数值若格式语义无法确定，则标为未核实 |
| 同一项目有上述三条独立响应，分别为 120、67 和 108。其中 Antigravity 也使用 Claude 模型 | 项目合计 295。按工具拆分仍是三条，按模型筛选不能把 Antigravity 再计入 Claude Code |
| 只有额度剩余 65%，或者某来源没有使用量字段 | 不折算 Token，合计注明缺少该来源 |
| 首次扫描中断、重复启动、文件最后一行未写完 | 恢复后与同一批完整记录的一次性核算相等，不会重复或漏掉最后一行 |
