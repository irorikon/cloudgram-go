# AGENTS.md

本文件为在本仓库中工作的编码 Agent 提供上下文与约定。修改代码前请先通读本文件与 `README.md`（用户向文档，含配置、API、常见问题）。

## 项目概览

CloudGram-GO 是以 Telegram 频道为存储后端的网页云盘：元数据（频道、文件、分片、账户、设置）存本地数据库（SQLite / MySQL / PostgreSQL），文件内容分片存 Telegram 频道（Bot API 单文件 20MB 上限，前端按片上传后合并）。

- 后端：Go（Gin + GORM），单二进制运行，同源托管根目录 `./dist`（`dist/` 被 `.gitignore` 忽略，需构建前端后复制）。
- 前端：Vue 3 + TypeScript + Vite + Tailwind CSS v4 + Pinia（`cloudgram-frontend/`）。
- 可选 Redis 缓存：只做加速，所有异常都降级为直查数据库。
- 鉴权：单用户账户（bcrypt）+ JWT（登录 / 刷新 / 登出；改用户名或密码后旧令牌失效）；访客只读接口按 IP 限流；WebDAV 只读挂载（Basic 认证，写 / 加锁类方法返回 `405`）。
- 回收站：软删除（`model.File` 的 `TrashedAt` + `TrashGroupID`），常规读取路径（列表 / 详情 / 下载 / 访客 / WebDAV）不可见；支持整组恢复（重名自动改名）、彻底删除与清空。移入回收站不删除 Telegram 消息，仅彻底删除 / 清空时按 `delete_with_tg` 删除分片消息。
- 配置优先级：显式命令行参数 > YAML 配置文件 > 内置默认值。`guest` / `webdav` 的 `enabled` / `channel_id` / `directory` 由「系统设置」页面写回本机 `config.yaml`（不写数据库），写回时保留原文件注释与键序。
- 版本号：`config/config.go` 的 `Version` 与 `cloudgram-frontend/package.json` 的 `version` 同步维护，功能变更时同步更新 `README.md`（仓库没有单独的 CHANGELOG）。

## 常用命令

```bash
# 后端（在仓库根目录）
gofmt -l .                        # 格式检查，提交前应为空
go build ./...                    # 编译全部包
go vet ./...                      # 静态检查
go test ./...                     # 全部测试（不依赖网络 / 外部服务）
go test -race ./cache/... ./service/... ./initialize   # 缓存与并发相关测试
go build -o cloudgram-go ./main.go && ./cloudgram-go --token '<token>'

# 前端
cd cloudgram-frontend
npm install
npm run dev                       # http://localhost:5173，/api 代理到 :5244
npm run build                     # vue-tsc -b && vite build（唯一的类型检查 / 构建入口）
rm -rf ../dist && cp -r dist ../dist   # 构建产物同步到后端托管目录
```

- 前端没有独立的 lint 脚本，静态检查靠 `npm run build` 中的 `vue-tsc -b`。
- 改前端后必须重新构建并同步根目录 `dist/`，后端才托管新页面。
- Docker 构建（`Dockerfile`）会把根目录 `dist/` 打进镜像，builder 为 `golang:1.27-alpine`（必须满足 `go.mod` 的 go 1.27.5），运行阶段 alpine 非 root，`entrypoint.sh` 把环境变量转为命令行参数；多架构用 `./build-multiarch.sh`。

## 代码地图

后端：

| 路径 | 职责 |
| --- | --- |
| `main.go` | 启动流程、flag 注册与覆盖（`registerFlags` / `applyFlagOverrides` / `loadConfig`）；`main_test.go` 覆盖参数优先级 |
| `config/` | `Config` 结构、默认值、YAML 加载与回写（`persist.go` 只改写指定字段并保留注释与键序）、Redis URL 解析 |
| `initialize/` | 数据库迁移与初始账户、路由装配（`router.go`，含前端 CSP 与 SPA 回退）、Redis、JWT 密钥、HTTP server（优雅关闭）、静态 `dist` |
| `router/` | 各分组路由与中间件：公开 `/api`、JWT 组、`guest`（限流）、`webdav`（独立前缀，不在 `/api` 下） |
| `controller/<domain>/` | 只做参数解析与响应封装，业务逻辑在 `service/`（`controller/file/trash.go` 为回收站） |
| `service/` | `account`、`channel`、`file`（`file.go` 常规、`trash.go` 回收站）、`settings`、`telegram`（删除消息与重试结果）、`webdav`（只读 fs） |
| `model/` | GORM 模型、`request/`、`response/` |
| `cache/` | Redis 封装与键定义（`keys.go`：`cloudgram:channel:*`、`cloudgram:file:*`、`cloudgram:guest:scope:*`、`cloudgram:webdav:scope:*`、`cloudgram:account:single` 等）；`cache/cachetest` 提供内存假 Redis（RESP2） |
| `middleware/` | JWT、限流、bodylimit、timeout、CORS、安全响应头、错误处理 |
| `utils/` | JWT claims、加密、内容类型 / 目录校验等 |

前端（`cloudgram-frontend/src/`）：

- `views/`：`LoginView`、`HomeView`、`TrashView`、`AboutView`、`NotFoundView`
- `components/`：通用组件；`components/preview/` 为各类型在线预览
- `api/`：按域封装的请求函数；统一经 `utils/request.ts`（`API_BASE_URL` 默认 `/api`，响应 `{code, message, data}`，`RequestError`）
- `store/`：Pinia（user / channel / guest / breadcrumb）
- `router/index.ts`：需登录 / 访客只读拦截（`/trash` 要求登录，访客模式不可用）
- `style.css`：Tailwind v4 `@theme` 与 light / dark CSS 变量；主题由 `utils/theme.ts` 设置 `html[data-theme]`，首屏脚本在 `public/theme-init.js`（同一 localStorage key：`cloudgram-theme`）

## 约定与注意事项

- 注释与用户可见的页面文案用中文；接口层错误信息多为英文（如 `errors.New("file not found")`），个别恢复冲突提示为中文，保持一致即可。提交信息沿用 `feat:` / `fix:` / `update:` 等前缀加中文摘要（参考 `git log`）。
- 前端调用后端一律走 `utils/request.ts`，不要在组件里直接用 `axios` / `fetch`；轻提示统一使用 `utils/toast.ts`。
- 缓存：新增 / 修改写操作时必须主动失效相关缓存键（参考各 service 的 `invalidate*` 函数与 `cache/keys.go`）；不要缓存敏感值（JWT 密钥只在启动时读取）。
- 安全：前端 CSP 在 `initialize/router.go`（`script-src 'self'`、`style-src` 允许内联），不要新增内联 `<script>`；文件流与 WebDAV 响应设置 `Content-Security-Policy: default-src 'none'; sandbox`；Office / EPUB 等解析内容必须经 DOMPurify 净化，HTML / SVG 不内联执行，`iframe` 加 `sandbox`；不要信任代理头（`server.trusted_proxies` 为空时不信任任何代理头）。
- 删除语义：`POST /api/file/delete` 只做软删除并忽略 `delete_with_tg`；删除 Telegram 分片只在回收站 `trash/delete`、`trash/clear` 且 `delete_with_tg` 为真时发生，失败信息通过 `telegram.TelegramDeleteResult` 汇总返回。
- 测试：
  - `go test ./...` 不得访问网络或依赖外部服务；数据库用 `t.TempDir()` 下的 SQLite；
  - Telegram 相关测试用 `httptest.NewServer` 假 Bot API + `telego.WithAPIServer`（见 `service/telegram/telegram_test.go`）；
  - 缓存测试用 `cachetest.Enable(t)`，覆盖「改库后命中缓存未回查」「写后失效」等模式；
  - 回收站测试在 `service/file/trash_test.go`、`trash_restore_test.go`、`trash_conflict_test.go`；
  - 路由 / 中间件 / WebDAV 改动后跑 `go test ./initialize/... ./router/... ./controller/...`（覆盖 CSP、保留路径前缀、只读 405 等）。
- 配置写回（`config/persist.go`）只允许改 `webdav` / `guest` 的 `enabled` / `channel_id` / `directory`，不要破坏注释与键序（`config/persist_test.go` 有断言）。
- 不要提交运行产物：根目录 `dist/`、`config.yaml`、`cloudgram.db`、日志等已在 `.gitignore`；`cloudgram-frontend/dist` 同样被忽略。
- 环境限制：本地可能没有 `docker` 命令，验证 Docker 变更可用等价的交叉编译（`CGO_ENABLED=0 GOOS=linux GOARCH=amd64|arm64 go build -tags netgo ./...`）并检查 `Dockerfile` 基础镜像标签与 `go.mod` 版本匹配。
