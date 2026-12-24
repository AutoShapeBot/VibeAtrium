# AGENTS.md — VibeAtrium 仓库说明书

> 本文件面向在本仓库工作的 AI 编程助手与开发者：先读这里，再改代码。
> 需求与设计以 `docs/requirements.zh-CN.md`（v0.8）和 `docs/m1-design.zh-CN.md`（v0.1）为准。

## 项目是什么

VibeAtrium 是高校信息部门使用的**校内自建应用统一门户**：应用注册与审核、统一看板（SSO / 仅登记分区）、薄 IdP（OIDC）、应用可见性授权、审计。目标部署环境为校园内网、离线、ARM64 + 麒麟/统信、单机 Docker Compose。

## 技术栈

- 后端：Go 1.27（标准库 `net/http` + 路由模式），pgx/v5，PostgreSQL 16
- 前端：React 18 + TypeScript + Vite（`web/`，构建产物 `web/dist` 通过 `go:embed` 打进后端二进制）
- 密码哈希：Argon2id（`golang.org/x/crypto/argon2`）

## 目录职责

```
cmd/server/            程序入口（配置、迁移、启动 HTTP、到期任务）
internal/platform/     配置、数据库连接与迁移、HTTP 中间件/响应/错误、本地对象存储
internal/identity/     用户、组织树、班级、角色、本地登录认证、会话、CSV 导入、密码
internal/catalog/      应用聚合：申请/审核/状态机、附件、可见范围、客户端凭证、到期扫描
internal/idp/          薄 IdP（OIDC Provider，基于 zitadel/oidc）：授权码+PKCE、令牌签发/轮换/撤销、JWKS、用户信息与 claims
internal/access/       可见性判定（全员 / 部门含子部门 / 指定用户）
internal/portal/       看板查询、launch 跳转编排
internal/analytics/    访问事件写入（M1 仅写入）
internal/audit/        审计日志（只追加）
internal/settings/     系统设置（system_settings 键值）
internal/httpapi/      HTTP 接口层（组合各 domain service，不含业务规则）
internal/templates/    内嵌的申请表模板 docx
migrations/            版本化 SQL（embed，启动自动执行；**只增不改**）
web/                   React + TS + Vite SPA
deploy/                Dockerfile、docker-compose.yml
docs/                  需求、M1 设计、模板、后续接入规范
scripts/               本地辅助脚本（可选）
```

### 依赖方向（禁止反向、禁止跨模块直接写表）

```
httpapi ──► portal ──► catalog ──► platform
   │           │           ├──► settings / audit / analytics / identity(仅验证与查询)
   │           └──► access ─┘
   ├──► identity / settings / audit / analytics
   ├──► idp ──► catalog / access / identity（只读查询，不反写业务表）
   └──► templates
```

- 业务规则写在 domain service；HTTP 层只做参数解析、权限检查、错误映射。
- 跨模块只通过导出的方法；不要在 `httpapi` 里直接写 SQL。
- 错误统一用 `platform.BadRequest / Validation / Forbidden / NotFound / Conflict`，`httpapi.Server.fail` 会映射 HTTP 状态。
- 应用状态机在 `internal/catalog/workflow.go` 的 `SetStatus`/`DecideReview`，不要绕过它改 `applications.status`。

## 常用命令

本地工具安装位置（当前开发机，供参考）：Go `D:\Program Files\go\bin`，PostgreSQL 便携版 `D:\Program Files\pgsql\bin`。

```bash
# 1) 本地 PostgreSQL（数据目录 .data/pg，端口 55432）
"D:/Program Files/pgsql/bin/pg_ctl.exe" -D "E:/workplace/VibeAtrium/.data/pg" \
  -l "E:/workplace/VibeAtrium/.data/pg/postgres.log" \
  -o "-p 55432 -c listen_addresses=127.0.0.1" start
"D:/Program Files/pgsql/bin/createdb.exe" -h 127.0.0.1 -p 55432 -U postgres vibeatrium   # 首次

# 2) 前端（修改 web/ 后必须重新构建，Go embed 才会包含新资源）
cd web && npm install && npm run build
# 开发期也可用 npm run dev（5173 端口，代理 /api → 8080）

# 3) 后端
export PATH="/d/Program Files/go/bin:$PATH"
go build -o bin/vibeatrium.exe ./cmd/server
VIBE_DATABASE_URL="postgres://postgres@127.0.0.1:55432/vibeatrium?sslmode=disable" \
VIBE_STORAGE_DIR="E:/workplace/VibeAtrium/.data/storage" \
VIBE_PUBLIC_BASE_URL="http://localhost:8080" \
./bin/vibeatrium.exe

# 4) 检查
go vet ./...
go test ./...
```

首次启动会自动建表、写入默认设置，并在用户表为空时创建管理员 `admin`，初始密码取 `VIBE_BOOTSTRAP_PASSWORD`（默认 `Admin@12345`，**登录后请立即修改/重置**）。

### 配置项（环境变量）

| 变量 | 默认值 | 说明 |
|---|---|---|
| `VIBE_ADDR` | `:8080` | 监听地址 |
| `VIBE_DATABASE_URL` | `postgres://postgres@127.0.0.1:55432/vibeatrium?sslmode=disable` | PostgreSQL 连接串 |
| `VIBE_PUBLIC_BASE_URL` | `http://localhost:8080` | 对外访问地址（Cookie Secure、OIDC issuer 用） |
| `VIBE_SESSION_SECRET` | `dev-only-change-me` | 会话 Cookie HMAC 密钥，**生产必须更换** |
| `VIBE_STORAGE_DIR` | `./.data/storage` | 附件与模板存储目录 |
| `VIBE_BOOTSTRAP_USER` / `VIBE_BOOTSTRAP_PASSWORD` | `admin` / `Admin@12345` | 首次启动管理员 |

## 开发约定（NFR-7）

1. **规格先行**：涉及接口变更先改 `api/openapi.yaml` 与本文/设计文档，再改代码（当前 openapi 尚为初始稿，接口实现以 `internal/httpapi` 为准并逐步回填）。
2. **迁移只增不改**：新增 `migrations/00NN_xxx.sql`，禁止修改已应用的迁移文件。
3. **测试即护栏**：核心流程（登录、可见性、审核状态机、附件权限、到期）必须有测试；`go vet ./...`、`go test ./...`、`npx tsc --noEmit` 通过才算完成。
4. **安全默认**：日志中不得出现密码、令牌、Cookie、Client Secret；所有写接口在服务端做角色校验；前端隐藏不是安全边界。
5. **不引魔法**：不用 ORM 隐式行为、不用反射 DI 框架；SQL 显式书写，必要处用 `sqlc` 生成（尚未引入）。
6. **离线构建**：新增 Go 依赖后执行 `go mod tidy`；离线打包时在有网构建机执行 `go mod vendor`，将 `vendor/` 随源码一起带入内网构建（`vendor/` 体积较大不入库，仓库只锁 `go.mod` + `go.sum`）；前端只用 `package-lock.json` 锁定依赖；不引用任何外部 CDN、字体或远程脚本。
7. **前端兼容基线**：Chromium ≥ 108 / Firefox ESR 115（Win7 上最后版本），不引入仅新版浏览器支持的 API。
8. **前端交互规范**：主导航固定在左侧栏（`web/src/App.tsx`，按「工作台 / 管理 / 系统 / 帮助」分组并按角色显隐）；禁止使用 `window.alert / confirm / prompt`，统一通过 `useUI()` 的 `toast / confirm / prompt`（`web/src/ui.tsx`）；文件选择用 `FileButton`，不要用 `label.btn` 伪装按钮；表格行内操作放在 `<div className="cell-actions">`，不要给 `<td>` 加 flex；图标统一用 `web/src/icons.tsx`（内联 SVG，不引外部字体或 CDN）。
9. **易用性、文档与 LLM 可读性基线**：
   - 非显而易见的字段/操作必须有就地说明（如组织的「编码」是可选唯一机器标识，预留给外部引用与后续大模型自动建议；「排序」只影响同层展示顺序）。含义一目了然处不堆文案。
   - 管理对象要提供完整增删改查或安全替代：优先「编辑」「停用」（保留历史关联），「删除」仅用于无引用数据，被引用时必须返回明确原因与数量；禁止让用户为改名而删建重建。用户需支持编辑以迁移部门/班级归属。
   - 按角色维护使用手册：`docs/manual/*.md`（目录元数据在 `internal/manual/manual.go`，角色可见性由 `audience` 控制），通过 `GET /api/v1/manuals`（角色过滤）与 `GET /api/v1/manuals/{slug}?format=markdown` 暴露，页面入口为 `/help`；新增角色、流程或字段含义时同步更新对应手册。
   - 接口契约可机读：`api/openapi.yaml` 随二进制内嵌并由 `GET /api/v1/openapi.yaml` 提供（需登录）；新增/修改接口必须同步 OpenAPI 与相关手册，确保人与大模型都能离线发现和调用。

## M1 现状（已完成）与后续

M1（S0–S6）已全部落地并在本机验证：

- **S0 工程底座**：config/迁移/`AGENTS.md`/OpenAPI 骨架/`deploy/Dockerfile` + `docker-compose.yml`；amd64 与 **arm64** 镜像均已构建通过，compose 栈（Postgres + server）可启动并通过端到端冒烟。
- **S1 身份与组织**：组织树与班级 **完整维护**（编辑名称/上级/编码/排序、停用/启用、删除；启用子部门时禁止停用上级、被引用时禁止删除并给出计数；用户可编辑以迁移部门/班级）、用户与角色、学生学籍与班级（`class_groups`）、CSV 与 **XLSX** 批量导入（读取首个工作表，上限 2,000 行 / 10MB）、密码登录、会话、CSRF、登录锁定、管理页面。
- **内置手册与机读契约**：`docs/manual/` 五本角色手册（普通用户 / 应用负责人 / 管理员 / 审计员 / 接入开发）→ `/help` 页面、`/api/v1/manuals`（按角色过滤、`?format=markdown`）；`GET /api/v1/openapi.yaml` 提供 OpenAPI 契约。
- **S2 薄 IdP**：OIDC Provider（`/.well-known/openid-configuration`、`/oauth2/authorize`、登录桥 `/oauth2/login`、`/oauth2/token`、`/oauth2/userinfo`、`/oauth2/keys`、`/oauth2/introspect`、`/oauth2/revoke`、`/oauth2/logout`），授权码 + PKCE、refresh 轮换与复用检测；**签名密钥轮换**（`/api/v1/admin/oidc/keys` 列表、`rotate`、`prune`，旧公钥保留在 JWKS 验证期）。
- **S3 应用注册与审核**：申请→单级审核→发布状态机；`new / renew / to_sso / change` 四种申请；**change 变更申请**（已发布/维护中应用提交元数据变更，快照记录 diffs，审核通过后生效）；仅登记引导与 90 天到期、续期；附件上传/下载/删除（删除与上传失败时清理物理文件）；申请表模板下载与管理员替换；凭证生成/重置；同一应用只允许一条待审核申请。
- **S4 看板与授权**：SSO / 仅登记分区、搜索、三档可见性（全员/部门含子部门/指定用户）、launch 拦截与访问事件。
- **S5 审计、设置、安全**：只追加审计、系统设置、CSRF、安全头、登录锁定、URL SSRF 基础校验；审计覆盖关键动作（含附件删除、密钥轮换）。
- **S6 离线交付**：多阶段 Dockerfile（Node 构建前端 → Go 静态编译 → alpine 运行）、compose、离线构建依赖说明（vendor + lockfile）。

测试与验证命令（服务启动后）：

```bash
go vet ./... && go test ./...                      # 单元测试（xlsx、change 校验、URL 校验、存储）
python scripts/e2e/m1_smoke.py                     # M1 全流程冒烟（55 项断言；STORAGE_DIR=... 可校验物理文件清理）
BASE_URL=http://localhost:8080 python scripts/e2e/oidc_smoke.py   # OIDC 授权码/令牌/轮换/撤销 19 项断言
```

尚未完成（M2 及以后，不在 M1 范围）：

1. 单点登出联动（在应用 A 退出同时结束其他应用与平台会话）；通知通道（邮件/IM 到期提醒、审核提醒）。
2. 使用统计看板与导出（`usage_events` 当前只写入）。
3. `change` 申请目前不覆盖回调地址（SSO 回调由负责人直接在凭证页修改）；OIDC 密钥轮换为单实例内存缓存，多副本部署需重启或后续加刷新。
4. 公告/收藏/常用/最近使用、看板组件化、班级/年级粒度授权（P1）。
5. CAS 统一身份认证适配器（待学校提供接入信息，见 Q2）；XLSX 下载模板与更丰富导入校验。
6. OpenAPI 文档仍为提纲级（接口以 `internal/httpapi` 为准并逐步回填）。

## 禁区

- 不提交 `.data/`、`bin/`、`web/node_modules/`、任何 `.env` 或真实密钥。
- 不在生产使用默认 `VIBE_SESSION_SECRET` 与默认管理员密码。
- 不绕过审核状态机直接把应用改成 `published`；不物理删除应用、用户、审计。
- 修改 `internal/httpapi` 响应结构时同步更新前端 `web/src/api.ts` 与页面。
