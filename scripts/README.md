# 打包脚本 / Packaging scripts

| 脚本                               | 平台                     | 产物（`build/bin/`）                                   |
| ---------------------------------- | ------------------------ | ------------------------------------------------------ |
| `build-macos.sh`                   | macOS（amd64 / arm64）   | `.dmg`                                                 |
| `build-windows.sh`                 | Windows（amd64 / arm64） | `.exe` + NSIS 安装包 `-installer.exe`                  |
| `build-linux.sh`                   | Linux（amd64 / arm64）   | 裸二进制 + `.tar.gz`（+ `.deb` / `.rpm`，装了 fpm 时） |
| `run-first-installed-local-mac.sh` | macOS（安装后修复）      | arm64 重打 ad-hoc；Intel 剥签名 + 重打 quarantine      |
| `verify-lang-switch.py`            | 跨平台                   | 语言 / 主题切换的端到端回归（`make verify`）           |

三个 `build-*.sh` 都是 `./脚本 <版本号> [架构]`，架构默认取本机 `GOARCH`。
它们是各平台打包步骤的唯一事实来源：`.github/workflows/build.yml` 直接调它们，
所以 CI 与本地产出的产物完全一致。日常开发用仓库根的 `Makefile` 即可：

```bash
make package              # 当前平台的发布物
make dist                 # 三个平台 x amd64/arm64 全量（DMG 需要 macOS）
make package-linux VERSION=1.0.0 ARCH=arm64   # 等价于 scripts/build-linux.sh 1.0.0 arm64
make checksums            # 为 build/bin/ 里的产物生成 sha256sums.txt
```

---

## 前置条件 / Prerequisites

### 所有平台 / All platforms

- **Go 1.26+**（Wails v3.1.0 的要求；本机是 1.25 时 toolchain 会自动下载 1.26）
- 国内网络可加 `GOPROXY=https://goproxy.cn,direct`（`Makefile` 已默认带上）

### macOS

- Xcode Command Line Tools（Wails v3 的 darwin 后端走 cgo）
- `hdiutil`（系统自带）——生成 DMG
- 另一个架构可以交叉编译：`GOARCH=arm64` 由 Xcode 的 `clang -arch` 接管
- 应用图标已提交在 `build/macos/GTasks.icns`；只有改了 `build/icon.svg` 才需要
  `make icon`（依赖本机 Chrome）

### Windows

- 裸 exe 无构建依赖：Wails v3 通过 purego 加载 WebView2，`CGO_ENABLED=0` 即可，
  能从 macOS / Linux 直接交叉编译出 amd64 与 arm64
- `go-winres`（`go install github.com/tc-hib/go-winres@v0.3.3`）：把图标 /
  VERSIONINFO / manifest 打成 `resource.syso` 嵌进 exe；缺了脚本会直接失败，
  因为资源是发布物的一部分（CI 会装）
- NSIS 安装包另需 `makensis`（macOS：`brew install nsis`；
  Windows 镜像自带但不在 bash PATH，CI 的 Setup NSIS 步骤会加进去）。
  缺 `makensis` 时只出裸 exe 并告警，不中断构建
- 裸 exe 用 `-H=windowsgui` 链接成 GUI 子系统：运行期不挂 cmd 黑窗
- 运行时需要 **WebView2 Runtime**（Windows 10/11 一般已内置）

### Linux

- 无构建依赖：走 purego 通道（`CGO_ENABLED=0 -tags purego`），
  amd64 / arm64 都能交叉编译，构建机不需要 gtk / webkit 的 dev 包
- 运行时库：`libgtk-3-0`、`libwebkit2gtk-4.1-0`（Arch：`gtk3 webkit2gtk-4.1`）
- `.deb` / `.rpm` 需要 `fpm`（`sudo gem install fpm`）；没有就只产出裸二进制与 `.tar.gz`

---

## 产物命名 / Artifact naming

```
gtasks-<版本>-<平台>-<架构>.<后缀>
```

- 平台：`macos` / `windows` / `linux`
- 架构：Go 的 `amd64` → 资产名里写 `x64`，`arm64` 原样保留
  （deb 元数据用 `amd64`/`arm64`，rpm 用 `x86_64`/`aarch64`）
- 版本号里带 `-rc1` / `-beta` 这类后缀时，deb/rpm 的元数据版本会把 `-` 换成 `~`，
  这样 `1.0.0~rc1` 在 dpkg 与 rpmvercmp 里都排在 `1.0.0` 之前，rc 用户有升级路径；
  文件名仍保留完整版本号

例：`gtasks-1.0.0-macos-arm64.dmg`、`gtasks-1.0.0-windows-x64.exe`、
`gtasks-1.0.0-windows-x64-installer.exe`、`gtasks-1.0.0-linux-x64.tar.gz`。

版本号还会写进产物自身：二进制的 `main.version`（`gtasks --version` 可查）、
macOS 的 `Info.plist`（`CFBundleShortVersionString` / `CFBundleVersion`）、
Windows 的 VERSIONINFO（`winres/winres.json`，构建时由脚本同步）与 NSIS
安装包的文件版本。`-installer.exe` 只用于首装 / 覆盖安装，自升级只认裸资产
（`internal/update` 的 `isExcludedAsset` 会把安装包排除掉）。

---

## 发布流程 / Releasing

1. `make check`（gofmt + vet + test）
2. 需要时 `make verify`（应用要在运行且已登录 Google）
3. 打标签并推送，CI 会构建三平台并自动建 Release：

```bash
git tag -a v1.0.0 -m "GTasks 1.0.0"
git push origin v1.0.0
```

`.github/workflows/build.yml` 在 `v*` 标签上跑 windows / macos / linux 三个 job
（各 amd64 + arm64），产物汇总后生成 `sha256sums.txt` 一起发布。
带 `-rc` / `-beta` / `-alpha` / `-pre` / `-dev` 后缀的标签会标成 pre-release，
不进 `releases/latest`。

---

## MDM / Gatekeeper（macOS 签名策略）

本项目没有 Apple 开发者证书，签名按架构分流（2026-12-20 实机验证，macOS 27.3）：

- **arm64 必须带签名**。Apple Silicon 内核要求可执行页有有效签名，未签名 arm64
  二进制 exec 时直接 SIGKILL（退出码 137），「右键 → 打开」等任何旁路都无效。
  旧文档「arm64 内核会在 exec 时自动补 ad-hoc」的说法不成立。打包时显式
  `codesign --force -s -`（内层二进制 + bundle）。严格 MDM 的 arm64 机器上
  ad-hoc 仍可能被 amfid 拒（-423），但不签必死，ad-hoc 是唯一可行解。
- **amd64 故意不签名**。Intel 允许未签名执行；严格 MDM 管控的 Intel Mac 上
  ad-hoc 会被 amfid 以 `-423` 拒绝，比不签更糟，所以剥掉 Go 链接器的 ad-hoc
  （bundle 与内层二进制都剥，避免签名不一致）。
- **quarantine 只给 Intel 包打**。`build-macos.sh` 只给 amd64 DMG 主动打
  `com.apple.quarantine`，覆盖本机构建 / CI 上传后属性丢失的情况；首启走
  Gatekeeper 一次性确认：macOS 15+ 在「系统设置 → 隐私与安全性 → 仍要打开」
  （右键 → 打开旁路已取消），macOS 14 及更早右键 → 打开。对未签名的 Intel 包，
  `xattr -cr` 会改走 provenance 路径直接 SIGKILL（137），不要做。
  arm64 包不打这个戳：ad-hoc 签名 + 无 quarantine 已实机验证可启动；macOS 27
  上脚本自打的 0083 戳被原样继承（如 cp 安装）反而触发 syspolicyd fail-closed
  SIGKILL。浏览器下载会自己打 Safari 戳，Finder 安装时转成已评估状态。
- DMG 里放了一份 `READ ME FIRST.txt`，中英双语按架构写明首启路径。

如果装完还是打不开，跑一次：

```bash
./scripts/run-first-installed-local-mac.sh
```

arm64：重打 ad-hoc 签名、清 xattr 后启动；Intel：剥签名、清 xattr、重打干净
quarantine 后启动。
