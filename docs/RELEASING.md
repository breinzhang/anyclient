# anyclient 发布教程（0 元 · 双平台 · 双渠道 · npm 免 Token）

> **适合谁看**：第一次发布这个项目的人。不买 Apple / Windows 证书，把 anyclient 自动发到
> **GitHub Releases + npm**（仅支持 **macOS Apple Silicon (M 系列)** 与 **Windows amd64 (x64)**），
> 并且用 npm 官方的**可信发布（Trusted Publishing / OIDC）**，仓库里不保存任何 npm Token。
>
> **读完能做什么**：GitHub 仓库只需配 **1 个 Variable（`NPM_SCOPE`）**，macOS Apple Silicon 与 Windows amd64 用户就能
> 通过 GitHub Releases 或 `npm install -g` 安装。以后每次发新版，在本地跑 4 条命令即可。

---

## 先用 1 分钟搞懂大局

```mermaid
flowchart LR
  A["1. 推送标签<br/>git push origin v0.1.0"] --> B["2. plan<br/>校验版本号与配置"]
  B --> C["3. build × 2<br/>云端并行构建"]
  C --> C1["macOS arm64 (M 系列)<br/>ad-hoc 签名 .dmg + .zip"]
  C --> C2["Windows x64 (amd64)<br/>NSIS 安装包 + 便携 zip"]
  C1 & C2 --> D["4. assemble<br/>组装 · 校验 · 冒烟测试"]
  D --> E["5. publish"]
  E --> E1["GitHub Releases<br/>4 个安装包 + SHA256SUMS"]
  E --> E2["npm · OIDC 可信发布<br/>2 个平台包 + 1 个启动器包"]
```

手动在网页上点 **Run workflow** 时默认只走 1 → 4，产物作为附件供检查，不会发布；勾选 **Publish** 才走第 5 步。

### 费用清单：0 元

| 平台 / 服务 | 费用 | 说明 |
| --- | --- | --- |
| GitHub 公开仓库 + GitHub Actions | 免费 | 仓库设为 **Public** |
| npm 公开包 + 可信发布 | 免费 | 个人账号自带 `@用户名` 作用域，不需要 Token |
| Apple 开发者证书 | 不买 | macOS 使用免费的 **ad-hoc 签名**，首次打开需要在系统设置里放行一次 |
| Windows 代码签名证书 | 不买 | 首次安装会触发 SmartScreen，点「仍要运行」 |

### 产物清单

| 渠道 | 内容 |
| --- | --- |
| GitHub Releases | `anyclient-<版本>-macos-arm64.{dmg,zip}`、`anyclient-<版本>-windows-x64-setup.exe`、`anyclient-<版本>-windows-x64-portable.zip`，共 4 个，外加 `SHA256SUMS.txt` |
| npm | `@<scope>/anyclient`（启动器）和 2 个平台包 `@<scope>/anyclient-{darwin-arm64,win32-x64}` |

npm 的安装过程**只访问 npm 仓库，不访问 GitHub**：macOS 平台包里直接装着 `anyclient.app.zip`，Windows
平台包里是 `anyclient.exe`。启动器在运行前会校验载荷的 SHA-256，被改动过的包会被拒绝。

---

## 把仓库里的文件对上号

除了写变更记录和升版本号，你不需要手动改任何文件。

| 文件 | 作用 | 需要动它吗 |
| --- | --- | --- |
| `.github/workflows/release.yml` | 发布总指挥 | 不用 |
| `.github/workflows/ci.yml` | 平时推代码、提 PR 时跑 Go 测试、lint 和前端构建 | 不用 |
| `build/config.yml` | 版本号的唯一来源（`info.version`） | 由 `release:version` 修改 |
| `CHANGELOG.md` | 变更记录；发版时对应小节就是 GitHub Release 的说明 | 每次改动维护 |
| `scripts/release/version.mjs` | 升版本号：一次同步 6 个构建文件，并切出 CHANGELOG 小节 | 发版时本机运行 |
| `scripts/release/plan.mjs` | 发布前检查：版本号一致、配置齐全 | 不用 |
| `scripts/release/build-target.sh` | 构建并打包一个平台（`macos-arm64` / `windows-x64`） | 不用 |
| `scripts/release/assemble.mjs` | 把 2 个平台的产物组装成 `distribution/` | 不用 |
| `scripts/release/publish-npm.mjs` | 发布 npm 包，已发布的版本自动跳过 | 不用 |
| `scripts/release/release-github.sh` | 创建 Release、上传文件、公开 | 不用 |
| `packaging/npm/` | 打包模板；`__占位符__` 由流水线替换 | 不用 |

### 你的专属信息

下面的示例值是仓库里当前写死的默认值，**与你的实际情况不符时要在首次提交前全局替换**：

| 项目 | 当前默认值 | 要求 |
| --- | --- | --- |
| GitHub 用户名 | `breinzhang` | 区分大小写 |
| 源码仓库 | `breinzhang/anyclient` | `用户名/仓库名` |
| npm Scope | `@brein` | 必须是你自己的 npm 用户名或组织，全小写，带 `@` |
| 应用 Bundle ID | `io.brein.anyclient` | 首次发布后不要再改 |

`scripts/release/common.mjs` 里的 `DEFAULT_REPOSITORY` 和 `DEFAULT_NPM_SCOPE` 只用于本地演练；流水线始终使用
GitHub 的真实仓库名和你配置的 `NPM_SCOPE`。

---

## 第 1 章：云端与本机演练

### 1.1 在 GitHub 上演练

1. **Actions** → 左侧 **Release** → 右侧 **Run workflow**，**Publish 保持不勾选**，点绿色按钮。
2. 等待 `plan` → 2 个 `Build …` → `Assemble` 依次变绿；`Publish` 显示为跳过是正常的。
3. 页面底部 **Artifacts** 里下载 **`distribution`**，解压后应该有：
   - `github/`：4 个安装包 + `SHA256SUMS.txt`
   - `npm/`：3 个 `.tgz` + `packages.json`

### 1.2 在本机演练

```sh
go install github.com/go-task/task/v3/cmd/task@latest   # wails3 task 需要
brew install makensis                                     # 只在 macOS 上构建 Windows 安装包时需要

npm run release:build -- macos-arm64
npm run release:build -- windows-x64

npm run release:assemble        # 组装到 distribution/
npm run release:smoke-test      # 经本地测试注册表 npm install -g 并运行启动器
```

产物在 `dist/`、`packages/`、`distribution/`，都已被 `.gitignore` 忽略。

---

## 第 2 章：一次性配齐自动发布（1 个 Variable，零 Secret）

入口：源码仓库 → **Settings** → **Secrets and variables** → **Actions** → **Variables**。

1. **注册 npm 账号并开启 2FA**：在 [npmjs.com](https://www.npmjs.com/) 注册并验证邮箱并开启 2FA。
2. **在本机为 3 个包占位**：

   ```sh
   npm login --registry https://registry.npmjs.org/

   NPM_SCOPE="@brein"
   GITHUB_REPO="breinzhang/anyclient"

   for pkg in anyclient-darwin-arm64 anyclient-win32-x64 anyclient; do
     dir=$(mktemp -d)
     printf '{"name":"%s/%s","version":"0.0.0-init","license":"Apache-2.0","repository":{"type":"git","url":"git+https://github.com/%s.git"}}\n' \
       "$NPM_SCOPE" "$pkg" "$GITHUB_REPO" > "$dir/package.json"
     npm publish "$dir" --access public --registry https://registry.npmjs.org/
     rm -rf "$dir"
   done
   ```

3. **逐个绑定 Trusted Publisher**：打开上面 3 个包各自的 npmjs.com 页面，对**每一个**执行：
   **Settings** → **Trusted Publisher** → **GitHub Actions**，填写：

   | 字段 | 填什么 |
   | --- | --- |
   | Organization or user | `breinzhang` |
   | Repository | `anyclient` |
   | Workflow filename | `release.yml`（只填文件名，不要带路径） |
   | Environment name | 留空 |

4. **在 GitHub 源码仓库添加 Variable**：**New repository variable** → Name `NPM_SCOPE` → Value `@brein`。
   **Secrets 里不要添加 `NPM_TOKEN`**，可信发布不需要它。

---

## 第 3 章：发版命令

平时的提交只跑 CI，不会发布。要发版时，在项目目录执行：

```sh
# 1. 确认 CHANGELOG.md 的「Unreleased」下已经写好本次变更
npm run release:version -- 0.1.1
git add -A
git commit -m "Release 0.1.1"
git tag v0.1.1
git push origin main v0.1.1
```

---

## 第 4 章：验收安装

### npm

```sh
npm install -g @brein/anyclient
anyclient --version
anyclient
```

### GitHub Releases

- **macOS (M 系列)**：下载 `anyclient-<版本>-macos-arm64.dmg`，拖入「应用程序」。首次打开若提示未验证或已损坏，在 **系统设置 → 隐私与安全性** 点击 **仍要打开**，或执行 `xattr -cr /Applications/anyclient.app`。
- **Windows (amd64)**：运行 `anyclient-<版本>-windows-x64-setup.exe`（或解压 `…-portable.zip`）；出现 SmartScreen 时点「更多信息 → 仍要运行」。
