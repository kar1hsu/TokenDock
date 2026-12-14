# 预估费用

TokenDock 将本机记录的文本用量换算成标准 API 价格，单位为美元。金额适合比较问答、项目和模型。订阅已包含的用量、实际折扣与账户余额以服务商账单为准。[Claude Code 的费用说明](https://code.claude.com/docs/en/costs)也区分按公开价估算的会话金额与订阅计费。

**本地价表日期为 2026-12-12。** 价表随应用发布。运行时不查询网络、不读取账单或登录凭据。历史记录采用同一份快照，升级价表后金额可能改变。全部型号和单价以[程序内的价表](../internal/usage/pricing.go)为准。

## 怎么读金额

| 显示 | 含义 |
| --- | --- |
| `$3.57` | 匹配到价格的估算值。悬停可查每项金额、已定价记录数及价表日期。 |
| `$3.57*` | 仅部分用量可定价，或有响应缺少完整用量。提示说明缺了几条或缺什么。 |
| 「未定价」或「—」 | 没有匹配价格、用量尚未到达或金额超出可计算范围。已有 Token 仍计入总量。 |
| `$0.00` | 有定价和用量记录，算出的金额确实为零。非零小额保留至小数点后四位，低于此精度显示 `<$0.0001`。 |

已定价记录数按去重后的用量记录统计。一问可以包含多个模型和多个后台任务，同一条记录只计一次。计时专用的消息不计入用量和费用。未归属到某一问的记录只在可确认的上层范围汇总。工具、模型、项目与日期筛选会同时改变用量和费用。暂停来源后，日期报表仍保留原来的用量和费用。

Codex 的 [自动审批记录](usage-sources.md#codex-审批与子任务) 在汇总时单列。它们不参与费用估算和定价覆盖率，也不会单独触发 `*`。其他缺少价格的用户记录仍保留 Token 并按上表标注。

## 计算顺序

1. 先按[各来源规则](usage-sources.md#分来源规则)去重，统一输入与输出。缓存读取、缓存写入都包含在输入内，推理包含在输出内。
2. 查找这条记录的模型和价格档位。按输入总量（含缓存）选择长上下文价格，不用整天或整个项目的 Token 之和选档。
3. 普通输入量为 `输入总量 − 缓存读取 − 缓存写入`。把四项各自乘以相应的每百万 Token 美元单价，相加后除以 1,000,000。没有单独写入价时，写入按普通输入计。
4. 金额用十亿分之一美元的整数累加，显示时才舍入。各分项单独显示时可能有尾差。先汇总不同模型的 Token 再套一个平均单价会掩盖缓存价格与档位差异。

## 核算示例

以 [GPT-5.3-Codex](https://developers.openai.com/api/docs/models/gpt-5.3-codex) 为例，输入总量 10,000，其中缓存读取 8,000、缓存写入 0。输出 1,000，其中包含推理 600。总量为 11,000，预估为 **$0.0189**。

| 计费项 | Token | 美元 / 百万 Token | 金额 |
| --- | ---: | ---: | ---: |
| 普通输入 | 2,000 | 1.75 | $0.0035 |
| 缓存读取 | 8,000 | 0.175 | $0.0014 |
| 输出（含推理） | 1,000 | 14 | $0.0140 |

若同一问另有一条模型未知、用量为 500 的记录，总量变为 11,500，费用显示为 `$0.0189*`，定价覆盖为 1 / 2 条。

## 数据来源和假设

| 来源 | 适用范围与限制 |
| --- | --- |
| [OpenAI 标准价](https://developers.openai.com/api/docs/pricing/)与各模型说明 | GPT-6 系列按公开的文本和短时缓存写入价估算，例如 [GPT-6.3 Astra](https://developers.openai.com/api/docs/models/gpt-6.3-astra)、[GPT-6.2 Astra](https://developers.openai.com/api/docs/models/gpt-6.2-astra)、[GPT-6.2 Sol](https://developers.openai.com/api/docs/models/gpt-6.2-sol)。内置有长上下文档位的型号在单条输入超过 272,000 时，输入及缓存按 2 倍、输出按 1.5 倍计。[GPT-5.4](https://developers.openai.com/api/docs/models/gpt-5.4) 和 [GPT-5.5](https://developers.openai.com/api/docs/models/gpt-5.5) 的说明涉及整个计费会话，当前仅按单条输入判断，长会话可能低估。 |
| [Anthropic 模型与缓存价](https://platform.claude.com/docs/en/about-claude/pricing) | 支持价表列出的 Claude 型号。未区分缓存有效期，缓存写入按 5 分钟一档估算。Haiku 5.5 在输入超过 100,000 时切换档位。 |
| [Gemini Developer API](https://ai.google.dev/gemini-api/docs/pricing)与[Google Cloud 价格](https://cloud.google.com/vertex-ai/generative-ai/pricing) | 采用文本标准价。Gemini 3.1 Pro 和 2.5 Pro 在输入超过 200,000 时切换档位。Gemini 3.8 Flash、3.6 Flash 使用截至 2026-12-31 的优惠价。旧版 Gemini 3 Pro 使用[已停用型号的历史价格](https://lmprices.com/google/gemini-3-pro-preview)。 |

- 仅匹配价表中的模型、已知前缀、日期后缀和部分推理档位。参考 [CC Switch 的 Antigravity 说明](https://github.com/farion1231/cc-switch/blob/main/docs/user-manual/zh/4-proxy/4.4-usage.md)，`gemini-4-hydrogen-tiered` 及已知档位按 Hydrogen 计。保留日志里的原模型名。只有调度器名称时无法确定实际执行模型，保持未定价。
- 缺少缓存读取明细时，未细分的输入按普通输入计，可能高估。缺少写入有效期时采用短时价，可能低估。旧日志按可确认的累计差值计量，若一条差值跨多次调用，模型归属与价格档位可能有偏差。
- 不计算图片、音频、缓存存储时长、联网或工具附加费。未计入地区、服务档位、批量、协议价、订阅和税费差异。后台任务为本地识别的子任务，不能据此推断适用了服务商的后台折扣。
- 测试覆盖[价格与档位](../internal/usage/pricing_test.go)、[去重与重放](../internal/index/accounting_test.go)、[范围切换、未定价和金额格式](../internal/desktop/cost_test.go)。
