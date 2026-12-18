# 构建与验证

[项目首页](../README.md) · [技术选型](technical-selection.md) · [使用指南](guide.md)

## 从源码运行

在 macOS 或 Windows 上安装 Go 1.27.3 或更高版本。MyGo 库与 CLI 由 [go.mod](../go.mod) 固定为同一版本，无需全局安装。首次获取 Go 依赖需要网络，之后可离线使用应用。

在仓库根目录运行以下命令。默认分支为 `main`，日常开发在 [`0.x`](https://github.com/kar1hsu/TokenDock/tree/0.x) 进行。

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

产物分别位于 `dist/windows-amd64` 和 `dist/windows-arm64`。Windows 开发包未做发布者签名。[第三方声明](../resources/THIRD_PARTY_NOTICES.txt)随应用分发，更新 Go 依赖后可从仓库根目录执行 `bash scripts/notices.sh` 重新生成。

## 验证与已知限制

常规测试使用临时目录和合成记录，涵盖多来源去重、跨日、压缩归档、断点恢复、局部损坏、隐私、权限开关、筛选及项目合并。[交互测试](../internal/desktop/navigation_test.go)覆盖连续点击、取消筛选、切页恢复、托盘唤回和列表末尾展开。原生桌面测试需要交互式桌面，会短暂打开测试窗口。

定价同步的常规测试使用模拟请求。要单独核对公开接口，可运行 `TOKENDOCK_LIVE_PRICES=1 go test -count=1 -v -run TestLivePriceCatalog ./internal/pricefeed`。该测试仅下载公开价表并输出通过校验的模型数。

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

- **已验证** · macOS Apple Silicon 的原生窗口、菜单栏浮窗、关闭到后台、收到本地日志变化后更新、重新打开、撤销授权和退出。Intel 版测试在 Rosetta 下通过。Windows x64、ARM64 已完成交叉构建。
- **待验证** · Windows 实机安装、托盘和卸载，Intel Mac 实机运行，多显示器与高缩放，更多经授权的客户端版本样本。macOS 发布包采用临时签名，未公证。Windows 发布包未签名。
- **读取边界** · 不支持网络共享和符号链接。开启默认 Antigravity 来源时，同时启用项目关联和原生计时。暂停和清除统一作用于整个来源。只读 SQLite 文件系统仅打开默认来源的 Codex 会话标题库、Antigravity 工作区索引或匹配会话的计时库及其稳定的 WAL。自选目录仅访问文件夹中的日志。单行超过 12 MiB 时跳过。仅当 Codex 行首能确认属于压缩或消息事件时归入说明，其余超长行仍报警。应用启动、系统唤醒、文件变化及每分钟会触发目录核对。缺失整个目录时保留上次成功结果，正常目录内已移除的记录会在成功核对后移出索引。
