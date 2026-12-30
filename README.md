# CloudGram-GO

基于 Telegram 频道作为存储后端的网页云盘：文件与目录元数据保存在本地数据库（SQLite / MySQL / PostgreSQL），文件内容以分片方式上传并保存在 Telegram 频道中，通过内置 Web 页面完成浏览、上传、下载、在线预览、回收站管理与访客只读分享。

- 后端：Go（Gin + GORM），单二进制运行，同源托管前端页面
- 前端：Vue 3 + TypeScript + Vite + Tailwind CSS（`cloudgram-frontend/`）
- 可选缓存：Redis（默认关闭，只做加速，不可用时自动降级为查询数据库）

## 功能特性

- **频道存储**：添加 / 检测 / 重命名 / 删除 Telegram 频道，每个频道拥有独立的文件目录树；文件由 Bot 发送到对应频道保存
- **文件管理**：目录浏览、新建目录、重命名、移动、删除、文件详情查询、存在性检查
- **大文件分片上传**：前端按 Bot API 单文件 20MB 限制切片（`upload/chunk`），全部上传后合并（`upload/merge`）并清理临时分片（`upload/cleanup`）
- **下载与在线预览**：流式下载支持 `Range` 断点续传与大文件分片拼接；内置图片（缩放 / 旋转 / 切换）、视频、音频、PDF、Markdown、代码高亮、JSON 树、CSV/TSV、字幕、Word、Excel / ODS、PPTX、EPUB 与字体预览；Office / EPUB 解析结果经 DOMPurify 净化，HTML / SVG 不直接内联执行，ZIP 等压缩包不提供在线预览
- **回收站**：删除即移入回收站（软删除），普通列表 / 详情 / 下载不再可见；支持按原目录整组恢复（重名自动改名）、彻底删除与清空；移入回收站不删除 Telegram 消息，仅彻底删除时可一并删除分片消息
- **访客只读访问**：管理员指定频道与目录，未登录访客可匿名浏览、预览与流式播放，访客接口按 IP 限流
- **账户与鉴权**：单用户账户（bcrypt 哈希），JWT 登录 / 刷新 / 登出；修改用户名或密码后旧令牌立即失效
- **安全加固**：登录与访客接口限流、默认不信任代理头、弱 JWT 密钥自动替换为数据库中的随机密钥、通用安全响应头与前端 CSP
- **系统设置**：系统状态检测、访客访问与 WebDAV 挂载配置、账户信息管理
- **WebDAV 只读挂载**：在「系统设置 → WebDAV」选择频道与目录并开启后，可用 WebDAV 客户端访问 `http://<host>:<port><webdav.prefix>`；支持 `OPTIONS` / `PROPFIND` / `GET` / `HEAD`，Basic 认证（专用账户或系统账户），**只读**（写与加锁类方法返回 `405`）；开关与挂载范围写回本机 `config.yaml`，不写入数据库
- **可选 Redis 缓存**：缓存频道、文件 / 目录列表、文件分片、访客与 WebDAV 范围、账户等查询；写操作主动失效，TTL 兜底，Redis 不可用时自动降级

## 快速开始

### 环境要求

- Go **1.27.5+**（见 `go.mod`）
- Node.js **20.19+ 或 22.12+**（仅构建前端时需要）
- 一个 Telegram Bot Token（从 @BotFather 获取），并把 Bot 拉入用作存储的频道并赋予发言权限
- 可选：Redis（仅在启用缓存时需要）

### 1. 构建前端

后端从运行目录下的 `./dist` 提供页面与静态资源，需先构建前端并放到项目根目录：

```bash
cd cloudgram-frontend
npm install
npm run build
rm -rf ../dist && cp -r dist ../dist
cd ..
```

> `dist/` 已被 `.gitignore` 忽略；`docker build` 同样会把根目录的 `dist/` 打进镜像，构建镜像前需先完成这一步。

### 2. 构建并运行后端

```bash
go build -o cloudgram-go ./main.go
./cloudgram-go --token '你的 Telegram Bot Token'   # 或 ./cloudgram-go -f config.yaml
```

首次启动：`config.yaml` 不存在时用内置默认配置生成一份带注释的配置；自动初始化数据库表结构（默认 SQLite `./cloudgram.db`）；未配置密码时随机生成初始账户（用户名默认 `admin`）密码并在日志中打印一次；JWT 密钥留空或过弱时自动生成随机密钥并保存到数据库。启动后访问 `http://localhost:5244`。

### 3. 前端开发模式（可选）

```bash
cd cloudgram-frontend
npm run dev   # http://localhost:5173，/api 已代理到 http://localhost:5244
```

## Docker 部署

`Dockerfile` 为多阶段构建（构建阶段 `golang:1.27-alpine`，运行阶段 `alpine` 非 root 用户），`entrypoint.sh` 把环境变量转换为命令行参数。

```bash
# 1. 先按「快速开始」构建前端并放到根目录 dist/
# 2. 构建镜像
docker build -t cloudgram-go:latest .
# 3. 运行（示例）
docker run -d --name cloudgram-go -p 5244:5244 \
  -e TELEGRAM_BOT_TOKEN=your_telegram_bot_token \
  -e DB_DSN='file:/app/data/cloudgram.db?cache=shared&mode=rwc' \
  -e LOG_PATH=/app/logs \
  -v "$(pwd)/data:/app/data" -v "$(pwd)/logs:/app/logs" \
  cloudgram-go:latest
```

或修改 `docker-compose.yml` 后 `docker compose up -d`（已包含常用环境变量示例与可选的 Redis 服务）。

> **数据持久化提示**：容器默认数据库路径为工作目录下的 `/app/cloudgram.db`。如需把 SQLite 文件存放到挂载的 `./data` 卷中，请设置 `DB_DSN=file:/app/data/cloudgram.db?cache=shared&mode=rwc`，或通过 `CONFIG_PATH` 挂载 `config.yaml` 并在其中指定 `database.dsn`。

多架构镜像（linux/amd64、linux/arm64、linux/arm/v7）可使用：`./build-multiarch.sh <镜像名> <标签> <是否推送: true|false>`。

## 配置说明

配置来源优先级：**显式命令行参数 > YAML 配置文件 > 内置默认值**。未通过 `-f/--config` 指定配置文件时读取 `./config.yaml`，文件不存在会使用内置默认配置自动生成（带字段注释）；显式指定 `-f` 时文件必须存在且合法，未知字段会报错，便于发现拼写错误。

```yaml
server:
  listen: :5244                 # 监听地址
  debug: false                  # 调试模式（输出 gin 访问日志）
  trusted_proxies: []           # 可信反向代理 IP/CIDR；留空表示不信任任何代理头
auth:
  user: admin                   # 初始账户用户名（仅创建账户时生效）
  password: ""                  # 留空：首次随机生成并打印；显式填写：每次启动同步到数据库（可用于重置密码）
telegram:
  bot_token: ""                 # 留空时 Telegram 相关功能不可用
database:
  type: sqlite                  # sqlite / mysql / postgres
  dsn: file:./cloudgram.db?cache=shared&mode=rwc
redis:
  enabled: false                # 是否启用 Redis 缓存
  addr: 127.0.0.1:6379
  username: ""                  # Redis ACL 用户名，留空使用默认用户
  password: ""
  db: 0
  key_prefix: "cloudgram:"      # 缓存键前缀，共用 Redis 时用于隔离
  ttl: 5m                       # 缓存兜底有效期
log:
  path: ""                      # 日志目录，留空仅输出到控制台
jwt:
  secret: ""                    # 留空或弱密钥时自动生成随机密钥并保存到数据库
  expires_time: 24h
  buffer_time: 1h
  issuer: CloudGram-Go
webdav:
  enabled: false                # 开关与挂载范围由系统设置页面写回
  prefix: /webdav               # 访问路径前缀，修改后需重启生效
  username: ""                  # 专用账户，与 password 同时配置或同时留空；留空沿用系统账户
  password: ""
  channel_id: 0                 # 挂载的频道 ID，0 表示未选择
  directory: ""                 # 挂载目录（相对频道根目录），留空表示整个频道
guest:
  enabled: false                # 开关与访客范围由系统设置页面写回
  channel_id: 0                 # 访客可浏览的频道 ID，0 表示未选择
  directory: ""                 # 访客可浏览的目录（相对频道根目录），留空表示整个频道
```

要点说明：

- `server.trusted_proxies`：只有来自这些 IP/CIDR 的请求才会采用 `X-Forwarded-For` / `X-Real-IP`（用于限流和日志）；留空表示不信任任何代理头，避免伪造代理头绕过限流。
- `auth.password`：显式填写时每次启动都会以该密码为准同步到数据库，可用于忘记密码后的重置；留空时以数据库中的账户为准。
- `jwt.secret`：推荐留空，首次启动自动生成 256 位随机密钥并保存到 `settings.jwt_secret`；如需轮换，删除该记录后重启即可（旧令牌全部失效）。手动配置时请使用不少于 32 位随机字符串，占位密钥会被自动替换。
- `database.type`：支持 `sqlite`、`mysql`、`postgres`，DSN 示例：`user:pass@tcp(mysql-host:3306)/cloudgram?charset=utf8mb4&parseTime=True&loc=Local`、`host=pg-host user=postgres password=pass dbname=cloudgram port=5432 sslmode=disable TimeZone=Asia/Shanghai`。
- `webdav` / `guest`：启用开关与挂载范围在「系统设置」页面修改，全部**写回本机 `config.yaml`**（只改写 `enabled` / `channel_id` / `directory` 三个字段，文件中的注释、键顺序与其它配置保持不变），**不写入数据库**，多个运行环境共用同一数据库时各自以本机配置为准；保存时会校验所选频道与目录是否存在，配置不是通过文件加载时保存会返回错误。`webdav.prefix` 需以 `/` 开头、不能占用 `/`、`/api`、`/assets` 等保留路径，修改后需重启生效。

## Redis 缓存

Redis 为**可选**能力，默认关闭，只做加速；任何 Redis 异常都不会导致接口失败。启用方式（三选一）：

1. 配置文件：设置 `redis.enabled: true` 并配置 `addr` 等字段；
2. 命令行：`./cloudgram-go --redis-url 'redis://[user:password@]host:port/dbnum'`（别名 `--redis`、`-r`）；
3. Docker 环境变量：`REDIS_URL=redis://redis:6379/0`（由 `entrypoint.sh` 转为 `--redis-url`）。

URL 仅支持 `redis://` 协议（不支持 `rediss://`、unix socket、查询参数或片段）；省略端口时使用 `6379`，省略 `/dbnum` 时使用 `0`，`dbnum` 必须为非负整数；用户名、密码中的 `@`、`:`、`/` 等特殊字符需按 URL 规则百分号编码（例如仅填密码写作 `redis://:password@host:6379/0`，IPv6 写作 `redis://[::1]:6379/0`）。`--redis-url` / `REDIS_URL` 优先于配置文件 `redis` 段：覆盖 `addr`、`username`、`password`、`db` 并**强制启用**；URL 无法表达的 `key_prefix`、`ttl` 仍沿用配置文件（默认 `cloudgram:`、`5m`）；URL 格式错误时启动失败并给出明确提示。

缓存对象：频道详情 / 列表、文件详情、目录列表、文件分片、访客访问范围、WebDAV 访问范围、账户信息。写操作主动失效；所有缓存键带 `redis.ttl`（默认 `5m`）兜底；启动时按 `key_prefix + "*"` 清理上次运行残留（共用同一 Redis 时请通过 `key_prefix` 隔离）；单次缓存读写超时 500ms，超时或出错按「未命中」处理并回查数据库；启用 Redis 但连接失败时打印错误日志并继续启动（所有查询直接走数据库）；JWT 签名密钥不进入缓存。

## 命令行参数与环境变量

显式传入的命令行参数会覆盖配置文件中的对应字段；未传入的保持配置文件或默认值。环境变量由 `entrypoint.sh` 在 Docker 中转换为对应命令行参数（未设置则不传）。

| 命令行参数 | 环境变量 | 说明 |
| --- | --- | --- |
| `-f`, `--config` | `CONFIG_PATH` | YAML 配置文件路径，默认 `./config.yaml`（不存在时自动生成） |
| `-L`, `--listen` | `LISTEN` | 监听地址，默认 `:5244` |
| `-U`, `--user` | `AUTH_USER` | 初始账户用户名，默认 `admin`（仅首次创建账户时生效） |
| `-P`, `--password` | `AUTH_PASSWORD` | 初始账户密码；留空时首次启动随机生成并打印，显式传入时每次启动同步到数据库 |
| `-T`, `--token` | `TELEGRAM_BOT_TOKEN` | Telegram Bot Token |
| `--type` | `DB_TYPE` | 数据库类型：`sqlite`（默认）、`mysql`、`postgres` |
| `--dsn` | `DB_DSN` | 数据库连接串 |
| `-r`, `--redis-url`, `--redis` | `REDIS_URL` | 启用 Redis 缓存，**只接受 URL 形式**：`redis://[user:password@]host:port/dbnum` |
| `--log` | `LOG_PATH` | 日志目录 |
| `--jwt-secret` | `JWT_SECRET_KEY` | JWT 签名密钥；留空自动生成并保存到数据库，手动设置需 ≥ 32 位随机字符 |
| `--jwt-expires-time` | `JWT_EXPIRES_TIME` | JWT 过期时间，默认 `24h` |
| `-d`, `--debug` | `DEBUG` | 调试模式（环境变量为 `true` / `1` 时开启） |
| `-v`, `--version` | — | 打印版本信息并退出 |
| `-h`, `--help` | — | 打印帮助信息 |

## API 概览

接口统一前缀 `/api`，响应体为统一结构（状态码 + 消息 + 数据）。公开接口：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `POST` | `/api/base/login` | 登录获取令牌（按 IP 限流） |
| `GET` | `/api/base/health` | 健康检查 |
| `GET` | `/api/guest/status` | 访客访问状态 |
| `POST` | `/api/guest/file/list` | 访客列目录 |
| `GET` | `/api/guest/file/detail/:file_id` | 访客查看文件详情 |
| `GET` / `HEAD` | `/api/guest/file/stream/:file_id` | 访客流式读取文件 |

WebDAV 挂载端点**不在 `/api` 下**，路径前缀由配置文件 `webdav.prefix` 指定（默认 `/webdav`），使用 HTTP Basic 认证，只读：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `OPTIONS` | `<webdav.prefix>` | 返回 `DAV: 1` 与只读的 `Allow: OPTIONS, PROPFIND, GET, HEAD` 响应头 |
| `PROPFIND` | `<webdav.prefix>/*` | 列出挂载范围内的目录与文件（`Depth: 0/1/infinity`），不宣告锁能力 |
| `GET` / `HEAD` | `<webdav.prefix>/*` | 读取文件内容（支持 `Range` 断点续传） |

WebDAV 未开启、未选择频道 / 目录或挂载范围失效时返回 `404`；认证失败返回 `401`（带 `WWW-Authenticate`）；写入与加锁类方法（`PUT` / `DELETE` / `MKCOL` / `COPY` / `MOVE` / `LOCK` / `UNLOCK` / `PROPPATCH` 等）统一返回 `405 Method Not Allowed` 并带 `Allow` 头。

其余接口需携带 JWT（`Authorization` 头，登录接口返回）：

- `/api/auth`：`GET refresh`、`GET profile`、`PUT account`、`POST logout`
- `/api/channel`：`GET list`、`GET get`、`POST create`、`POST update`、`POST delete`、`POST check`
- `/api/file`：`GET detail/:file_id`、`GET|HEAD stream/:file_id`、`POST list`、`POST dir`、`POST exists`、`POST create`、`POST update`、`POST delete`（移入回收站）、`POST trash/list`、`POST trash/restore`、`POST trash/delete`（彻底删除）、`POST trash/clear`（清空回收站）
- `/api/chunk`：`GET query/:telegram_file_id`、`POST list`
- `/api/download`：`GET chunk/:telegram_file_id`
- `/api/upload`：`POST chunk`、`POST merge`、`POST cleanup`
- `/api/system`：`GET status`、`GET settings`、`PUT settings`

前端未匹配的非 `/api` 路径返回 `dist/index.html`（SPA 路由）。

## 开发与测试

```bash
gofmt -l .            # 格式检查
go build ./...        # 编译全部包
go vet ./...          # 静态检查
go test ./...         # 运行全部测试
go test -race ./cache/... ./service/... ./initialize   # 带竞态检测的缓存相关测试
```

- 测试无需外部依赖：数据库使用 `t.TempDir()` 下的 SQLite 文件；`cache/cachetest` 提供内存假 Redis（RESP2），`cachetest.Enable(t)` 可在测试中一键启用缓存并自动清理；Telegram 调用在测试中以桩实现替代。

前端开发：

```bash
cd cloudgram-frontend
npm install
npm run dev      # 开发服务器（/api 代理到 :5244）
npm run build    # 类型检查（vue-tsc）+ 生产构建
```

## 常见问题

- **忘记密码 / 需要重置密码**：在配置文件 `auth.password`、`-P/--password` 或环境变量 `AUTH_PASSWORD` 中显式设置新密码后重启，服务会以该密码覆盖数据库中的密码。
- **首次启动登录密码是什么？** 未配置密码时会在日志中打印一次随机密码；用户名默认 `admin`。
- **提示“未配置 telegram.bot_token，Telegram 相关功能不可用”**：未提供 Bot Token，服务仍可启动，但频道 / 上传 / 下载等依赖 Telegram 的功能不可用，请配置 `telegram.bot_token` 或 `-T/--token`。
- **频道添加 / 上传失败**：确认 Bot 已加入目标频道并具有发言权限，且 Bot Token 有效。
- **上传大文件失败**：Telegram Bot API 单文件上限为 20MB；请使用前端的分片上传，接口会自动按分片上传并在合并阶段拼接。
- **删除后还能恢复吗？** 可以。删除只是移入回收站，在页脚「回收站」中可恢复到原目录（重名自动改名）；只有彻底删除或清空回收站后才不可恢复，此时才会按需删除 Telegram 中的分片消息。
- **Redis 配置后启动日志提示“Redis 缓存初始化失败，已降级为直接查询数据库”**：已启用但无法连接（地址、密码、库号或网络问题），服务会继续以数据库直查方式运行；检查 Redis 可用性与 `REDIS_URL` / `redis` 配置。
- **登录状态突然失效**：修改用户名或密码后旧令牌会全部失效（需要重新登录）；删除 `settings` 表中 `jwt_secret` 记录会使所有令牌失效并在重启时生成新密钥。
- **WebDAV 客户端挂载成功但上传 / 删除失败 / 显示为可写**：当前为只读挂载，服务端已明确声明只读（`OPTIONS` 仅宣告 `OPTIONS, PROPFIND, GET, HEAD`、`DAV: 1` 不含锁），写入与加锁类方法统一返回 `405`；部分客户端不区分读写仍会显示上传按钮。如需上传、删除、重命名请使用网页端。
- **WebDAV 地址返回 404**：说明 WebDAV 未开启、尚未选择频道 / 目录，或所选频道 / 目录已被删除，请回到「系统设置 → WebDAV」重新确认并保存。
- **WebDAV 账户如何选择**：不配置 `webdav.username` / `webdav.password` 时沿用系统账户；独立凭据需在 `config.yaml` 中成对配置并重启。
- **配置 `webdav.prefix` 报错**：前缀需以 `/` 开头且不能是 `/`、`/api`、`/assets`、`/index.html` 等保留路径，也不能包含 `?`、`#` 或空白字符。
- **反向代理后限流按代理 IP 计算**：请把代理地址填入 `server.trusted_proxies`，否则服务默认不信任 `X-Forwarded-For`。

