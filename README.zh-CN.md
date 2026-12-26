<p align="center">
  <img src="assets/icon.png" alt="anyclient 图标" width="96" height="96" />
</p>

<h1 align="center">anyclient</h1>

<p align="center">
  S3 / DynamoDB / Redis / MySQL 与 AWS Aurora 桌面图形客户端 —— 兼容 AWS、LocalStack、DynamoDB Local、MinIO 以及任意兼容端点。
</p>

<p align="center">
  <a href="README.md">English</a> | <strong>简体中文</strong>
</p>

<p align="center">
  <a href="../../actions/workflows/ci.yml"><img src="https://github.com/breinzhang/anyclient/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="../../releases/latest"><img src="https://img.shields.io/github/v/release/breinzhang/anyclient" alt="Release" /></a>
  <a href="https://www.npmjs.com/package/@brein/anyclient"><img src="https://img.shields.io/npm/v/@brein/anyclient" alt="npm" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue.svg" alt="License: Apache-2.0" /></a>
  <a href="#安装"><img src="https://img.shields.io/badge/platforms-macOS%20Apple%20Silicon%20%C2%B7%20Windows%20x64-blue.svg" alt="Platforms" /></a>
</p>

---

anyclient 是一个原生桌面应用，基于 Go、Wails 和 Vue 3 构建。每个服务维护自己的连接列表，
LocalStack、DynamoDB Local、MinIO、本地 Redis、MySQL、亚马逊 AWS Aurora 与真实 AWS 账号可以在同一个窗口里并存、随时切换。

> 界面文案目前只有简体中文。

## 目录

- [功能](#功能)
- [安装](#安装)
- [快速上手](#快速上手)
- [配置](#配置)
- [开发](#开发)
- [发布](#发布)
- [已知限制](#已知限制)
- [许可证](#许可证)

## 功能

- **按服务独立管理连接。** DynamoDB、S3、Redis、MySQL / Aurora 各有一份连接列表和各自的「使用中」选择，
  端点可以随意搭配。连接测试使用服务原生探测（ListTables、ListBuckets、PING、SELECT VERSION()），
  DynamoDB Local、MinIO 这类不带 STS 的端点同样能测通。
- **DynamoDB**
  - 表：列表、详情（主键、GSI）、创建（含 GSI）、删除。
  - 条目：Scan 与 Query 分页（分区键、可选的排序键条件、选择 GSI），单条增删改查。
  - 条目编辑器可在 JSON、DynamoDB JSON、表单三种模式之间切换而不丢数据，大数精度完整保留，包括超过
    2^53 的数值。
  - 批量操作：多选删除、导入 JSON Lines（普通 JSON 或 DynamoDB JSON，坏行标注行号）、按主键批量查询
    并列出未命中的键。未处理的条目自动重试，带实时进度。
- **S3**
  - Bucket：列表、创建、删除。非空 Bucket 不会被删除。
  - Object：按前缀浏览并分页，上传（超过 5 MB 自动分片），通过原生保存对话框下载，删除、批量删除、
    跨 Bucket 复制。
  - 上传和下载的实时进度。
- **Redis**（standalone 与 cluster）
  - Key：SCAN 配合 glob 模式浏览，每个 Key 旁标注类型与 TTL；批量删除、重命名、设置或移除 TTL。
  - 值：查看并编辑 string、hash、list、set、zset、stream，hash 与 zset 支持按字段编辑。
  - 命令控制台：执行任意 Redis 命令，支持引号参数解析、命令补全、历史记录与文本/JSON 视图。
  - 概览：模式（cluster 显示节点数）、版本、内存、Key 数量。
- **MySQL 与亚马逊 AWS Aurora（MySQL 兼容）**
  - 连接能力：支持标准 MySQL 与 AWS Aurora 双模式、密码或 AWS IAM 数据库令牌认证（复用 AWS Profile / SSO
    或静态凭证）、一键发现 AWS Aurora 集群、内置 AWS RDS 官方 CA 证书链、Writer / Reader 节点切换、
    只读保护以及 SSH 跳板机隧道（密码或私钥）。
  - 对象浏览器：按数据表（支持展开预览列与主键）、视图、存储过程、函数与触发器分类浏览，支持查看 DDL。
  - 数据网格与表设计：分页浏览、服务端筛选排序、双击单元格原地编辑并原子提交、行增删改、新增/删除列、
    清空表、导出 SQL Dump / CSV / JSON 以及 Mock 测试数据生成。
  - SQL 控制台与 ER 关系图：基于 CodeMirror 6 的全库表列自动补全、光标单条执行（`Cmd/Ctrl+Enter`）与全部执行
    （`Shift+Cmd/Ctrl+Enter`）、EXPLAIN、SQL 格式化、导入 `.sql` 文件、无 `WHERE` 条件 `UPDATE`/`DELETE`
    安全确认，以及基于外键自动绘制的可缩放交互式 SVG ER 关系图。
- 深色与浅色主题。

## 安装

| 渠道 | 安装方式 |
| --- | --- |
| npm（macOS M 系列芯片、Windows x64） | `npm install -g @brein/anyclient`，然后运行 `anyclient` |
| GitHub Releases | [下载](../../releases/latest) macOS DMG 或 Windows x64 安装包 |

各平台的要求：

| 平台 | 架构 | 依赖 |
| --- | --- | --- |
| macOS 12 及以上 | Apple Silicon (M 系列芯片) | — |
| Windows 10 及以上 | x64 (amd64) | [Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)，Windows 11 已自带 |

首次启动的说明：

- **macOS。** 应用使用 ad-hoc 签名，没有 Apple 开发者证书。如果 macOS 拒绝打开，前往
  *系统设置 → 隐私与安全性*，点「仍要打开」。如果 macOS 15 及以上提示应用已损坏，执行一次
  `xattr -cr /Applications/anyclient.app` 即可。
- **Windows。** SmartScreen 会提示发布方未知，选择「更多信息 → 仍要运行」。
- **npm。** 需要 Node.js 18 及以上。对应平台的程序以可选依赖的形式安装，没有安装脚本，除了这些包之外
  不会再下载任何东西。macOS 上应用包会解压到 `~/Library/Caches/anyclient/<版本>`，并通过 `open`
  启动，终端立即恢复可用；Windows 上同样是后台启动。`anyclient --version` 会检查本机平台的包是否已安装且完整。

## 快速上手

1. 启动要用的服务，例如：

   ```sh
   docker run -d -p 4566:4566 localstack/localstack           # DynamoDB + S3
   docker run -d -p 8000:8000 amazon/dynamodb-local           # 仅 DynamoDB
   docker run -d -p 9000:9000 minio/minio server /data        # S3
   docker run -d -p 6379:6379 redis                           # Redis
   docker run -d -p 3306:3306 -e MYSQL_ROOT_PASSWORD=root mysql:8.4  # MySQL
   ```

2. 在左侧选择一个服务，点 **管理连接** → **新建连接**。填写名称和端点：

   | 字段 | DynamoDB 与 S3 | Redis |
   | --- | --- | --- |
   | Endpoint | 服务地址，留空即真实 AWS。 | 每行一个地址，多行即为 cluster 连接。 |
   | 凭证 | Region、Access Key、Secret Key。打开 **LocalStack** 开关会自动填入 `test` 凭证。Session Token 可选。 | 用户名与密码，均可选。cluster 模式会忽略 DB 编号。 |
   | 选项 | 仅 S3：寻址风格，MinIO 需要用 path-style。 | — |

3. 点 **测试连接**，保存，然后在顶部的下拉框里选中这个连接。

使用 AWS SSO 时，先在终端运行 `aws sso login --profile dev`。在 DynamoDB 或 S3 的连接表单里，
将「凭证来源」设为 **AWS Profile**，选择 `dev`，再测试并保存连接。Region 留空时沿用 AWS 配置。
如果 SSO 会话过期，重新运行同一条登录命令即可重试。

## 配置

所有连接保存在一个 JSON 文件里：

| 平台 | 位置 |
| --- | --- |
| macOS | `~/Library/Application Support/anyclient/config.json` |
| Windows | `%AppData%\anyclient\config.json` |

```json
{
  "active": { "dynamodb": "localstack", "s3": "minio", "redis": "local" },
  "dynamodb": [
    { "name": "localstack", "endpointURL": "http://localhost:4566", "region": "us-east-1",
      "accessKeyID": "test", "secretAccessKey": "test", "isLocalStack": true, "pathStyle": false }
  ],
  "s3": [
    { "name": "minio", "endpointURL": "http://localhost:9000", "region": "us-east-1",
      "accessKeyID": "minioadmin", "secretAccessKey": "minioadmin", "isLocalStack": false, "pathStyle": true }
  ],
  "redis": [
    { "name": "local", "addrs": ["127.0.0.1:6379"], "db": 0, "cluster": false }
  ]
}
```

文件在首次保存时以仅限本用户读写的权限创建。`active` 记录每个服务当前选中的连接。早期版本把所有 AWS
服务放在同一个 Profile 里的配置，会在下次启动时自动迁移。

## 开发

### 环境准备

- Go 1.26 及以上，Node.js 22 及以上。
- Wails v3 CLI 和 Task：

  ```sh
  go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
  go install github.com/go-task/task/v3/cmd/task@latest
  ```

- macOS：Xcode Command Line Tools。

### 运行与构建

```sh
git clone https://github.com/breinzhang/anyclient.git
cd anyclient

wails3 dev                        # 开发模式，热重载
wails3 task build                 # 构建当前平台的生产版本，输出到 bin/

wails3 task common:generate:bindings   # 修改 Go 服务之后执行
```

前端只通过 `frontend/bindings` 里生成的绑定调用 Go；服务的签名一变就要重新生成。

### 测试与检查

```sh
go test -race ./internal/...          # LocalStack 监听在 :4566 时会一并跑集成测试
golangci-lint run ./internal/...
cd frontend && npm run build          # vue-tsc 类型检查与生产构建
```

`AWSTOOL_REAL_AWS=1 go test ./internal/...` 会对真实 AWS 跑一个最小子集。它会创建并清理临时资源，
使用你环境里的凭证。

### 在浏览器里调试

设置 `AWSTOOL_HTTP_ADDR` 后，界面和 IPC 会暴露在 HTTP 上，可以用普通的浏览器工具操作：

```sh
AWSTOOL_HTTP_ADDR=:9345 ./bin/anyclient       # 然后打开 http://localhost:9345
wails3 task build:server                       # 或者构建一个没有窗口的无头版本
```

原生文件对话框和进度事件只在桌面窗口里生效。

### 项目结构

```
main.go                  Wails v3 入口，注册 6 个 Service
internal/profile         按服务的连接配置存储、CRUD 与迁移
internal/awscfg          aws.Config 构造
internal/ddb             DynamoDB：表、条目、分页、批量
internal/s3svc           S3：Bucket、Object、传输进度
internal/redissvc        Redis：SCAN、各类型编辑、命令控制台、TTL（standalone 与 cluster）
internal/mysqlsvc        MySQL 与 AWS Aurora：对象浏览、数据网格、SQL 控制台、ER 图、IAM 认证、SSH 隧道
internal/itemedit        JSON、DynamoDB JSON 与表单属性之间的转换
internal/httpdev         供浏览器调试的 HTTP transport
frontend/src             Vue 3 + 自建 UI 组件库 + CodeMirror 6
frontend/bindings        生成的 TypeScript 绑定，不要手改
build/                   Wails 构建资源与各平台打包配置
packaging/               npm 打包模板
scripts/release/         构建与发布自动化
```

## 发布

推送 `v*` 标签会触发[发布流水线](../../actions/workflows/release.yml)：2 个构建任务（`macos-arm64` 与 `windows-x64`）产出对应平台安装包，
随后统一组装，发布到 GitHub Releases 和 npm（可信发布，不保存 Token）。手动触发时只构建
并把分发包作为附件供检查，除非勾选 *Publish*。

## 已知限制

- 界面只有简体中文。
- 凭证以明文保存在配置文件里，尚未对接系统凭据存储。
- 安装包没有 Apple 开发者证书签名或 Windows 代码签名证书，所以首次启动会有系统提示。
- 没有自动更新，请通过你安装时使用的渠道升级。

## 许可证

[Apache License 2.0](LICENSE)。第三方组件及其许可证见 [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md)。

anyclient 基于 [Wails](https://v3.wails.io)、[Vue 3](https://vuejs.org)、
[CodeMirror 6](https://codemirror.net)、
[AWS SDK for Go v2](https://github.com/aws/aws-sdk-go-v2) 和 [go-redis](https://github.com/redis/go-redis) 构建。
