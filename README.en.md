<p align="center">
  <img src="resources/icon.png" width="88" height="88" alt="">
</p>

<h1 align="center">TokenDock</h1>

<p align="center">
  <strong>Track generation speed, token usage and estimated costs on your desktop.</strong><br>
  Codex &nbsp;·&nbsp; Claude Code &nbsp;·&nbsp; Google Antigravity
</p>

<p align="center">
  <a href="https://github.com/kar1hsu/TokenDock/releases/tag/v0.5.0"><code>v0.5.0</code></a> &nbsp; <code>macOS 13+</code> &nbsp; <code>Windows x64 / ARM64</code> &nbsp; <code>Offline by default</code>
</p>

<p align="center">
  <a href="README.md">简体中文</a> &nbsp;·&nbsp;
  <a href="#quick-start">Downloads</a> &nbsp;·&nbsp;
  <a href="#reading-the-numbers">Metrics</a> &nbsp;·&nbsp;
  <a href="#privacy">Privacy</a> &nbsp;·&nbsp;
  <a href="#build-and-test">Build and test</a>
</p>

TokenDock runs in the **macOS menu bar or Windows system tray**. Check the last answer while you work, then follow a project into a session to see which models ran, how many tokens they used and what those calls would cost at published API rates.

![TokenDock shows generation speed, today's total tokens, cache reuse and cost estimates by tool](docs/images/trends.png)

<p align="center">
  <a href="docs/images/overview.png">Sessions</a> &nbsp;·&nbsp;
  <a href="docs/images/compare-cost.png">Cost per answer</a> &nbsp;·&nbsp;
  <a href="docs/images/model-detail.png">Models</a> &nbsp;·&nbsp;
  <a href="docs/images/daily-project.png">Projects</a> &nbsp;·&nbsp;
  <a href="docs/images/sources.png">Sources</a>
</p>

## Quick start

| Platform | Installer | Portable |
| --- | --- | --- |
| macOS 13+ · Apple Silicon and Intel | [Universal DMG](https://github.com/kar1hsu/TokenDock/releases/download/v0.5.0/tokendock-0.5.0-macos-universal.dmg) | — |
| Windows · x64 | [EXE](https://github.com/kar1hsu/TokenDock/releases/download/v0.5.0/tokendock-0.5.0-windows-x64-setup.exe) | [ZIP](https://github.com/kar1hsu/TokenDock/releases/download/v0.5.0/tokendock-0.5.0-windows-x64.zip) |
| Windows · ARM64 | [EXE](https://github.com/kar1hsu/TokenDock/releases/download/v0.5.0/tokendock-0.5.0-windows-arm64-setup.exe) | [ZIP](https://github.com/kar1hsu/TokenDock/releases/download/v0.5.0/tokendock-0.5.0-windows-arm64.zip) |

[Release notes](https://github.com/kar1hsu/TokenDock/releases/tag/v0.5.0) · [SHA-256 checksums](https://github.com/kar1hsu/TokenDock/releases/download/v0.5.0/SHA256SUMS.txt)

The app uses a Simplified Chinese interface. macOS builds are ad hoc signed and unnotarized. Windows builds are unsigned. Your operating system may display a warning. For the portable version, extract the full ZIP before running `TokenDock.exe`.

<details>
<summary>Run from source with Go 1.27.3 or later</summary>

```sh
git clone https://github.com/kar1hsu/TokenDock.git
cd TokenDock
go run -tags mygo_nowebview ./cmd/tokendock
```

</details>

1. Choose **查看示例** (View demo) to try the dashboard with the synthetic data shown here. All real sources start disabled.
2. Open **来源** (Sources) and enable a tool or select its log directory.
3. Click the menu bar or tray icon to switch between the latest answer, the current session and all enabled sources. Use **总览** (Overview) to pin a particular answer, then **回到最新** to resume following the latest one.

<p align="center">
  <img src="docs/images/tray.png" width="348" alt="Tray panel for one answer with speed, total tokens, estimated cost and background activity">
</p>

## Reading the numbers

**Antigravity at the default location** automatically matches projects and native timing, even if either feature was turned off in an earlier version. Paused sources stay paused. Custom folders remain limited to their own logs.

**趋势** (Trends) opens by default. Its speed chart shows the last 15 calendar minutes. Select today's total for cumulative usage. The 7-day and 30-day charts run through empty days, with tooltips that distinguish missing records from reported zeros.

| Source | What counts | Generation speed |
| --- | --- | --- |
| Codex desktop and CLI | Responses and validated counter deltas, including archived and compressed sessions | Uses message clocks, matched output intervals or eligible single-response turns |
| Claude Code, including the CLI | Final available usage per response, deduplicated across session and subagent logs | Estimated from the initial thinking block through the final block. Request-only timing is labeled as response throughput including the wait. |
| Google Antigravity App, IDE and CLI | Completed model steps with explicit usage in local transcripts | Default locations enable matching native stream durations and first-token latency. |

- **Projects across tools** group sessions by full working directory. Antigravity subtask usage rolls up to the verified parent session. [Local short codes](docs/images/workspace-overview.png) distinguish folders with the same name. Give them the same project alias to combine their totals.
- **[Session titles](docs/images/session-titles.png)** appear in the overview for Codex, Claude Code and Antigravity. If a title is missing, the tool name stays visible. Renaming a session preserves its selection and totals.
- **Generation speed** uses timed output tokens divided by their combined generation time. An unavailable reading appears as `—`. Missing timing never reduces token totals. Response throughput includes the initial wait and is tracked separately. Hover over the speed to see available first-token latency.
- **Token totals** include input and output once. Cache reads and writes belong to input. Reasoning belongs to output. Cache reuse is the share of input tokens read from cache.
- **Estimated USD cost** is calculated per response using the recorded model, input, cache reads, cache writes, output and applicable context tier. Supported Codex models also factor in explicit Fast or Priority metadata. Select the cost card to see [spending over time](docs/images/cost-trend.png). Unpriced responses keep their tokens. An asterisk flags a partial estimate. The [bundled rates](internal/usage/pricing.go) use short-lived cache write prices when applicable. Subscription charges and remaining quota cannot be inferred from this figure.
- **Projects → sessions → answers** use recorded identifiers. A turn stays together across model changes and midnight. Linked Codex subagents contribute to the total and appear separately as a subset. They add no extra question or generation time.
- **Codex automatic approvals** (`codex-auto-review`) appear in the [Models table](docs/images/system-usage.png). Their tokens count toward usage, cache hit rates and rankings. They carry the label **不计价** and do not affect estimated costs, question counts or generation speed.

**Price updates** are optional. Open [模型 → 模型定价](docs/images/pricing.png) to edit rates, refresh once or enable daily updates. TokenDock downloads the public [models.dev catalog](https://github.com/anomalyco/models.dev) without sending your model list, sessions or usage. Local overrides take priority over synced rates and bundled defaults. Price changes recalculate historical estimates on this device.

## Privacy

All sources start disabled. Default locations include the Codex title index and Antigravity workspace, parent session, title and timing metadata. The [Sources page](docs/images/native-enabled.png) shows linked sessions, subtasks and timing coverage. Choosing a folder limits access to logs inside it. Claude Code titles come from dedicated records in those logs. Titles stay in memory. TokenDock never uses prompts, summaries or message previews to name sessions. It requires no login, API key, proxy or hooks. It never changes your AI tools, uploads usage data or stores titles or conversation text in its index.

The local SQLite index includes usage, timing, model and project names, approved directories and salted identifier digests. It relies on OS file permissions and has no additional encryption. Pausing retains history. Clearing a source removes its authorization and derived data while leaving original logs intact. Check your provider terms and organization policy before enabling a source.

## Build and test

Built with Go, [MyGo Native UI](https://github.com/egoist/mygo) and SQLite. Development takes place on [`0.x`](https://github.com/kar1hsu/TokenDock/tree/0.x).

```sh
go test -tags mygo_nowebview ./...
go vet -tags mygo_nowebview ./...
```

Native interactions have been tested on Apple Silicon. Intel Mac, Windows x64 and Windows ARM64 builds still need testing on those devices.

The following guides are in Chinese. [Packaging and verification](docs/development.md) · [User guide](docs/guide.md) · [Usage accounting](docs/usage-sources.md) · [Pricing assumptions](docs/pricing.md)

[Third-party notices](resources/THIRD_PARTY_NOTICES.txt)
