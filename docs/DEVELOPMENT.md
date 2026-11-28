# LocalDevTool 开发文档

## 设计原则（写 UI 前先读这两条）

1. **视觉打磨与交互完整性**。设计在视觉上经过精心打磨，具有清晰的视觉层级；所有交互元素正常工作并提供视觉反馈与空状态；交付前检查核心功能，针对最薄弱的环节再打磨一轮，确保最终结果正确渲染且没有控制台错误。

2. **布局自解释，不加小字注释**。避免不必要的辅助标签与说明，让布局本身发挥解释作用。需要解释的表单，靠字段名、占位符与位置关系说清楚；规则类信息放进校验失败时的报错消息，而不是常驻界面的灰字。

这两条是硬约束：AI 或人新增界面时少加一堆小字注释，把精力放回 UI 和交互上。评审标准——新增灰字说明前先问"这个信息能不能用布局表达"；交付标准——核心链路点得通、空态有引导、无 console 报错。

## 界面规范

整套界面只有一套实现方式：`frontend/src/components/ui/` 的组件库 + `frontend/src/styles/tokens.css` 的设计令牌。
新界面一律组合这些组件，不另起样式、不引入第二个组件库。

- **版式**：三栏（服务导航 200px · 资源列表 320px · 详情），靠留白与对齐分层。禁止大框套小框、
  嵌套卡片和多余分割线；表格没有行线，列表没有描边。禁止标语、副标题、徽标和解释性文字——
  状态用一句 EmptyState 表达，规则写进校验报错。
- **色彩**：约 90% 黑白灰 + 单一强调色 `--accent`（主按钮、关键数据、选中标记）。没有语义红/绿：
  危险操作与报错靠图标、文案和确认框区分。浅色为默认，`html.dark` 整套令牌反转。
- **字体**：全局 Geist（`src/assets/fonts/` 内的可变字体，随应用分发；等宽用 Geist Mono）。
  标题 18px/600，正文 16px 或 14px、400–500，不出现其它字号。主文字 `#181818`，次要文字 `#6A6A6A`。
- **间距**：全部取 4px 的整数倍（`--s1`…`--s16`），整体比常规界面宽松约 1.5 倍。控件高 40px。
- **圆角**：按层级在 8–40px 之间——控件 12、浮层/菜单 16、小弹窗 16、中弹窗 24、大弹窗 32–40。
- **图标**：Reicon（`reicon-vue`，集中在 `ui/icons.ts`），经 `AppIcon` 渲染：图标本体 18px、线宽 1.5px，
  居中于 24×24 的透明外框。
- **按意图显示**：次要操作平时隐藏，悬停、聚焦或开始操作该区域时才出现（`.reveal` + `.reveal-host`）：
  列表行的「⋯」、表格行的复选框与操作、Redis 值改动后才出现的「保存」、前缀过滤框。次要设置收进
  「⋯」菜单，而不是平铺在工具栏。
- **多级菜单**：`AppMenu` 支持任意层级。悬停 150ms 才展开子菜单，离开 250ms 后才收起，期间鼠标落在
  「上一次位置—子菜单上下角」构成的三角形内时保持子菜单并忽略途经的菜单项（安全三角区）。
- **验收**：以真实渲染为准——写完必须在浏览器里看对齐、换行、留白、遮挡，浅色与深色各看一遍，
  并确认 `window.__errors`（开发构建）为空。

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
frontend/src/components  三个服务视图 + 自建组件库（ui/）+ CodeMirror 6
frontend/src/lib         state / theme / feedback / menu / format
frontend/src/styles      设计令牌与全局样式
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
- **Vue 侧风格**：`<script setup>` + `components/ui` 组件库；表单一律 `v-model`。列表页必有 loading、
  空态（EmptyState）与操作反馈（`lib/feedback.ts` 的 toast / confirm / prompt）；危险操作先 `confirm()`
  二次确认。行级与次要操作放进 `AppMenu`（配合 `useAnchoredMenu()`），不平铺按钮。
- **颜色、字号、间距只引用令牌**：组件里不写十六进制颜色和任意像素值，缺令牌先在 `tokens.css`
  里补（浅色、深色各一份）。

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
