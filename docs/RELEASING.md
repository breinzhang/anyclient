# LocalDevTool 发布教程（0 元 · 三平台 · 三渠道 · npm 免 Token）

> **适合谁看**：第一次发布这个项目的人。不买 Apple / Windows 证书，把 LocalDevTool 自动发到
> **GitHub Releases + npm + Homebrew**，并且用 npm 官方的**可信发布（Trusted Publishing / OIDC）**，
> 仓库里不保存任何 npm Token。
>
> **读完能做什么**：GitHub 仓库只需配 **2 个 Variables + 1 个 Secret**，macOS、Windows、Linux 用户就能
> 下载安装；不能访问 GitHub 的工作机可以用 `npm install -g` 安装。以后每次发新版，在本地跑 4 条命令即可。

---

## 先用 1 分钟搞懂大局

```mermaid
flowchart LR
  A["1. 推送标签<br/>git push origin v0.1.0"] --> B["2. plan<br/>校验版本号与配置"]
  B --> C["3. build × 6<br/>云端并行构建"]
  C --> C1["macOS arm64 / x64<br/>ad-hoc 签名 .dmg + .zip"]
  C --> C2["Windows x64 / arm64<br/>NSIS 安装包 + 便携 zip"]
  C --> C3["Linux x64 / arm64<br/>.deb + .rpm"]
  C1 & C2 & C3 --> D["4. assemble<br/>组装 · 校验 · 冒烟测试"]
  D --> E["5. publish"]
  E --> E1["GitHub Releases<br/>12 个安装包 + SHA256SUMS"]
  E --> E2["npm · OIDC 可信发布<br/>6 个平台包 + 1 个启动器包"]
  E --> E3["Homebrew Tap<br/>自动写入 Casks/localdevtool.rb"]
```

手动在网页上点 **Run workflow** 时默认只走 1 → 4，产物作为附件供检查，不会发布；勾选 **Publish** 才走第 5 步。

### 费用清单：0 元

| 平台 / 服务 | 费用 | 说明 |
| --- | --- | --- |
| GitHub 公开仓库 + GitHub Actions | 免费 | 仓库设为 **Public** |
| npm 公开包 + 可信发布 | 免费 | 个人账号自带 `@用户名` 作用域，不需要 Token |
| Homebrew Tap 仓库 | 免费 | 你 GitHub 下的第二个公开仓库 |
| Apple 开发者证书 | 不买 | macOS 使用免费的 **ad-hoc 签名**，首次打开需要在系统设置里放行一次 |
| Windows 代码签名证书 | 不买 | 首次安装会触发 SmartScreen，点「仍要运行」 |

### 产物清单

| 渠道 | 内容 |
| --- | --- |
| GitHub Releases | `LocalDevTool-<版本>-macos-{arm64,x64}.{dmg,zip}`、`LocalDevTool-<版本>-windows-{x64,arm64}-setup.exe`、`…-portable.zip`、`LocalDevTool-<版本>-linux-{x64,arm64}.{deb,rpm}`，共 12 个，外加 `SHA256SUMS.txt` |
| npm | `@<scope>/localdevtool`（启动器）和 6 个平台包 `@<scope>/localdevtool-{darwin-arm64,darwin-x64,linux-x64,linux-arm64,win32-x64,win32-arm64}` |
| Homebrew | Tap 仓库里的 `Casks/localdevtool.rb` |

npm 的安装过程**只访问 npm 仓库，不访问 GitHub**：macOS 平台包里直接装着 `LocalDevTool.app.zip`，Windows 和
Linux 平台包里是程序本体。启动器在运行前会校验载荷的 SHA-256，被改动过的包会被拒绝。

---

## 把仓库里的文件对上号

除了写变更记录和升版本号，你不需要手动改任何文件。

| 文件 | 作用 | 需要动它吗 |
| --- | --- | --- |
| `.github/workflows/release.yml` | 发布总指挥 | 不用 |
| `.github/workflows/ci.yml` | 平时推代码、提 PR 时跑 Go 测试、lint 和前端构建 | 不用 |
| `build/config.yml` | 版本号的唯一来源（`info.version`） | 由 `release:version` 修改 |
| `CHANGELOG.md` | 变更记录；发版时对应小节就是 GitHub Release 的说明 | 每次改动维护 |
| `scripts/release/version.mjs` | 升版本号：一次同步 7 个构建文件，并切出 CHANGELOG 小节 | 发版时本机运行 |
| `scripts/release/plan.mjs` | 发布前检查：版本号一致、配置齐全 | 不用 |
| `scripts/release/build-target.sh` | 构建并打包一个平台 | 不用 |
| `scripts/release/assemble.mjs` | 把 6 个平台的产物组装成 `distribution/` | 不用 |
| `scripts/release/publish-npm.mjs` | 发布 npm 包，已发布的版本自动跳过 | 不用 |
| `scripts/release/release-github.sh` | 创建 Release、上传文件、公开 | 不用 |
| `scripts/release/cask.mjs` | 渲染并推送 Homebrew cask | 不用 |
| `packaging/npm/`、`packaging/homebrew/Casks/localdevtool.rb` | 打包模板；`__占位符__` 由流水线替换 | 不用 |

### 与 Mivark 教程不同的地方

这份流程参考了 Mivark 的发布教程，按本项目的情况做了这些调整：

- **由标签触发**：`git push origin v0.1.1` 即发布。推普通提交只跑 CI，绝不会误发。
- **少 2 个 Variables**：不需要 `RELEASE_APP_IDENTIFIER`（Bundle ID `io.brein.localdevtool` 已经写在
  `build/darwin/Info.plist` 里，`plan` 只检查它不是 `com.example.` 占位符），也不需要 `RELEASE_ENABLED`
  （推标签或勾选 Publish 本身就是明确意图）。
- **macOS Intel 版在 arm64 机器上交叉编译**，两个 macOS 目标都用 `macos-latest`，不依赖 Intel runner。
- **签名升级口没有做**：流水线固定使用 ad-hoc 签名和不签名的安装包，没有读取 Apple / Windows 证书的步骤，
  见[附录](#附录签名与公证)。

### 你的专属信息

下面的示例值是仓库里当前写死的默认值，**与你的实际情况不符时要在首次提交前全局替换**（见下一节的命令）。

| 项目 | 当前默认值 | 要求 |
| --- | --- | --- |
| GitHub 用户名 | `breinzhang` | 区分大小写 |
| 源码仓库 | `breinzhang/awstool` | `用户名/仓库名` |
| npm Scope | `@brein` | 必须是你自己的 npm 用户名或组织，全小写，带 `@` |
| Homebrew Tap 仓库 | `breinzhang/homebrew-localdevtool` | 必须以 `homebrew-` 开头 |
| 应用 Bundle ID | `io.brein.localdevtool` | 首次发布后不要再改 |

查找所有写死的位置（GitHub 用户名和 npm scope 两类）：

```sh
grep -rn --exclude-dir=node_modules --exclude-dir=.git --exclude-dir=dist --exclude-dir=distribution --exclude-dir=packages \
  -e 'breinzhang' -e '@brein' .
```

`scripts/release/common.mjs` 里的 `DEFAULT_REPOSITORY` 和 `DEFAULT_NPM_SCOPE` 只用于本地演练；流水线始终使用
GitHub 的真实仓库名和你配置的 `NPM_SCOPE`。

---

## 第 1 章：把本地项目推到 GitHub

### 1.1 新建空的公开仓库

1. 登录 [GitHub](https://github.com/)，点右上角 **`+`** → **`New repository`**。
2. **Repository name**：`awstool`；**Visibility**：选 **Public**。
3. **初始化选项全部不要勾选**（不勾 README，`.gitignore` 选 None，License 选 None），本地已经有这些文件。
4. 点 **Create repository**。

### 1.2 推送 `main` 分支

```sh
cd /Users/brein/Documents/ZCode/common/awstool/awstool
git remote add origin git@github.com:breinzhang/awstool.git
git push -u origin main
```

✅ **验收标志**：仓库页面能看到中英文 README 和 4 张截图；点顶部 **Actions**，`CI` 自动运行并全部变绿。
CI 里的集成测试会启动一个 LocalStack 容器来真实运行。

---

## 第 2 章：免费云端演练一次（不填任何配置）

正式发布前先演练一遍，确认 6 个平台都能在云端构建成功。

### 2.1 在 GitHub 上演练

1. **Actions** → 左侧 **Release** → 右侧 **Run workflow**，**Publish 保持不勾选**，点绿色按钮。
2. 等待 `plan` → 6 个 `Build …` → `Assemble` 依次变绿；`Publish` 显示为跳过是正常的。
3. 页面底部 **Artifacts** 里下载 **`distribution`**，解压后应该有：
   - `github/`：12 个安装包 + `SHA256SUMS.txt`
   - `npm/`：7 个 `.tgz` + `packages.json`
   - `homebrew/localdevtool.rb`

`Assemble` 这一步已经做了三项检查：npm 包通过 `npm publish --dry-run`、启动器从本地测试注册表真实安装并运行、
被篡改的载荷会被拒绝。

### 2.2 在本机演练

```sh
go install github.com/go-task/task/v3/cmd/task@latest   # wails3 task 需要
brew install makensis                                     # 只在 macOS 上构建 Windows 安装包时需要

npm run release:build -- macos-arm64
npm run release:build -- macos-x64
npm run release:build -- linux-x64
npm run release:build -- linux-arm64
npm run release:build -- windows-x64
npm run release:build -- windows-arm64

npm run release:assemble        # 组装到 distribution/
npm run release:smoke-test      # 经本地测试注册表 npm install -g 并运行启动器
```

约束：macOS 的两个目标只能在 macOS 上构建（`codesign`、`hdiutil`、`ditto`）；Linux 和 Windows 的目标可以在
任意系统上构建。在 macOS 上从仓库根目录运行 `npm run release:build -- windows-x64` 时，便携 zip 用系统自带的
`zip` 生成，CI 的 Windows 机器上用 PowerShell 生成。

产物在 `dist/`、`packages/`、`distribution/`，都已被 `.gitignore` 忽略。

---

## 第 3 章：一次性配齐自动发布（2 个 Variables + 1 个 Secret）

入口：源码仓库 → **Settings** → **Secrets and variables** → **Actions**。**Variables** 标签页放明文名称，
**Secrets** 标签页放加密 Token。

### 3.1 npm 可信发布（1 个 Variable，零 Secret）

npm 规定：必须先在 npmjs.com 上有这个包，才能打开它的 Settings 绑定 Trusted Publisher。所以要先用真实 2FA
登录，给 7 个包各发一个极小的 `0.0.0-init` 占位版本，再逐个绑定。之后发布真正的 `0.1.0` 时，`latest` 会自动
指向新版本。

1. **注册 npm 账号并开启 2FA**：在 [npmjs.com](https://www.npmjs.com/) 注册并验证邮箱；头像 → **Account** →
   开启 **Two-Factor Authentication**。你的免费个人作用域就是 `@你的npm用户名`。

2. **在本机为 7 个包占位**。你的 npm 默认源可能不是官方源，所以登录和发布都显式指定官方源。把下面两行的值换成
   你的 npm 用户名和 GitHub 仓库，整段粘贴执行：

   ```sh
   npm login --registry https://registry.npmjs.org/

   NPM_SCOPE="@brein"
   GITHUB_REPO="breinzhang/awstool"

   for pkg in localdevtool-darwin-arm64 localdevtool-darwin-x64 localdevtool-linux-x64 \
              localdevtool-linux-arm64 localdevtool-win32-x64 localdevtool-win32-arm64 localdevtool; do
     dir=$(mktemp -d)
     printf '{"name":"%s/%s","version":"0.0.0-init","license":"Apache-2.0","repository":{"type":"git","url":"git+https://github.com/%s.git"}}\n' \
       "$NPM_SCOPE" "$pkg" "$GITHUB_REPO" > "$dir/package.json"
     npm publish "$dir" --access public --registry https://registry.npmjs.org/
     rm -rf "$dir"
   done
   ```

   这段命令只使用临时目录，不修改项目文件。过程中按提示确认 2FA。

3. **逐个绑定 Trusted Publisher**：打开上面 7 个包各自的 npmjs.com 页面，对**每一个**执行：
   **Settings** → **Trusted Publisher** → **GitHub Actions**，填写：

   | 字段 | 填什么 |
   | --- | --- |
   | Organization or user | `breinzhang` |
   | Repository | `awstool` |
   | Workflow filename | `release.yml`（只填文件名，不要带路径） |
   | Environment name | 留空 |

   ⚠️ 前两项区分大小写，必须与 GitHub 完全一致。

4. **在 GitHub 源码仓库添加 Variable**：**New repository variable** → Name `NPM_SCOPE` → Value `@brein`。
   **Secrets 里不要添加 `NPM_TOKEN`**，可信发布不需要它。

### 3.2 Homebrew Tap（1 个 Variable + 1 个 Secret）

Homebrew 要求个人软件源仓库以 `homebrew-` 开头。发布时流水线会自动往里面写入 `Casks/localdevtool.rb`。

1. **新建第二个公开仓库** `homebrew-localdevtool`。⚠️ 这次**必须勾选 `Add a README file`**：仓库为空时
   GitHub 的文件接口会返回 404。
2. **创建只对这个 Tap 有效的 Fine-grained Token**：GitHub 头像 → **Settings** → 左侧最底部 **Developer settings**
   → **Personal access tokens** → **Fine-grained tokens** → **Generate new token**。
   - Token name：`localdevtool-homebrew-tap`
   - Repository access：**Only select repositories** → 勾选 `homebrew-localdevtool`
   - Permissions → **Repository permissions** → **Contents** → **Read and write**
   - 生成后立刻复制 `github_pat_…`
3. **填回源码仓库**（是 `breinzhang/awstool`，不是 Tap 仓库）：

   | 类型 | Name | Value |
   | --- | --- | --- |
   | Variable | `HOMEBREW_TAP_REPOSITORY` | `breinzhang/homebrew-localdevtool`（不带 `https://github.com/`，不带 `.git`） |
   | Secret | `HOMEBREW_TAP_TOKEN` | 上一步复制的 Token |

### 3.3 发布前核对

| 类型 | Name | 示例值 | 自查 |
| --- | --- | --- | --- |
| Variable | `NPM_SCOPE` | `@brein` | 以 `@` 开头，全小写 |
| Variable | `HOMEBREW_TAP_REPOSITORY` | `breinzhang/homebrew-localdevtool` | 不带 URL，以 `homebrew-` 开头 |
| Secret | `HOMEBREW_TAP_TOKEN` | Fine-grained PAT | 只勾了 Tap 仓库，Contents 可读写 |

以下均**不需要**：`GITHUB_TOKEN`（Actions 自动提供）、`NPM_TOKEN`（走可信发布）、`APPLE_*` / `WINDOWS_*`。

建议顺手在 **Settings → Code security** 里开启 **Private vulnerability reporting**，让 [SECURITY.md](../SECURITY.md)
里描述的私下报告入口可用。

---

## 第 4 章：正式发布第一个版本 `v0.1.0`

1. 打开仓库 → **Actions** → 左侧 **Release** → **Run workflow**，Branch 选 `main`。
2. **Publish 勾选上**，点 **Run workflow**。
3. 等待全部变绿。`Publish` 内部按这个顺序执行，任何一步失败都可以直接 **Re-run failed jobs**：

   | 步骤 | 做什么 |
   | --- | --- |
   | Create the draft GitHub release | 按 `CHANGELOG.md` 的 `0.1.0` 小节生成说明，创建草稿并上传 13 个文件；标签此时还不存在则在当前提交上创建 |
   | Publish npm packages | 先发 6 个平台包，再发启动器包，`latest` 从 `0.0.0-init` 更新为 `0.1.0`，并附带 Provenance |
   | Publish the GitHub release | 把草稿公开 |
   | Update the Homebrew tap | 写入带 SHA-256 的 `Casks/localdevtool.rb` |

---

## 第 5 章：以后每次发新版

平时的提交只跑 CI，不会发布。要发版时，在项目目录执行：

```sh
# 1. 确认 CHANGELOG.md 的「Unreleased」下已经写好本次变更（没有条目时下一步会拒绝执行）

npm run release:version -- 0.1.1        # 2. 同步 7 个构建文件的版本号，并把 Unreleased 切成「0.1.1 - 日期」
git add -A
git commit -m "Release 0.1.1"
git tag v0.1.1

git push origin main v0.1.1             # 3. 推送提交和标签，发布自动开始
```

推送后不需要再点任何东西。`plan` 这一步会核对标签与 `build/config.yml` 的版本号，两者不一致时直接失败，不会
构建出版本号错误的安装包。

---

## 第 6 章：亲自验收三个渠道

把 `breinzhang` 和 `@brein` 换成你的真实值。

### 6.1 npm（含无法访问 GitHub 的工作机）

```sh
npm install -g @brein/localdevtool
localdevtool --version      # 输出 localdevtool 0.1.0，并已顺带校验本机平台包完整
localdevtool                # 打开窗口
```

工作机安装前确认：

- **Node.js 18 及以上**：`node -v`。
- **npm 源能同步到公网新包**：`npm config get registry`。官方源或会自动同步 npmjs.org 的镜像源都可以，发包后
  等几分钟；完全离线的私有源需要确认它允许同步 `@你的用户名/*`。
- **不要禁用可选依赖**：如果提示缺少平台包（`--no-optional` / `--omit=optional`），按提示补装对应的平台包。
- **运行环境**：Windows 需要 Edge WebView2 Runtime（Windows 11 和更新过的 Windows 10 自带）；Linux 需要
  GTK 4 和 WebKitGTK 6.0。
- 以后升级：`npm install -g @brein/localdevtool@latest`。

### 6.2 GitHub Releases

打开 `https://github.com/breinzhang/awstool/releases`，确认 `v0.1.0` 及 13 个文件。下载后可以用
`SHA256SUMS.txt` 核对：`shasum -a 256 -c SHA256SUMS.txt --ignore-missing`。

- **macOS**：按芯片下载对应的 `.dmg`，把 `LocalDevTool.app` 拖进「应用程序」。首次打开：完成或取消提示后，
  打开 **系统设置 → 隐私与安全性** → 底部点 **仍要打开**。如果 macOS 15 及以上提示「已损坏」，在终端执行一次
  `xattr -cr /Applications/LocalDevTool.app`。
- **Windows**：运行 `…-windows-x64-setup.exe`；出现 SmartScreen 时点「更多信息 → 仍要运行」。也可以用
  `…-portable.zip` 免安装运行。
- **Linux**：`sudo apt install ./LocalDevTool-0.1.0-linux-x64.deb` 或
  `sudo dnf install ./LocalDevTool-0.1.0-linux-x64.rpm`，然后从应用菜单启动，或运行 `localdevtool`。

### 6.3 Homebrew

先确认 `https://github.com/breinzhang/homebrew-localdevtool` 里出现了 `Casks/localdevtool.rb`，然后在 macOS 上：

```sh
brew install --cask breinzhang/localdevtool/localdevtool
brew upgrade --cask localdevtool      # 以后升级
```

首次打开的放行方式与上面相同。

### 6.4 核对 README 里的安装命令

`README.md` 和 `README.zh-CN.md` 里的安装命令、徽章，以及 npm 包页面用的
`packaging/npm/localdevtool/README.md`，都按你的真实 scope 和仓库名写好。如果实际值不同，改完提交即可，
不改版本号不会触发发布。

---

## 第 7 章：出错了别慌——排错速查表

在 **Actions → Release** 点开红色的运行，再点变红的方块，看第一条报错。

| 报错或位置 | 最常见的原因 | 怎么修 |
| --- | --- | --- |
| plan：`NPM_SCOPE is not set` | 没添加 Variable，或误加到了 Secrets | 在 **Variables** 添加 `NPM_SCOPE` |
| plan：`NPM_SCOPE must look like "@your-name"` | 漏了 `@`，或含大写、点号 | 改成全小写并以 `@` 开头 |
| plan：`HOMEBREW_TAP_REPOSITORY must look like …` | 写了完整 URL、带了 `.git`，或没有 `homebrew-` 前缀 | 改成 `用户名/homebrew-localdevtool` |
| plan：`HOMEBREW_TAP_TOKEN is missing` | 没添加 Secret | 在 **Secrets** 添加 |
| plan：`info.version is 0.1.0, expected 0.1.1` | 标签与 `build/config.yml` 的版本号不一致 | `npm run release:version -- 0.1.1`，提交后重新打标签 |
| plan：`CHANGELOG.md has no "## [0.1.1]" section` | 版本号改了，但 CHANGELOG 没切小节 | 同上，用 `release:version` 改版本号 |
| plan：`still has the placeholder bundle identifier` | `build/darwin/Info.plist` 里还是 `com.example.` | 填一个真实的 Bundle ID |
| 本机：`CHANGELOG.md lists nothing under "Unreleased"` | 没有写本次变更 | 在 `Unreleased` 下补条目 |
| Build windows：`makensis: command not found` | NSIS 没装上 | 查看 **Install NSIS** 步骤的输出后重跑 |
| Assemble：`dist/<目标>/<文件> is missing` | 某个平台的产物缺失或没下载到 | 重跑失败的 Build 任务，再 **Re-run failed jobs** |
| Publish npm：`npm 10.x is too old for trusted publishing` | **Update npm** 步骤没成功 | 查看该步骤输出后重跑 |
| Publish npm：`… is missing from distribution/npm` | 没有集齐 6 个平台的包 | 同「Assemble：… is missing」 |
| Publish npm：`ENEEDAUTH` / `401` / `403` / `404` | ① 某个包忘了占位或忘了绑 Trusted Publisher；② 用户名、仓库名大小写不符；③ Workflow filename 填成了带路径的名字；④ Secrets 里残留了 `NPM_TOKEN` | 逐个核对 **7 个包** 的 Trusted Publisher：用户名和仓库名与 GitHub 一致，文件名只填 `release.yml`，Environment 留空；删掉 `NPM_TOKEN` |
| Publish npm：`422` 或 provenance repository mismatch | 仓库不是 Public | 把源码仓库设为 Public |
| Create the draft GitHub release：`points to …, but this run built …` | 标签指向的是另一个提交 | 不要复用这个标签：升一个小版本重新发布 |
| Update the Homebrew tap：`HTTP 404` | Tap 仓库是空的（建仓库时没勾 README） | 在 Tap 仓库里新建一个 `README.md` 后重跑 |
| Update the Homebrew tap：`HTTP 403` | Token 没勾选 Tap 仓库，或没给 Contents 读写权限 | 重新生成 Token 并替换 `HOMEBREW_TAP_TOKEN` |
| Update the Homebrew tap：`HTTP 409` | 推送时文件被别的提交改了 | 直接重跑 |
| 前面都绿了，只有 Publish 红 | 配置问题或网络抖动 | **不要去 npm 删包。** 修好配置后，回到这次运行点 **Re-run failed jobs**：已在 npm 上的版本会被跳过；草稿 Release 里的文件会重新上传，已公开的 Release 只补缺失的文件 |
| 已经发布出去但发现有 Bug | — | 不要删旧版本复用版本号。修好后升一个小版本重新发布 |

---

## 日常维护

- **npm 渠道**：使用可信发布，没有长期 Token，不需要维护。
- **Homebrew 渠道**：`HOMEBREW_TAP_TOKEN` 有有效期。到期后发布会在最后一步报 `401` / `403`：重新生成一把
  同权限的 Token 替换掉，再 **Re-run failed jobs** 即可。
- **升级 Wails**：`go.mod` 里的 Wails 版本要和 `release.yml` 顶部的 `WAILS_VERSION` 保持一致，
  README 的开发环境说明里也要同步。
- **LocalStack 版本**：CI 在 `ci.yml` 里固定了 LocalStack 镜像版本，升级时一起改。

---

## 附录：签名与公证

当前流程固定使用 ad-hoc 签名的 macOS 应用和未签名的 Windows 安装包，用户首次打开时需要手动放行一次。
`.github/workflows/release.yml` **没有**读取 Apple 或 Windows 证书 Secret 的步骤，所以仅仅在 GitHub 里添加
`APPLE_*` 或 `WINDOWS_*` 不会改变构建结果。

以后如果开通了 Apple Developer Program（99 美元/年）或购买了 Windows 代码签名证书，需要在
`scripts/release/build-target.sh` 里接入签名，Wails 已经提供了对应的任务：

- macOS：`wails3 task darwin:sign:notarize`，签名身份和公证凭据通过 `wails3 setup` 或命令行参数提供。
- Windows：`wails3 task windows:sign` 和 `windows:sign:installer`。

这部分接入后，记得同时更新 README 的「首次启动的说明」和本文的费用清单。
