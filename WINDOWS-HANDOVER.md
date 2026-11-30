# GTasks Windows 调试交接文档

面向「在 Windows 上继续调试 GTasks、同时保证 macOS 不被改坏」的接手者。
当前基线:`main` = `5655ef4`(含 PR #18 头部按钮/菜单悬停、PR #19 白屏根因修复),
发布标签 `v1.0.0`,CI Release 产物名形如 `gtasks-1.0.0-windows-x64-installer.exe`。

## 1. Windows 环境准备

- Go 1.26+(Wails v3.1.0 要求;低版本 toolchain 会自动拉)
- `git clone https://github.com/mose-x/GTasks.git`(国内可 `set GOPROXY=https://goproxy.cn,direct`)
- 打包依赖:`go install github.com/tc-hib/go-winres@v0.3.3`(exe 资源必需)、
  `makensis`(NSIS,缺了只出裸 exe)
- 运行时依赖 WebView2 Runtime(Win10/11 一般已内置)
- Wails v3 在 Windows 走 purego 加载 WebView2,`CGO_ENABLED=0`,无需 MinGW/cgo

## 2. 日常开发 / 调试手段

### 编译运行

```bash
# 调试构建(控制台子系统,cmd 里能直接看日志;不要加 -H=windowsgui)
go build -tags production -ldflags "-X main.version=1.0.0-dev" -o gtasks-dev.exe .
gtasks-dev.exe

# 发布构建(脚本会同步 winres 版本资源、可选 NSIS 安装包)
bash scripts/build-windows.sh 1.0.0 amd64
```

### WebView2 DevTools

```cmd
set WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--auto-open-devtools-for-tabs
gtasks-dev.exe
```

启动即自动开 DevTools,可看 console / network / DOM,是查注入 JS 问题的第一现场。

### 本地控制 API(不用 DevTools 也能查)

- 地址 `127.0.0.1:17321`(环境变量 `GTASKS_API_ADDR` 可改,`-` 关闭),见 `main.go:541`
- 所有请求必须带头 `X-GTasks-Client: 1`(跨站防护,见 `main.go:564`)
- `GET /api/state`:会话诊断(窗口/加载状态)
- `POST /api/eval` body `{"js": "..."}`:在 Google 会话窗口同步执行 JS 并返回值,
  复现 UI 问题最快的手段,例如 `{"js": "document.querySelectorAll('[data-gtasks-workbench]').length"}`
- `POST /api/update`:触发升级检查
- 工作台抓包数据落盘:`%AppData%\gtasks\captures.jsonl`(RPC 流水)与
  `operations.json`(rpcid 注册表),见 `internal/api/paths.go`

```powershell
curl.exe -H "X-GTasks-Client: 1" http://127.0.0.1:17321/api/state
curl.exe -H "X-GTasks-Client: 1" -H "Content-Type: application/json" -d "{\"js\":\"location.href\"}" http://127.0.0.1:17321/api/eval
```

## 3. Windows 特有问题清单与代码位置

| 症状 | 根因 | 位置 |
| --- | --- | --- |
| 打开/登录后白屏约 1s、右上角按钮迟到 | WebView2 的 `AddScriptToExecuteOnDocumentCreated` 早于 `<html>` 执行,注入脚本在 null 父节点上抛异常整段中止 | `internal/bridge/bootstrap.js`:`onDocumentElement()` 轮询 + `uiObserverOn` 守卫(PR #19 / `d52d1b5`) |
| 登录后闪现 Google 应用九宫格按钮 | 页面原生头部先渲染、隐藏规则后到 | `bootstrap.js` 的 CSS 隐藏规则(`[aria-label*="Google 应用"]` 等) |
| 语言/主题按钮缺失或悬停无高亮 | 按钮需粘到「支持」按钮旁并自带 hover 样式 | `bootstrap.js`:`glueHeaderButtons`、`[data-gtasks-*]:hover` 规则(PR #18 / `3c23090`) |
| 「?」菜单点工作台/检查更新/关于却开帮助页、关页后界面冻住 | Google 菜单事件委托未被切断 | `bootstrap.js`:`decorateSupportMenu` 隐藏帮助项 + `ownSupportItem` 捕获阶段 `stopImmediatePropagation` |
| 双击 exe 挂 cmd 黑窗、关黑窗应用退出 | 控制台子系统 | `scripts/build-windows.sh` 的 `-H=windowsgui`(调试构建故意不加) |
| 升级 403 / 安装包被自升级误用 | 自升级只认裸 exe 资产 | `internal/update` 的 `isExcludedAsset` |

## 4. 如何保证 macOS 不被影响

- UI 层修复全部在注入 JS(`internal/bridge/bootstrap.js`、`frontend/*.js`),三平台共用;
  Go 侧无 `_windows.go` / `_darwin.go` 分叉。**改 JS = 改全平台**,合前必须在 mac 跑:
  `make check`(gofmt+vet+test,含 `internal/bridge` 单测)与 `make verify`
  (端到端语言/主题回归,要求 mac 应用已运行且已登录)。
- 确需平台差异时:只在 Go 侧用 `runtime.GOOS` 分支,或在 `bootstrap.js` 内加显式注释的
  win-only 分支;不要复制整份 js。
- 在 Win 调试期间不要动 mac 已安装版本;mac 回归只在合并前跑一次即可。
- 流程硬约束(仓库 hook 强制,勿改 hook):
  - 改动走 `dev` 分支 → PR → `gh pr merge <n> --merge --delete-branch` → `git tag -a vX`(必须附注标签)→ push 标签触发 CI
  - commit message:英文 ASCII conventional 格式,subject ≤100 字符、全文 ≤200 字符、结尾无句号;
    `.go` 提交只含 `.go` 文件,文档/JS 同理分开提交
  - pre-push 拒绝删除引用;删远程 tag/release 用 `gh release delete vX --yes --cleanup-tag`(走 API)

## 5. 打包与发布

- 本地:`scripts/build-windows.sh <版本> [amd64|arm64]` → `build/bin/` 出裸 exe + NSIS 安装包;
  mac:`scripts/build-macos.sh`;统一入口 `make package` / `make dist`(DMG 需 macOS)
- CI:`.github/workflows/build.yml` 在 `v*` 标签跑三平台 × 两架构并自动建 Release;
  `.github/workflows/ci.yml` 在 push/PR 跑 `make check`
- 版本号三处同步:`main.version`(ldflags)、`winres/winres.json`(脚本自动同步并还原)、NSIS 文件版本
- 带 `-rc/-beta/-dev` 后缀的标签标为 pre-release,不进 `releases/latest`

## 6. Win 安装后验收清单(v1.0.0)

- 启动与登录页无 >1s 白屏;登录成功跳转无白屏
- 登录后右上角立即出现语言/主题按钮,切换即时生效(有 loading,不闪 Google 应用按钮)
- 「?」菜单含 GTasks 工作台 / 检查更新 / 关于,悬停有高亮,点击不再开帮助页、关窗不冻结
- 工作台抓包有数据行(非全横线);左侧列表 ⋮ 菜单弹出位置跟随点击点、不误选中列表
- 右键菜单只有返回/重新加载;页面 title 为「GTasks」

## 7. 网络备注

- Win 机器直连 Google 即可,无需代理
- 若继续在 mac 上协作:mac 本机直连不通,git/curl 需代理 `http://127.0.0.1:7890`,`gh` 不走代理
