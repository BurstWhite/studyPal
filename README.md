# studyPal

给学生用的学习助手，Mac 和 iPhone 原生应用：日程表、作业截止提醒、可读写日程的 LLM 对话、学习计划进度。

## 结构

- `core/`：Go 写的核心，包含全部业务逻辑和 HTTP API（Gin）。编译成静态库，和界面在同一个进程里运行，不监听端口。
  - `internal/api/`：路由。
  - `internal/schedule/`：日程、重复规则、提醒、空档、作业、学习块、进度。
  - `internal/syscal/`：把日程写进系统日历。
  - `internal/zju/`：浙大统一认证登录，同步课表、考试和作业。
  - `internal/llm/`：模型服务、对话、工具调用。
  - `internal/usage/`、`internal/update/`：Claude Code / Codex 用量统计和应用更新，只在 Mac 上提供。
  - `internal/db/`：SQLite 数据库和迁移。
  - `bridge/`：给 Swift 用的 C 接口，头文件在 `app/CoreBridge/StudyPalCore.h`。
  - `cmd/studypal-server/`：开发用，把同一套 API 开在本机端口上。
  - `cmd/studypal-release/`：发布时给更新包签名。
- `app/`：SwiftUI 应用，一个 target 同时支持 macOS 14+ 和 iOS 17+，只支持 Apple Silicon。
  - `studyPal/Core/`：调用核心的客户端。界面用 `CoreClient` 按路径请求，和调用 HTTP API 一样。
  - `studyPal/Host/`：核心需要的系统服务：钥匙串、系统日历（EventKit）、打开链接、系统代理。
  - `studyPal/Pages/`：各个页面。

## 开发

需要 Xcode 27 和 Go 1.27（`brew install go`）。

```bash
open app/studyPal.xcodeproj     # 选 My Mac 或 iPhone 模拟器，直接运行
```

Xcode 每次构建都会先运行 `app/Scripts/build-core.sh` 编译核心，不用单独处理。

调试版和正式版的数据是分开的：应用标识带 `.dev` 后缀，钥匙串服务名是 `studyPal-dev`，系统日历名是「studyPal（开发）」。设置环境变量 `STUDYPAL_DATA_DIR` 可以让应用改用指定文件夹里的数据，这时不会同步、不会读写钥匙串和系统日历。

测试：

```bash
cd core && go vet ./... && go test -race ./...
xcodebuild -project app/studyPal.xcodeproj -scheme studyPal -destination 'platform=macOS,arch=arm64' test
```

只调 API 时可以不开应用：

```bash
cd core && go run ./cmd/studypal-server -data /tmp/studypal
curl http://127.0.0.1:47823/api/health
```

## 打包和发布（Mac）

```bash
app/Scripts/package.sh          # 产物在 dist/
```

应用是 ad-hoc 签名、未经公证的，别人第一次打开时要在「系统设置 → 隐私与安全性」里点「仍要打开」。

发布新版本：改 Xcode 工程里的 `MARKETING_VERSION`，然后推送同名标签（如 `v0.3.0`）。GitHub Actions 会打包、签名并创建 Release，已安装的应用启动时会提示更新。更新包的格式和签名与 0.3.0 之前的 Tauri 版本兼容，旧版可以直接更新到新版。

从 0.2.x 更新后第一次打开时，macOS 会询问是否允许 studyPal 读取钥匙串里的条目（之前保存的浙大密码和 API key 是旧程序写的），选「始终允许」即可。

## iPhone

在 Xcode 里选自己的开发者团队（Signing & Capabilities），然后运行到手机上。数据只存在手机上，不和 Mac 互通。手机写入的系统日历名为「studyPal（iPhone）」，默认关闭，以免和 Mac 写进 iCloud 的日程重复。

## 数据位置

| | 数据库 | 密码和 API key |
|---|---|---|
| Mac | `~/Library/Application Support/app.studypal.desktop/studypal.sqlite` | 钥匙串，服务名 `studyPal` |
| iPhone | 应用的 `Documents/SQLite/studypal.sqlite` | 钥匙串，服务名 `studyPal:no-auth` |
