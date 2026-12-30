# CloudGram-GO

CloudGram-GO 是一个基于 Telegram 频道作为存储后端的网页云盘：文件与目录元数据保存在本地数据库（SQLite / MySQL / PostgreSQL），文件内容以分片方式上传并保存在 Telegram 频道中，通过内置的 Web 页面完成浏览、上传、下载、在线预览与访客只读分享。

- 后端：Go（Gin + GORM），单二进制运行，同源托管前端页面
- 前端：Vue 3 + TypeScript + Vite + Tailwind CSS（`cloudgram-frontend/`）
- 可选缓存：Redis（默认关闭，只做加速，不可用时自动回退数据库）

---

## 目录

- [功能特性](#功能特性)
- [目录结构](#目录结构)
- [快速开始](#快速开始)
- [Docker 部署](#docker-部署)
- [配置说明](#配置说明)
- [Redis 缓存](#redis-缓存)
- [命令行参数](#命令行参数)
- [环境变量](#环境变量)
- [API 概览](#api-概览)
- [开发与测试](#开发与测试)
- [常见问题](#常见问题)

---

## 功能特性

- **频道存储**：添加 / 检测 / 重命名 / 删除 Telegram 频道，每个频道拥有独立的文件目录树；上传的文件通过 Telegram Bot 发送到对应频道保存
- **文件管理**：目录浏览、新建目录、重命名、删除、文件详情查询、文件存在性检查
- **大文件分片上传**：前端按 Telegram Bot API 单文件 20MB 限制切片上传（`upload/chunk`），全部上传后合并（`upload/merge`）并清理临时分片（`upload/cleanup`）
- **下载与在线预览**：支持 `Range` 请求的流式下载（图片、音视频拖动进度条）、按分片拼接大文件、下载代理与 Telegram 文件链接查询；网页内置分类型预览：图片（缩放 / 旋转 / 切换）、视频、音频、PDF、Markdown、代码语法高亮、JSON 树、CSV/TSV 表格、字幕时间轴、Word（`docx-preview` 隔离 iframe）、Excel / ODS（SheetJS 多工作表）、PPTX（结构化文本 / 表格 / 图片）、EPUB 阅读器（目录 / 章节 / 图片）与字体（FontFace）预览；Office / EPUB 解析出的内容均经 DOMPurify 净化，HTML / SVG 仍按安全策略不直接内联执行；ZIP 等压缩包不提供在线预览，避免解析目录前拉取完整文件，直接下载即可
- **访客只读访问**：管理员可指定一个频道与目录供未登录访客匿名浏览、在线预览与流式播放；访客接口按 IP 限流
- **账户与鉴权**：单用户账户（bcrypt 哈希），JWT 登录 / 刷新 / 登出；修改用户名或密码后旧令牌立即失效
- **安全加固**：登录与访客接口限流、可信反向代理配置（默认不信任代理头）、弱 JWT 密钥自动替换为数据库中的随机密钥、通用安全响应头、前端 CSP
- **系统设置**：系统状态检测、访客访问配置管理、WebDAV 挂载配置（频道与目录）与账户信息展示
- **WebDAV 只读挂载**：在「系统设置 → WebDAV」中选择频道与目录并开启后，可用 WebDAV 客户端（Finder、Windows 资源管理器、RaiDrive 等）通过 `http://<host>:<port><webdav.prefix>` 浏览目录并下载文件；支持 `PROPFIND` / `GET` / `HEAD` / `OPTIONS`，Basic 认证（WebDAV 专用账户或系统账户），**只读**（不支持通过 WebDAV 上传、删除、重命名），挂载范围之外的频道与目录不可见；启用开关与挂载的频道、目录都属于与环境相关的设置，写回本机 `config.yaml` 的 `webdav` 段（不写入数据库），多个运行环境各自独立
- **可选 Redis 缓存**：缓存频道、文件信息 / 目录列表、文件分片、访客范围、账户等高频查询；写操作主动失效，TTL 兜底，Redis 不可用时自动降级

## 目录结构

```text
.
├── main.go                 # 程序入口：命令行参数、配置加载、启动流程
├── config/                 # 配置结构、默认值、YAML 读写、Redis URL 解析
├── initialize/             # 初始化：数据库、路由、Redis、JWT 密钥、HTTP 服务
├── router/                 # Gin 路由注册（公开 / JWT / 访客分组 / WebDAV 挂载）
├── controller/             # HTTP 处理器（channel / file / system / webdav）
├── service/                # 业务逻辑（account / channel / file / settings / telegram / webdav）
├── model/                  # GORM 模型、请求与响应结构
├── cache/                  # Redis 缓存封装、缓存键构造
│   └── cachetest/          # 测试用的内存假 Redis 服务（RESP2）
├── middleware/             # JWT 鉴权、限流、CORS、安全响应头等
├── logger/                 # 日志封装
├── utils/                  # 工具函数（时长解析等）
├── dist/                   # 前端构建产物（后端同源托管，需自行构建或使用镜像内置版本）
├── cloudgram-frontend/     # 前端源码（Vue 3 + Vite）
├── config.yaml             # 运行配置文件（首次启动自动生成，已被 .gitignore 忽略）
├── Dockerfile              # 多阶段构建镜像
├── docker-compose.yml      # Compose 示例（含可选 Redis 服务）
└── entrypoint.sh           # 容器入口：把环境变量转换为命令行参数
```

## 快速开始

### 环境要求

- Go **1.27.5+**（见 `go.mod`）
- Node.js **20.19+ 或 22.12+**（仅构建前端时需要）
- 一个 Telegram Bot Token（从 @BotFather 获取），并把 Bot 拉入用作存储的频道并赋予发言权限
- 可选：Redis（仅在启用缓存时需要）

### 1. 构建前端

后端从运行目录下的 `./dist` 提供页面与静态资源，因此需要先构建前端并放到项目根目录：

```bash
cd cloudgram-frontend
npm install
npm run build
rm -rf ../dist && cp -r dist ../dist
cd ..
```

> 仓库中 `dist/` 已被 `.gitignore` 忽略；Docker 构建时同样会把根目录的 `dist/` 打进镜像，所以 `docker build` 之前也要先完成这一步。

### 2. 构建并运行后端

```bash
go build -o cloudgram-go ./main.go
./cloudgram-go --token '你的 Telegram Bot Token'
```

首次启动时：

1. 若 `config.yaml` 不存在，会使用内置默认配置生成一份带注释的 `config.yaml`；
2. 自动初始化数据库表结构（默认 SQLite：`./cloudgram.db`）；
3. 若未配置密码，会随机生成初始账户（用户名默认 `admin`）密码并在日志中打印一次，请及时登录修改；
4. JWT 密钥留空或过弱时，自动生成随机密钥并保存到数据库 `settings.jwt_secret`，重启后沿用。

启动成功后访问 `http://localhost:5244`。

也可以用配置文件管理 Telegram Token 等参数（见[配置说明](#配置说明)）：

```bash
./cloudgram-go -f config.yaml
```

### 3. 前端开发模式（可选）

```bash
cd cloudgram-frontend
npm run dev   # 默认 http://localhost:5173，/api 已代理到 http://localhost:5244
```

## Docker 部署

`Dockerfile` 采用多阶段构建，运行阶段为非 root 用户（alpine），入口脚本 `entrypoint.sh` 会把环境变量转换为命令行参数。

```bash
# 1. 先构建前端并把产物放到根目录 dist/
cd cloudgram-frontend && npm install && npm run build && rm -rf ../dist && cp -r dist ../dist && cd ..

# 2. 构建镜像
docker build -t cloudgram-go:latest .

# 3. 运行（示例）
docker run -d --name cloudgram-go \
  -p 5244:5244 \
  -e TELEGRAM_BOT_TOKEN=your_telegram_bot_token \
  -e DB_DSN='file:/app/data/cloudgram.db?cache=shared&mode=rwc' \
  -v "$(pwd)/data:/app/data" \
  -v "$(pwd)/logs:/app/logs" \
  -e LOG_PATH=/app/logs \
  cloudgram-go:latest
```

或修改 `docker-compose.yml` 后：

```bash
docker compose up -d
```

`docker-compose.yml` 中已包含常用环境变量示例、可选的 Redis 服务（默认注释），以及用 `CONFIG_PATH=/app/config/config.yaml` 挂载 YAML 配置的说明。

> **数据持久化提示**：容器默认数据库路径为工作目录下的 `./cloudgram.db`（即 `/app/cloudgram.db`）。如需把 SQLite 文件存放到挂载的 `./data` 卷中，请设置 `DB_DSN=file:/app/data/cloudgram.db?cache=shared&mode=rwc`，或通过 `CONFIG_PATH` 挂载 `config.yaml` 并在其中指定 `database.dsn`。

多架构镜像（linux/amd64、linux/arm64、linux/arm/v7）可使用：

```bash
./build-multiarch.sh <镜像名> <标签> <是否推送: true|false>
```
## 配置说明

配置来源优先级：**显式命令行参数 > YAML 配置文件 > 内置默认值**。

未通过 `-f/--config` 指定配置文件时，默认读取 `./config.yaml`；文件不存在会使用内置默认配置自动生成（带字段注释）。显式指定 `-f` 时文件必须存在且合法；未知字段会报错，便于发现拼写错误。

```yaml
server:
  listen: :5244                 # 监听地址
  debug: false                  # 调试模式（输出 gin 访问日志）
  trusted_proxies: []           # 可信反向代理 IP/CIDR；留空表示不信任任何代理头
auth:
  user: admin                   # 初始账户用户名（仅创建账户时生效）
  password: ""                  # 初始密码；留空首次启动随机生成并打印，显式配置时每次启动同步到数据库（可用于重置密码）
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
  ttl: 5m                       # 缓存有效期（兜底上限）
log:
  path: ""                      # 日志目录，留空仅输出到控制台
jwt:
  secret: ""                    # 留空或弱密钥时自动生成随机密钥并保存到数据库
  expires_time: 24h
  buffer_time: 1h
  issuer: CloudGram-Go
webdav:
  enabled: false                # 是否启用 WebDAV；在系统设置页面保存后会写回本字段
  prefix: /webdav               # 访问路径前缀，不能占用 /、/api、/assets 等保留路径；修改后需重启生效
  username: ""                  # WebDAV 专用用户名，留空时沿用系统账户登录
  password: ""                  # WebDAV 专用密码，需与 username 同时配置或同时留空
  channel_id: 0                 # 挂载的频道 ID；在系统设置页面选择频道后写回本字段，0 表示未选择
  directory: ""                 # 挂载的目录路径（相对频道根目录，如 /共享资料）；留空表示整个频道
guest:
  enabled: false                # 是否启用访客访问；在系统设置页面保存后会写回本字段
  channel_id: 0                 # 访客可浏览的频道 ID；0 表示未选择
  directory: ""                 # 访客可浏览的目录路径（相对频道根目录，如 /公共资料）；留空表示整个频道
```

要点说明：

- `server.trusted_proxies`：只有来自这些 IP/CIDR 的请求才会采用 `X-Forwarded-For` / `X-Real-IP`（用于限流和日志）；留空表示不信任任何代理头，避免伪造代理头绕过限流。
- `auth.password`：显式填写时每次启动都会以该密码为准同步到数据库，可用于忘记密码后的重置；留空时以数据库中的账户为准。
- `jwt.secret`：推荐留空，首次启动自动生成 256 位随机密钥并保存到 `settings.jwt_secret`；如需轮换，删除该记录后重启即可（旧令牌全部失效）。手动配置时请使用不少于 32 位随机字符串，占位密钥会被自动替换。
- `database.type`：支持 `sqlite`、`mysql`、`postgres`，对应 DSN 示例：`user:pass@tcp(mysql-host:3306)/cloudgram?charset=utf8mb4&parseTime=True&loc=Local`、`host=pg-host user=postgres password=pass dbname=cloudgram port=5432 sslmode=disable TimeZone=Asia/Shanghai`。
- `redis`：默认不启用；启用后若 Redis 连接失败，服务仍会正常启动并降级为直接查询数据库（见下一节）。
- `webdav`：
  - **启用开关与挂载范围**（挂载哪个频道的哪个目录）在「系统设置 → WebDAV」中修改，全部**写回本文件** `webdav` 段的 `enabled` / `channel_id` / `directory` 字段（只改写这三个字段，文件中的注释、键顺序与其它配置保持不变），**不写入数据库**：多个运行环境共用同一个数据库时，各自以本机配置文件为准，避免设置相互覆盖。频道用下拉框选择，目录可通过「浏览」按钮在频道目录树中挑选（也可以直接填写路径，留空表示整个频道）；挂载范围仍然引用数据库中的频道与目录记录，保存时会校验所选频道与目录是否存在，目录失效、频道被删除或未选择频道时，WebDAV 地址返回 404。旧配置文件没有 `webdav` 段时默认为关闭、未选择挂载范围，保存时会自动追加 `webdav` 段；配置不是通过文件加载（没有可写回的路径）时保存会返回错误；
  - `webdav.prefix` 为访问路径前缀，默认 `/webdav`，需以 `/` 开头，末尾多余的斜杠会被自动去掉（如 `/dav/` → `/dav`）；不能占用 `/`、`/api`、`/assets` 等保留路径。修改前缀需要重启生效（路由在启动时按配置注册）；
  - `webdav.username` / `webdav.password` 为 WebDAV 专用账户，需**同时配置或同时留空**；都留空时沿用系统账户登录（密码为系统登录密码，与网页登录共用失败次数限制）。用户名不能包含冒号（Basic 认证分隔符）；
  - **访问方式**：`http://<host>:<port><webdav.prefix>`（例如 `http://192.168.1.10:5244/webdav`），客户端使用 Basic 认证登录后即可浏览目录、下载文件。当前为**只读挂载**，并在协议层明确向客户端表明只读：支持 `OPTIONS`、`PROPFIND`、`GET`、`HEAD`；`OPTIONS` 返回 `DAV: 1` 与 `Allow: OPTIONS, PROPFIND, GET, HEAD`（不宣告锁、不列出任何写方法）；`PUT` / `DELETE` / `MKCOL` / `COPY` / `MOVE` / `LOCK` / `UNLOCK` / `PROPPATCH` 等写入与加锁类方法统一返回 `405 Method Not Allowed` 并带 `Allow` 头；`PROPFIND` 响应中的 `supportedlock` / `lockdiscovery` 为空（不宣告任何锁能力）。部分客户端仍会显示「可写」界面（客户端自身不区分只读），此时上传/删除会收到 405 失败；文件内容按分片从 Telegram 读取，与网页端下载一致；
  - 系统设置页面会展示访问地址、挂载范围与账户信息（密码默认掩码，可点击查看）；
- `guest`：
  - **访客访问**（是否开启、访客可浏览的频道与目录）在「系统设置 → 访客访问」中修改，全部**写回本文件** `guest` 段的 `enabled` / `channel_id` / `directory` 字段，**不写入数据库**：多个运行环境共用同一个数据库时各自以本机配置文件为准，避免设置相互覆盖。保存时会校验所选频道与目录是否存在；关闭时不校验历史配置，避免频道或目录失效后无法关闭；旧配置文件没有 `guest` 段时默认为关闭；配置不是通过文件加载（没有可写回的路径）时保存会返回错误；

## Redis 缓存

Redis 为**可选**能力，默认关闭。启用后缓存高频、读多写少的数据库查询结果，减少接口等待时间；缓存只做加速，任何 Redis 异常都不会导致接口失败。

### 启用方式

1. **配置文件**：设置 `redis.enabled: true` 并配置 `addr` 等字段；
2. **命令行（仅 URL 形式）**：

   ```bash
   ./cloudgram-go --redis-url 'redis://[user:password@]host:port/dbnum'
   # 等价别名：--redis、-r
   ./cloudgram-go -r 'redis://:mypassword@127.0.0.1:6379/2'
   ```

3. **Docker 环境变量**：`REDIS_URL=redis://redis:6379/0`（由 `entrypoint.sh` 转为 `--redis-url`）。

### URL 格式

```text
redis://[user:password@]host[:port][/dbnum]
```

- 仅支持 `redis://` 协议（不支持 `rediss://`、unix socket、查询参数或片段）；
- 省略端口时使用 `6379`，省略 `/dbnum` 时使用 `0`，`dbnum` 必须为非负整数；
- 用户名、密码中的 `@`、`:`、`/` 等特殊字符需要按 URL 规则百分号编码（例如 `p@ss` 写作 `p%40ss`）；仅填密码可写作 `redis://:password@host:6379/0`；
- IPv6 地址写作 `redis://[::1]:6379/0`。

### 优先级与覆盖范围

- `--redis-url` / `REDIS_URL` 优先于 `config.yaml` 的 `redis` 段：按 URL 覆盖 `addr`、`username`、`password`、`db` 并**强制启用**；
- URL 无法表达的 `key_prefix`、`ttl` 仍沿用配置文件中的值（未配置则使用内置默认 `cloudgram:`、`5m`）；
- URL 格式错误时启动失败并给出明确提示（不会带着错误配置继续运行）。

### 缓存内容与失效策略

| 缓存对象 | 缓存键示例（默认前缀） | 失效时机 |
| --- | --- | --- |
| 频道详情 / 频道列表 | `cloudgram:channel:info:<id>`、`cloudgram:channel:list:*` | 创建 / 改名 / 删除 / 检测频道 |
| 文件详情 | `cloudgram:file:info:<uuid>` | 文件重命名、删除 |
| 目录列表（全部 / 仅目录） | `cloudgram:file:list:<channel>:<parent>:all\|dirs` | 新增文件 / 目录、删除文件、重命名所在目录下的条目 |
| 文件分片列表 | `cloudgram:file:chunks:<uuid>` | 分片创建、文件删除 |
| 访客访问范围（配置在本地 `config.yaml` 的 `guest` 段） | `cloudgram:guest:scope:<channel_id>:<directory>` | 保存访客设置、频道或目录变更 |
| WebDAV 访问范围（配置在本地 `config.yaml` 的 `webdav` 段） | `cloudgram:webdav:scope:<channel_id>:<directory>` | 保存 WebDAV 挂载范围、开关变化、频道或目录变更 |
| 账户信息 | `cloudgram:account:single` | 修改用户名 / 密码、账户初始化 |

- **写操作主动失效**：数据变更后由业务代码删除对应缓存键，随后首次读取重建；访客 / WebDAV 缓存键包含本地配置的频道与目录，共用同一 Redis 的多个运行环境互不干扰；
- **TTL 兜底**：所有缓存键都设置 `redis.ttl`（默认 `5m`），即使绕过服务层直接改库，最迟在 TTL 后恢复一致；
- **启动清理**：启动时按 `key_prefix + "*"` 扫描并删除上次运行残留的缓存，避免进程重启后读到与数据库不一致的旧值；不同应用共用同一 Redis 时请通过 `key_prefix` 隔离；
- **降级行为**：单次缓存读写超时 500ms，超时或出错按“未命中”处理并回查数据库；启用 Redis 但连接失败时打印错误日志并继续启动（所有查询直接走数据库）；
- **不缓存敏感值**：JWT 签名密钥仅在启动阶段读取一次，不进入 Redis。
## 命令行参数

显式传入的参数会覆盖配置文件中的对应字段；未传入的保持配置文件或默认值。

| 参数 | 说明 |
| --- | --- |
| `-f`, `--config` | YAML 配置文件路径，默认 `./config.yaml`（不存在时自动生成） |
| `-L`, `--listen` | 监听地址，默认 `:5244` |
| `-U`, `--user` | 初始账户用户名，默认 `admin`（仅首次创建账户时生效） |
| `-P`, `--password` | 初始账户密码；留空时首次启动随机生成并打印，显式传入时每次启动同步到数据库 |
| `-T`, `--token` | Telegram Bot Token |
| `--type` | 数据库类型：`sqlite`（默认）、`mysql`、`postgres` |
| `--dsn` | 数据库连接串 |
| `-r`, `--redis-url`, `--redis` | 启用 Redis 缓存，**只接受 URL 形式**：`redis://[user:password@]host:port/dbnum` |
| `--log` | 日志目录 |
| `--jwt-secret` | JWT 签名密钥；留空自动生成并保存到数据库，手动设置需 ≥ 32 位随机字符 |
| `--jwt-expires-time` | JWT 过期时间，默认 `24h` |
| `-d`, `--debug` | 调试模式 |
| `-v`, `--version` | 打印版本信息并退出 |
| `-h`, `--help` | 打印帮助信息 |

## 环境变量

以下环境变量由 `entrypoint.sh` 在 Docker 中转换为对应命令行参数（未设置则不传）：

| 环境变量 | 对应参数 | 说明 |
| --- | --- | --- |
| `CONFIG_PATH` | `-f` | YAML 配置文件路径 |
| `LISTEN` | `-L` | 监听地址 |
| `AUTH_USER` | `-U` | 初始账户用户名 |
| `AUTH_PASSWORD` | `-P` | 初始 / 同步密码 |
| `TELEGRAM_BOT_TOKEN` | `-T` | Telegram Bot Token |
| `DB_TYPE` | `--type` | 数据库类型 |
| `DB_DSN` | `--dsn` | 数据库连接串 |
| `REDIS_URL` | `--redis-url` | Redis 缓存 URL（`redis://[user:password@]host:port/dbnum`） |
| `LOG_PATH` | `--log` | 日志目录 |
| `JWT_SECRET_KEY` | `--jwt-secret` | JWT 签名密钥 |
| `JWT_EXPIRES_TIME` | `--jwt-expires-time` | JWT 过期时间 |
| `DEBUG` | `-d` | `true` / `1` 时开启调试模式 |

## API 概览

接口统一前缀 `/api`，响应体为统一结构（状态码 + 消息 + 数据）。公开接口如下：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `POST` | `/api/base/login` | 登录获取令牌（按 IP 限流） |
| `GET` | `/api/base/health` | 健康检查 |
| `GET` | `/api/guest/status` | 访客访问状态 |
| `POST` | `/api/guest/file/list` | 访客列目录 |
| `GET` | `/api/guest/file/detail/:file_id` | 访客查看文件详情 |
| `GET` / `HEAD` | `/api/guest/file/stream/:file_id` | 访客流式读取文件 |

WebDAV 挂载端点**不在 `/api` 下**，路径前缀由配置文件 `webdav.prefix` 指定（默认 `/webdav`），使用 HTTP Basic 认证（WebDAV 专用账户或系统账户），只读：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `OPTIONS` | `<webdav.prefix>` | 返回 `DAV: 1` 与只读的 `Allow: OPTIONS, PROPFIND, GET, HEAD` 响应头 |
| `PROPFIND` | `<webdav.prefix>/*` | 列出挂载范围内的目录与文件（`Depth: 0/1/infinity`）；`supportedlock` / `lockdiscovery` 为空，不宣告锁能力 |
| `GET` / `HEAD` | `<webdav.prefix>/*` | 读取文件内容（支持 `Range` 断点续传） |

WebDAV 未开启、未选择频道/目录或挂载范围失效时返回 `404`；认证失败返回 `401`（带 `WWW-Authenticate`）；写入与加锁类方法（`PUT` / `DELETE` / `MKCOL` / `COPY` / `MOVE` / `LOCK` / `UNLOCK` / `PROPPATCH` 等）统一返回 `405 Method Not Allowed` 并带 `Allow` 头，明确告知该挂载为只读。

其余接口需携带 JWT（`Authorization` 头，登录接口返回）：

- `/api/auth`：`GET refresh`、`GET profile`、`PUT account`、`POST logout`
- `/api/channel`：`GET list`、`GET get`、`POST create`、`POST update`、`POST delete`、`POST check`
- `/api/file`：`GET detail/:file_id`、`GET|HEAD stream/:file_id`、`POST list`、`POST dir`、`POST exists`、`POST create`、`POST update`、`POST delete`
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
go test -race ./cache/... ./service/settings ./initialize   # 带竞态检测的缓存相关测试
```

- 测试无需外部依赖：测试中的数据库使用 `t.TempDir()` 下的 SQLite 文件；
- `cache/cachetest` 提供了一个内存假 Redis（支持 `PING`、`GET`、`SET`、`DEL`、`EXISTS`、`SCAN`、`SELECT`、`AUTH` 的 RESP2 服务器），`cachetest.Enable(t)` 可一键在测试中启用缓存并自动清理；
- 缓存相关测试覆盖：默认关闭、读写与 TTL、缓存命中（直接改库验证未回查）、写入后失效、Redis 不可用时的回退与快速失败、启动清理命名空间、Redis URL 解析与命令行覆盖等。

前端开发：

```bash
cd cloudgram-frontend
npm install
npm run dev      # 开发服务器（/api 代理到 :5244）
npm run build    # 类型检查 + 生产构建
```

## 常见问题

- **忘记密码 / 需要重置密码**：在配置文件 `auth.password`、`-P/--password` 或环境变量 `AUTH_PASSWORD` 中显式设置新密码后重启，服务会以该密码覆盖数据库中的密码。
- **首次启动登录密码是什么？** 未配置密码时会在日志中打印一次随机密码；用户名默认 `admin`。
- **提示“未配置 telegram.bot_token，Telegram 相关功能不可用”**：未提供 Bot Token，服务仍可启动但频道 / 上传 / 下载等依赖 Telegram 的功能不可用，请配置 `telegram.bot_token` 或 `-T/--token`。
- **频道添加 / 上传失败**：确认 Bot 已加入目标频道并具有发言权限，且 Bot Token 有效。
- **上传大文件失败**：Telegram Bot API 单文件上限为 20MB；请使用前端的分片上传，接口会自动按分片上传并在合并阶段拼接。
- **Redis 配置后启动日志提示“Redis 缓存初始化失败，已降级为直接查询数据库”**：说明已启用但无法连接（地址、密码、库号或网络问题），服务会继续以数据库直查方式运行；检查 Redis 可用性与 `REDIS_URL` / `redis` 配置。
- **登录状态突然失效**：修改用户名或密码后旧令牌会全部失效（需要重新登录）；删除 `settings` 表中 `jwt_secret` 记录会使所有令牌失效并在重启时生成新密钥。
- **升级后如何启用 WebDAV**：登录后在「系统设置 → WebDAV」中选择要挂载的频道与目录（目录可通过「浏览」按钮挑选，留空表示整个频道）、打开开关并保存即可（开关与频道、目录都写回本机 `config.yaml` 的 `webdav` 段 `enabled` / `channel_id` / `directory`）；旧配置文件无需迁移，升级前后默认都是关闭。客户端连接地址为 `http://<host>:<port>/webdav`（前缀可在 `config.yaml` 的 `webdav.prefix` 中修改，修改后需重启），用户名密码见「系统设置 → WebDAV」中的账户信息。
- **WebDAV 客户端挂载成功但上传 / 删除失败 / 显示为可写**：当前为只读挂载，只支持浏览目录与下载文件。服务端已明确声明只读（`OPTIONS` 的 `Allow` 只列出 `OPTIONS, PROPFIND, GET, HEAD`、`DAV: 1` 不含锁、`PROPFIND` 不宣告锁能力），写入与加锁类方法统一返回 `405 Method Not Allowed`；但部分 WebDAV 客户端不区分读写，仍会显示上传按钮，上传/删除时会失败。如需上传、删除、重命名请使用网页端。
- **WebDAV 地址返回 404**：说明 WebDAV 未开启、尚未选择频道/目录，或所选频道/目录已被删除。请回到「系统设置 → WebDAV」确认开关已打开且挂载范围仍然有效（可选择新的频道/目录后重新保存）。
- **WebDAV 账户如何选择**：不配置 `webdav.username` / `webdav.password` 时沿用系统账户（页面会显示「沿用系统登录密码」）；如需独立凭据，在 `config.yaml` 中成对配置这两个字段并重启。
- **配置 `webdav.prefix` 报错**：前缀需以 `/` 开头且不能是 `/`、`/api`、`/assets`、`/index.html` 等保留路径，也不能包含 `?`、`#` 或空白字符。
- **反向代理后限流按代理 IP 计算**：请把代理地址填入 `server.trusted_proxies`，否则服务默认不信任 `X-Forwarded-For`。
