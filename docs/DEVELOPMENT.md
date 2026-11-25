# LocalDevTool 开发文档

## 设计原则（写 UI 前先读这两条）

1. **视觉打磨与交互完整性**。设计在视觉上经过精心打磨，具有清晰的视觉层级；所有交互元素正常工作并提供视觉反馈与空状态；交付前检查核心功能，针对最薄弱的环节再打磨一轮，确保最终结果正确渲染且没有控制台错误。

2. **布局自解释，不加小字注释**。避免不必要的辅助标签与说明，让布局本身发挥解释作用。需要解释的表单，靠字段名、占位符与位置关系说清楚；规则类信息放进校验失败时的报错消息，而不是常驻界面的灰字。

这两条是硬约束：AI 或人新增界面时少加一堆小字注释，把精力放回 UI 和交互上。评审标准——新增灰字说明前先问"这个信息能不能用布局表达"；交付标准——核心链路点得通、空态有引导、无 console 报错。

## 架构

```
main.go                  Wails v3 入口，注册 5 个 Service
internal/profile         按服务的连接配置存储 + 连接 CRUD（见下）
internal/awscfg          aws.Config 构造（连接级 Endpoint / 静态凭证 / PathStyle）
internal/ddb             DynamoDB 服务：表 / Item CRUD / 分页 / 批量 + TestConn(ListTables)
internal/s3svc           S3 服务：Bucket / Object / 进度事件 + TestConn(ListBuckets)
internal/redissvc        Redis 服务：SCAN / 各类型 CRUD / TTL / 重命名 + TestConn(PING)，standalone 与 cluster
internal/itemedit        三格式转换核心（plain JSON ↔ DynamoDB JSON ↔ FormAttr）
internal/httpdev         AWSTOOL_HTTP_ADDR 启用时暴露 HTTP IPC（浏览器调试 / CI 冒烟）
frontend/src             Vue 3 + Naive UI + CodeMirror 6
```

## 连接模型（按服务独立）

本工具不绑定 AWS。每个服务管理自己的连接列表与激活选择，互不影响，配置持久化在
`<UserConfigDir>/localdevtool/config.json`：

```json
{
  "active": { "dynamodb": "localstack", "s3": "minio", "redis": "local" },
  "dynamodb": [ { "name": "localstack", "endpointURL": "http://localhost:4566", "isLocalStack": true, ... } ],
  "s3":       [ { "name": "minio", "endpointURL": "http://localhost:9000", "pathStyle": true, ... } ],
  "redis":    [ { "name": "local", "addrs": ["127.0.0.1:6379"], "cluster": false, ... } ]
}
```

- DynamoDB 连接：Endpoint（空 = 真实 AWS）、Region、凭证、LocalStack 开关
- S3 连接：同上 + PathStyle（MinIO 等）
- Redis 连接：地址列表（cluster 模式每行一个节点）、用户名/密码、DB（集群模式忽略）
- 旧版单一 `profiles` 格式在首次加载时自动迁移为 DynamoDB + S3 两条独立列表并写回

连接测试用服务原生探测（DDB→ListTables、S3→ListBuckets、Redis→PING），因此
DynamoDB Local、MinIO 这类不带 STS 的兼容端点也能测通。

## 约定

- **后端改动后必须重新生成绑定**：`wails3 task common:generate:bindings`，前端只调用
  `frontend/bindings/**` 生成的函数，不手写 IPC。
- **连接状态统一走 `lib/state.ts`**：`activeDDBConn / activeS3Conn / activeRedisConn`；
  视图 watch 这些 ref 决定加载与空态，不自己持有第二份连接状态。
- **服务接口的第一个参数是连接名**（`connName`），由前端传激活连接的名字；空名代表未激活，
  后端返回错误、前端展示空态而非报错弹窗。
- **Go 侧风格**：与现有包一致——包注释一句话说清职责；导出类型/函数带一行注释；
  错误用 `fmt.Errorf("...: %w", err)` 包上下文。
- **Vue 侧风格**：`<script setup>` + naive-ui；列表页必有 loading、空态（EmptyState）与
  操作反馈（message / dialog）；危险操作走 NPopconfirm / dialog 二次确认。

## 测试

```bash
go test ./internal/...                          # 单测 + LocalStack 集成测试（无 LocalStack 自动 skip）
AWSTOOL_REAL_AWS=1 go test ./internal/...       # 真实 AWS 最小子集
golangci-lint run ./internal/...                # lint（0 issues）
cd frontend && npm run build                    # vue-tsc 类型检查 + vite 构建
```

Redis 服务用 miniredis 覆盖 standalone 与 cluster 两条路径（含各类型 CRUD、TTL、SCAN 分页）。

### 浏览器冒烟

`AWSTOOL_HTTP_ADDR=:9345 go run .` 后用普通浏览器操作完整 UI（资产与 `/wails/runtime`
IPC 暴露在 HTTP 上）。原生文件对话框与进度事件仅在 webview 内生效。
