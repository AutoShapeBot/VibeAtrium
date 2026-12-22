# VibeAtrium M1 详细设计（MVP）

| 项目 | 内容 |
|---|---|
| 文档版本 | v0.1（草案，M1 设计初稿） |
| 更新日期 | 2026-12-23 |
| 依据 | `docs/requirements.zh-CN.md` v0.8 |
| 范围 | M1 MVP 的功能清单、模块边界、数据模型初稿、API 提纲、工程骨架与实施切片 |
| 状态 | 待评审 — 标「待确认」的条目确认后即可进入编码 |

---

## 1. M1 目标与边界

### 1.1 目标

信息部门内部试点可上线：本部门自建系统先接入，跑通「登记 → 审核 → 发布 → 看板可见 → 进入（SSO 或仅登记）→ 审计可查 → 仅登记到期下线/续期」的完整闭环，作为向全校推广的样板。

**验收标志**：2–3 个真实自建系统完成 SSO 接入，另有仅登记应用经引导上线；员工登录一次即可进入已接入的 SSO 系统；需求文档 AC-01 ~ AC-04、AC-11 ~ AC-15 通过。

### 1.2 M1 包含（一句话版）

看板（SSO / 仅登记分区）+ 应用注册/审核/发布（申请表模板、凭据附件、仅登记 90 天有效期/续期/转 SSO 引导）+ 三档可见性授权 + 本地用户与组织（含教职工/本科生/研究生与学生学籍）+ 薄 IdP 的 OIDC 授权码 + PKCE 登录 + 基础审计 + 管理后台 + 工程基线（OpenAPI、迁移、集成测试、`AGENTS.md`、离线 ARM64 构建）。

### 1.3 明确不进 M1

| 能力 | 计划 | 说明 |
|---|---|---|
| 使用统计报表与导出（FR-6） | M2 | M1 只写 `usage_events` 访问事件，不做统计页面 |
| 单点登出联动（FR-4.5）、设备/会话管理（FR-4.10） | M2 | M1 只做平台自身登出 |
| 凭证轮换/到期提醒（FR-2.6 后半）、变更历史（FR-2.10） | M2 | M1 支持重置凭证 |
| 健康探测与可用性（FR-2.7）、接入自检（FR-2.11） | M2 | — |
| 通知渠道（FR-10.3） | M2 | M1 仅站内提示（列表倒计时/标红） |
| PAT / 服务账号 / 限流 / Webhook / 全量开放 API（FR-8） | M3 | M1 只开放前端所需 API + 基础限流预留；从第一天按 API-first 设计 |
| AI Copilot（FR-7） | M3 | 依赖功能调用与模型网关兼容性实测 |
| 学校 CAS 对接（FR-3.4） | M2 | 等接入信息（**待用户提供**） |
| 按班级/年级授权（FR-5.1 后半）、收藏/最近使用（FR-1.5） | M2 | 学生由所在学院被部门授权覆盖 |
| 凭据保管箱（FR-2.16 / Q18）、多资产 kind（FR-6.2 预留） | 待评估 | 仅保留架构与目录位置，不实现 |
| 移动端适配 | 低优先级 | PC 浏览器优先，响应式做到可用 |

---

## 2. M1 功能清单（按模块）

### 2.1 身份与组织（Identity）

| # | 功能 | 对应 FR | 备注 |
|---|---|---|---|
| I-1 | 组织树维护：学校 → 部门/学院 → 系/教研组/中心 | FR-3.1 | 树形 CRUD、排序、启用/停用；不含年级/班级 |
| I-2 | 用户管理：新增、编辑、禁用/启用、重置密码、归档 | FR-3.3、3.5 | 内置字段 + 扩展字段（FR-3.2 的最小实现：`custom_attributes` JSONB，字段定义管理 P1 可不做 UI） |
| I-3 | 身份类型：教职工 / 本科生 / 研究生 | FR-3.9 | 字典可配置，预留硕士/博士细分 |
| I-4 | 学生学籍：`ClassGroup` 班级实体 + 学生学籍字段（培养层次、年级、专业、班级） | FR-3.10 | 主归属 `department_id` 挂学院；支持按学院/专业/年级/班级筛选 |
| I-5 | 批量导入：教职工模板、学生模板（CSV / XLSX），校验、行级报错、学号/工号唯一冲突提示 | FR-3.4a、3.10 | 导入结果可下载错误清单 |
| I-6 | 平台角色：普通用户、应用负责人、平台管理员、审计员（只读） | FR-9.3、§2 | 管理员可给用户分配角色；权限点最小集见 3.3 |
| I-7 | 本地账号登录、登出、会话 Cookie（HttpOnly + Secure + SameSite）、密码策略与登录失败退避 | NFR-1.1、1.4 | 登录失败 5 次锁定 10 分钟（可配） |

### 2.2 薄 IdP / OIDC（Identity 的 `oidc` 子域）

| # | 功能 | 对应 FR | 备注 |
|---|---|---|---|
| O-1 | Discovery 文档、JWKS 端点、签名密钥（ES256 或 RS256）生成与轮换位 | FR-4.1、NFR-1.5 | 密钥加密存库；支持至少两把公钥并存 |
| O-2 | 授权端点：Authorization Code + PKCE（S256），登录态复用，`state`/`nonce` 透传 | FR-4.1、4.2 | 未登录先走平台登录页，登录后回跳授权请求 |
| O-3 | 令牌端点：换 code、refresh 轮换、撤销、introspection | FR-4.3、4.4 | Access Token ≤ 15 分钟；refresh 单次使用、复用检测即吊销家族 |
| O-4 | UserInfo 端点；ID Token / Access Token 标准 claims + 可选资料 claims（身份类型、部门；学生可选学籍） | FR-4.3、FR-5.3 | claims 按 scope 控制 |
| O-5 | 应用客户端管理：client_id、secret（只在创建/重置时展示一次）、回调地址白名单 | FR-2.6、2.8 | 由应用记录驱动，见 3.2 |
| O-6 | 用户禁用即时失效：吊销会话与 refresh，access token 自然过期 ≤ 15 分钟 | FR-3.5、4.6、AC-02 | 校验用户状态 + 令牌撤销表 |
| O-7 | 接入规范文档与最小示例（一个可运行的 demo RP 配置说明） | FR-4.7、4.8（示例部分） | 文档 + 示例代码目录 `examples/`，演示代码可后补 |

### 2.3 应用注册、审核与生命周期

| # | 功能 | 对应 FR | 备注 |
|---|---|---|---|
| A-1 | 应用申请表单：元数据（slug、名称、简介、图标、入口 URL、归属部门、负责人/联系方式、分类/标签、可见范围、接入方式、环境） | FR-2.1、2.2 | 支持存草稿；一个应用可设多个负责人（FR-2.9） |
| A-2 | 仅登记提交前引导页：说明临时性/二次登录/禁用不联动 + SSO 改造指引，勾选知悉才能提交 | FR-2.13、AC-12 | 应用详情常驻「升级为 SSO」入口 |
| A-3 | 申请表模板下载（内置 v1.0，管理员可替换版本）；申请页与「我的应用」页入口 | FR-2.17 | 源文件 `docs/templates/…-v1.0.docx`；记录提交时的模板版本 |
| A-4 | 凭据附件上传：PDF/JPG/PNG，大小与数量上限可配；审核页预览/下载；仅本人/审核人/管理员可读 | FR-2.18、AC-13 | 本地磁盘存储起步，接口按对象存储抽象 |
| A-5 | 附件必填开关：按申请类型（新申请/续期/变更/转 SSO）分别配置，默认关闭；提示文案可配；变更写审计 | FR-2.19、AC-14 | 未上传拦截提交 |
| A-6 | 提交 → 待审核；管理员单级审核：通过 / 驳回（必须填原因）；通过时可调整仅登记有效期 | FR-2.3、2.14 | 审核记录按多步骤字段预留（`step_no`/`total_steps`=1） |
| A-7 | 生命周期状态机：草稿 → 待审核 → 已驳回/已发布 → 维护中/已下线 → 已归档；仅登记到期 → 已过期 | FR-2.4、AC-11 | 状态流转见 4.3；不物理删除 |
| A-8 | 仅登记到期任务：按 `listed_expires_at` 定时扫描转 `已过期`；看板隐藏、launch 拒绝并提示 | FR-2.14、AC-11 | 每分钟扫一次即可；幂等 |
| A-9 | 续期 / 变更 / 转 SSO：重新提交申请 → 审核 → 生效 | FR-2.5（M1 读作必审）、2.15 | 「我的应用」有续期与升级入口 |
| A-10 | 凭证：SSO 应用生成 client_id/secret；管理员与负责人可重置（旧凭证立即失效） | FR-2.6 | 明文 secret 只展示一次 |
| A-11 | 我的应用：我的申请列表、状态、驳回原因、仅登记剩余天数与到期标色、待办入口 | FR-1.11、2.9 | 倒计时仅负责人与管理员可见 |
| A-12 | 管理员下线/归档：紧急下线开关（直接生效 + 审计） | FR-2.4、Q12 | 下线占用/归档不删数据 |

### 2.4 统一看板（Portal）

| # | 功能 | 对应 FR | 备注 |
|---|---|---|---|
| P-1 | 未登录先引导登录，登录后回跳原位置 | FR-1.8 | `next` 参数只允许站内相对路径 |
| P-2 | 卡片/列表：图标、名称、简介、分类标签、负责人/部门、状态标识 | FR-1.1、1.3 | 只展示「已发布」且当前用户可见 |
| P-3 | 搜索与筛选：按名称/描述/标签搜索，按分类、部门、状态筛选排序 | FR-1.2 | PostgreSQL `ILIKE`/trigram 足够，M1 不引入 ES |
| P-4 | 分区展示：统一登录（SSO）在上、仅登记（临时入口）在下并带「临时」标识；搜索筛选同时覆盖两区；空区自动隐藏 | FR-1.10、AC-12 | 升级 SSO 后自动移入上区 |
| P-5 | 点击进入：`launch` 接口先校验可见性/应用状态并记一条 `usage_events`，再返回入口（SSO 应用跳转应用自身发起 OIDC，或直接跳应用地址由应用触发；设计见 5.4） | FR-1.4、5.2、AC-03 | 未授权/已过期/已下线统一拦截并提示 |
| P-6 | 页面适配 PC 与基础响应式；无外部 CDN/字体/图标，全部本地资源 | FR-1.7、NFR-5、6.3 | 构建目标 Chromium ≥ 108、Firefox ≥ 115 |

### 2.5 可见性授权（Access）

| # | 功能 | 对应 FR | 备注 |
|---|---|---|---|
| G-1 | 三档可见性：全员 / 指定部门（含所有子部门）/ 指定用户；多个条件取并集 | FR-5.1、AC-03 | 学生按所在学院节点覆盖；指定用户可包含学生 |
| G-2 | 授权管理界面：应用详情页内维护授权项 | FR-5.1 | 授权变更写审计 |
| G-3 | 两处强制：看板查询过滤 + launch 接口拦截 | FR-5.2 | 越权统一返回 403/404 且不泄露存在性（NFR-1.7） |
| G-4 | 后台任务的授权判定（可用 `internal/access` 的纯函数） | — | 便于单测与复用 |

### 2.6 审计与管理后台

| # | 功能 | 对应 FR | 备注 |
|---|---|---|---|
| U-1 | 审计事件：登录/登出、密码重置、用户增删改/禁用、角色变更、应用申请/提交/审核/发布/下线/归档/到期、授权变更、凭证生成/重置、系统设置变更 | FR-10.1、10.2 | 只追加、不可改；记录操作人、IP、对象、变更前后摘要、trace_id |
| U-2 | 审计查询（管理员、审计员）、按动作/对象/时间过滤 | FR-9.6 | M1 不做导出 |
| U-3 | 管理后台：待审核列表与详情、应用列表/下线/归档、用户与组织、学籍与导入、角色分配、系统设置 | FR-9.1 ~ 9.3、9.5 | 页面清单见第 7 节 |
| U-4 | 系统设置：站点名/Logo、仅登记默认有效期（90 天）、附件大小/数量上限、附件必填开关与文案、申请表模板版本、登录失败锁定阈值 | FR-9.5、2.14、2.19 | 写入审计 |

### 2.7 工程基线（贯穿 M1）

| # | 交付物 | 对应 |
|---|---|---|
| E-1 | OpenAPI 3.1 契约（`api/openapi.yaml`），前端与集成测试以契约为准 | FR-8.2、NFR-7.1 |
| E-2 | 版本化 SQL 迁移（只增不改），启动自动迁移 + 只读启动检查 | NFR-7.6 |
| E-3 | 集成测试：登录、OIDC 授权码 + PKCE 往返、refresh 轮换、禁用失效、审核状态机、仅登记到期、可见性三种档位、附件权限、凭据重置 | NFR-7.2 |
| E-4 | 仓库根 `AGENTS.md`：目录职责、命令、离线构建、禁区 | NFR-7.4 |
| E-5 | 离线可复现构建：Go `vendor/`、前端 lockfile、多阶段 Dockerfile（arm64/amd64）、`docker compose`、镜像导出脚本 | NFR-7.5、NFR-6.1、6.3 |
| E-6 | `/healthz`（存活 + 依赖检查）、结构化日志（JSON）、`trace_id` 贯穿 | FR-10.4、NFR-3.3 |
| E-7 | 安全基线：密码哈希 Argon2id、CSRF、CSP 等安全响应头、登录限流与退避、输入校验、SSRF 防护（入口 URL 校验） | NFR-1 |

---

## 3. 模块边界与依赖

### 3.1 模块清单

| 模块（`internal/`） | 职责 | 拥有的表（写权限） | M1 |
|---|---|---|---|
| `platform` | 配置、数据库连接池、迁移、HTTP 中间件（认证态注入、CSRF、安全头、trace）、对象存储接口、定时任务调度、日志 | `schema_migrations`、`system_settings` | ✅ |
| `identity` | 用户、组织树、班级、角色、本地密码认证、会话、用户导入；`oidc` 子包：客户端、授权码、令牌、密钥、Discovery/JWKS | `departments`, `users`, `class_groups`, `roles`, `user_roles`, `oauth_clients`, `oauth_auth_codes`, `oauth_sessions`, `refresh_tokens`, `signing_keys` | ✅ |
| `catalog` | 应用聚合：申请、审核、附件、生命周期、凭证元数据、回调白名单（经 identity 接口落到 `oauth_clients`）、到期扫描 | `applications`, `app_owners`, `app_reviews`, `app_attachments`, `app_category`（可直接字段） | ✅ |
| `access` | 可见性授权项与应用级判定（纯函数 + 仓储） | `app_grants` | ✅ |
| `portal` | 看板只读查询、搜索、`launch` 编排（调用 catalog 状态、access 判定、写 usage） | 无（只读他模块表；`launch` 写事件走 analytics） | ✅ |
| `audit` | 审计写入（同步同事务）与查询 | `audit_logs` | ✅ |
| `analytics` | 访问事件写入（M1 仅写入，不做报表） | `usage_events` | ✅（最小） |
| `admin` | 管理后台 API 聚合层（组合 identity/catalog/access/audit，不直接写他模块表） | 无 | ✅ |
| `integration` | 外部适配器（通知、身份源、LLM）接口与占位实现 | 无 | 接口预留 |
| `kinds/app` | 应用（`kind=app`）的扩展点实现（未来多资产） | — | 预留（M1 可先并入 catalog，保持接口） |

### 3.2 依赖规则（单向、无环）

```
cmd/server
   └─ admin ──► catalog ──► identity(接口) ──► platform
        │          │            
        ├─► identity   ├─► access
        ├─► access     ├─► audit
        ├─► audit      └─► analytics
        └─► analytics

portal ──► catalog, access, analytics
identity, catalog, access, audit, analytics ──► platform
```

- **只允许向下依赖**：上层可以调用下层导出的 Go 接口；下层不得 import 上层，也不得读/写他模块拥有的表（跨模块读通过接口或只读查询服务）。
- **凭证与回调归属**：`oauth_clients`（client_id、secret 哈希、redirect/post-logout 地址）由 `identity` 独占；`catalog` 通过 `identity.ClientService` 接口创建/重置/更新回调，避免两处真相。
- **没有服务层套服务层**：每个模块暴露一个 `Service`（接口 + 实现）和 `Handler`（HTTP），内部按用例拆函数；不引入依赖注入框架/反射魔法（NFR-7.3）。
- **M1 不做事件总线**：领域通知（如审核通过后建凭证）在 `catalog` 内调用 `identity` 接口同步完成；`outbox_events` 表可先建不启用，M2 再用于通知/统计。

### 3.3 平台角色与权限点（M1 最小集）

| 角色 | 权限点 |
|---|---|
| `user` 普通用户 | `portal:read`、`apps:apply`（提交自己的申请）、`apps:read_own` |
| `app_owner` 应用负责人 | 继承 `user`，另有 `apps:manage_own`（编辑自己名下应用、上传附件、查看凭证/重置）、`credentials:reset_own` |
| `platform_admin` 管理员 | 全部管理与审核：`apps:review`、`apps:manage_all`、`users:write`、`org:write`、`settings:write`、`audit:read`、`credentials:reset_all` |
| `auditor` 审计员 | 只读 `audit:read`、`apps:read_all`、`users:read`（不可写） |

> 说明：普通用户可申请应用——提交后是否自动成为该应用负责人；为避免「谁都能挂应用」，申请强制绑定归属部门与承诺书（附件），由管理员审核把关。

---

## 4. 数据模型初稿（PostgreSQL）

约定：主键 UUID（`gen_random_uuid()`，PG13+ 内置 pgcrypto 可用或应用生成）；时间戳 `timestamptz`；所有表带 `created_at`、`updated_at`（只追加表只带 `created_at`）；软删除用状态字段；表名蛇形复数。

### 4.1 身份与组织

**departments**（组织树）

| 列 | 类型 | 说明 |
|---|---|---|
| dept_id | uuid PK | |
| parent_id | uuid NULL FK→departments | 学校节点 parent_id = NULL |
| name | text NOT NULL | |
| code | text NULL UNIQUE | 部门编码（导入/对接用） |
| sort | int NOT NULL DEFAULT 0 | 同级排序 |
| status | text NOT NULL DEFAULT 'active' | active / disabled |
| created_at / updated_at | timestamptz | |

索引：`parent_id`。子树查询用递归 CTE（数据量 < 数千节点，无需 ltree）。

**class_groups**（学生班级）

| 列 | 类型 | 说明 |
|---|---|---|
| class_id | uuid PK | |
| college_dept_id | uuid NOT NULL FK→departments | 学院节点 |
| major | text NOT NULL | 专业名称 |
| grade | text NOT NULL | 年级（如 `2024`） |
| name | text NOT NULL | 班名（如 `计算机1班`） |
| education_level | text NOT NULL | `undergrad` / `postgrad`（可配置扩展） |
| created_at / updated_at | timestamptz | |

唯一约束：`(college_dept_id, major, grade, name, education_level)`。

**users**

| 列 | 类型 | 说明 |
|---|---|---|
| user_id | uuid PK | 不可变；OIDC `sub` |
| username | text NOT NULL UNIQUE | 登录名 |
| password_hash | text NULL | Argon2id；仅本地凭证模式 |
| identity_type | text NOT NULL | `staff` / `undergrad` / `postgrad` |
| display_name | text NOT NULL | |
| email | text NULL | 唯一（部分索引，非空时唯一） |
| mobile | text NULL | |
| employee_no | text NULL | 唯一（部分索引）；教职工 |
| student_no | text NULL | 唯一（部分索引）；学生 |
| dept_id | uuid NOT NULL FK→departments | 教职工为部门/学院；学生为所在学院 |
| title | text NULL | 岗位/职称（教职工） |
| education_level / grade / major / class_id | text/text/text/uuid NULL | 仅学生；`class_id` FK→class_groups |
| custom_attributes | jsonb NOT NULL DEFAULT '{}' | 扩展字段值 |
| status | text NOT NULL DEFAULT 'active' | active / disabled / locked / resigned |
| failed_login_count | int NOT NULL DEFAULT 0 | |
| locked_until | timestamptz NULL | |
| last_login_at | timestamptz NULL | |
| created_at / updated_at | timestamptz | |

约束：`CHECK (identity_type IN ('staff','undergrad','postgrad'))`；`CHECK (identity_type='staff' OR class_id IS NOT NULL OR grade IS NULL)`（学生字段一致性在服务层校验，DB 只做基础约束）。

**roles / user_roles**

- `roles(code PK, name, description)`，M1 内置 `user` / `app_owner` / `platform_admin` / `auditor`；
- `user_roles(user_id FK, role_id FK, granted_by, granted_at)`，PK `(user_id, role_id)`。

**oauth_clients**（应用客户端；`app_id` 关联 catalog 的应用）

| 列 | 类型 | 说明 |
|---|---|---|
| client_id | text PK | 由平台生成 |
| secret_hash | text NULL | 仅 SSO 应用；局部隐藏算法（不可逆） |
| app_id | uuid NULL UNIQUE | 关联 `applications.app_id`（逻辑外键，不建跨模块 FK 亦可） |
| name | text NOT NULL | |
| redirect_uris | jsonb NOT NULL DEFAULT '[]' | 登录回调白名单 |
| post_logout_redirect_uris | jsonb NOT NULL DEFAULT '[]' | |
| scopes | text[] NOT NULL DEFAULT '{openid,profile,email}' | |
| status | text NOT NULL DEFAULT 'active' | active / revoked |
| created_at / updated_at | timestamptz | |

**oauth_auth_codes**：`code_hash PK, client_id, user_id, redirect_uri, scope, code_challenge, code_challenge_method, nonce, expires_at, consumed_at NULL, created_at`（code 一次性，消费即写 `consumed_at`；建议同事务标记）。

**oauth_sessions**：`session_id uuid PK, user_id, created_at, expires_at, last_seen_at, ip inet NULL, user_agent text NULL, revoked_at NULL`（平台登录态 Cookie 存 `session_id` 签名值）。

**refresh_tokens**：`token_hash PK, session_id FK, client_id, user_id, family_id uuid, scope, expires_at, rotated_at NULL, revoked_at NULL, created_at`；轮换时旧行写 `rotated_at`，若检测到已轮换令牌被再次使用 → 吊销整个 `family_id`。

**signing_keys**：`kid text PK, alg text, public_jwk jsonb, private_key_enc bytea, status text (active/retired), created_at, retired_at NULL`。

### 4.2 应用、审核与授权

**applications**

| 列 | 类型 | 说明 |
|---|---|---|
| app_id | uuid PK | |
| slug | text NOT NULL UNIQUE | 唯一英文标识，小写字母/数字/中划线 |
| name | text NOT NULL | |
| summary | text NOT NULL DEFAULT '' | 一句话简介 |
| icon | text NULL | 图标（本地存储 key 或内置图标名） |
| entry_url | text NOT NULL | 入口 URL（校验 http/https，禁内网元数据地址） |
| dept_id | uuid NOT NULL FK→departments | 归属部门/学院 |
| auth_mode | text NOT NULL | `sso` / `listed` |
| status | text NOT NULL DEFAULT 'draft' | 见 4.3 状态机 |
| category | text NULL | 分类（M1 单值即可） |
| tags | text[] NOT NULL DEFAULT '{}' | |
| environment | text NOT NULL DEFAULT 'prod' | prod / test |
| listed_expires_at | timestamptz NULL | 仅 `auth_mode=listed` 且已发布时非空 |
| contact | text NULL | 负责人联系方式（如未在用户资料中） |
| description | text NULL | 详细说明（详情页用） |
| published_at | timestamptz NULL | |
| offline_at | timestamptz NULL | |
| archived_at | timestamptz NULL | |
| created_by | uuid FK→users | 申请人 |
| created_at / updated_at | timestamptz | |

索引：`status`、`dept_id`、`auth_mode`、`listed_expires_at`（到期扫描部分索引 `WHERE status='published' AND auth_mode='listed'`）。

**app_owners**：`app_id FK, user_id FK, is_primary bool, created_at`，PK `(app_id, user_id)`。

**app_reviews**（审核记录；一次「提交」对应一组记录，M1 一步）

| 列 | 类型 | 说明 |
|---|---|---|
| review_id | uuid PK | |
| app_id | uuid NOT NULL FK→applications | |
| action_type | text NOT NULL | `new` / `renew` / `change` / `to_sso` |
| step_no | int NOT NULL DEFAULT 1 | 预留多级 |
| total_steps | int NOT NULL DEFAULT 1 | 预留多级 |
| status | text NOT NULL DEFAULT 'pending' | pending / approved / rejected |
| submitted_by | uuid FK→users | |
| submitted_at | timestamptz | |
| snapshot | jsonb NOT NULL | 提交时的申请快照（元数据、可见性、变更前后差异），审核页展示与留痕用 |
| reviewer_id | uuid NULL FK→users | |
| decision_comment | text NULL | 驳回必填；通过可填审批依据（线下会签说明） |
| listed_expires_at_after | timestamptz NULL | 通过时写入的到期时间（仅登记） |
| template_version | text NULL | 提交时申请表模板版本 |
| decided_at | timestamptz NULL | |
| created_at | timestamptz | |

索引：`(app_id, submitted_at desc)`、`status`、`(reviewer_id, decided_at)`。

**app_attachments**：`attachment_id uuid PK, app_id FK, review_id FK NULL, file_name text, mime text, size_bytes bigint, sha256 text, storage_key text, uploaded_by uuid FK, created_at`。约束 `mime IN ('application/pdf','image/jpeg','image/png')`，大小上限在服务层按设置校验。

**app_grants**：`grant_id uuid PK, app_id FK, subject_type text (all/department/user), subject_id uuid NULL, created_by, created_at`。约束：`subject_type='all'` 时 `subject_id IS NULL`，其余非空；唯一索引 `(app_id, subject_type, COALESCE(subject_id, '00000000-0000-0000-0000-000000000000'))`。

### 4.3 应用状态机

```
草稿 draft ──提交──► 待审核 pending
待审核 pending ──通过──► 已发布 published
待审核 pending ──驳回──► 已驳回 rejected ──重新编辑并提交──► pending
已发布 published ──管理员下线/维护──► maintenance / offline
已发布 published (auth_mode=listed, listed_expires_at <= now) ──定时任务──► expired
expired ──负责人提交续期──► pending（审核通过后 published + 新 listed_expires_at）
rejected / offline / expired ──归档──► archived
```

- 合法迁移在服务层用一张显式表（`allowedTransitions` map）校验；非法迁移返回 409。
- 续期/变更/转 SSO 期间，应用**保持原状态继续可见**（pending 审核不隐藏已上线的应用）；审核通过后一次性生效，驳回则保持原状。
- 首次申请停在 `draft`；草稿不对外可见、不占 slug 冲突？slug 在创建时即占用（唯一），归档后 slug 保留不复用。

### 4.4 审计、事件与设置

**audit_logs**（只追加）：`log_id bigserial PK, ts timestamptz DEFAULT now(), actor_type text (user/system/oidc_client), actor_id text NULL, action text NOT NULL, target_type text, target_id text, detail jsonb NOT NULL DEFAULT '{}', ip inet NULL, trace_id text NULL`；索引 `(ts desc)`、`(target_type, target_id)`、`action`；DB 层只授予 INSERT/SELECT 权限（应用角色无 UPDATE/DELETE）。

**usage_events**（只追加）：`event_id bigserial PK, app_id uuid, user_id uuid, dept_id uuid, ts timestamptz, result text (success/denied), source text (portal)`；索引 `(app_id, ts)`、`(user_id, ts)`。

**system_settings**：`key text PK, value jsonb NOT NULL, updated_by uuid, updated_at`；初始配置项：`site.name`、`site.logo`、`listed.default_days=90`、`attachment.max_size_mb`、`attachment.max_count`、`attachment.required.{new,renew,change,to_sso}=false`、`attachment.prompt`、`template.version=1.0`、`login.fail_threshold`、`login.lock_minutes`。

**outbox_events**（建表不启用）：`id bigserial PK, event_type, payload jsonb, created_at, processed_at NULL`。

### 4.5 关系要点

- `users.dept_id → departments`；学生的 `class_id → class_groups`（其 `college_dept_id` 应等于或以服务层校验与 `users.dept_id` 一致）。
- `applications.dept_id → departments`；`applications.created_by → users`；`app_owners` 关联负责人。
- `applications` ↔ `oauth_clients`：`app_id` 一对一（仅 SSO 应用有凭证；仅登记无客户端）。
- `app_grants.subject_id` 按类型指向 `departments.dept_id` 或 `users.user_id`。

---

## 5. 关键流程

### 5.1 本地登录与会话

1. `POST /api/v1/auth/login`（即 OIDC 授权端点登录页表单提交）校验用户名密码 → 失败计数/锁定 → 成功建 `oauth_sessions`，下发签名 Cookie（HttpOnly、Secure、SameSite=Lax）。
2. 每个请求中间件解析 Cookie → 加载会话与用户 → 检查 `user.status='active'`、`session.revoked_at IS NULL`、未过期 → 注入当前用户上下文。
3. 登录失败 5 次锁定 10 分钟（可配置）；成功登录清零计数并写 `last_login_at`；登录/失败/锁定均写审计（失败记 username，不记密码）。
4. 登出：撤销当前会话 → 清 Cookie（M1 不联动其他应用）。

### 5.2 OIDC 授权码 + PKCE（薄 IdP）

1. 应用将浏览器重定向到 `GET /oauth2/authorize?response_type=code&client_id=…&redirect_uri=…&scope=openid profile&state=…&nonce=…&code_challenge=…&code_challenge_method=S256`。
2. 平台校验 client 与 `redirect_uri` 白名单；若未登录，先展示登录页（保存授权请求于服务端短期状态），登录后回到 authorize。
3. 生成一次性 code（存 `code_hash`、client、用户、redirect_uri、scope、challenge、nonce、有效期 5 分钟），302 到 `redirect_uri?code=…&state=…`。
4. 应用后端 `POST /oauth2/token`（`grant_type=authorization_code`，带 `code_verifier`、client 认证）→ 校验 code 未使用且未过期、PKCE 匹配、redirect_uri 一致 → 发 ID Token（JWT，ES256）+ Access Token（JWT 或随机不透明串，M1 用 JWT 便于资源端自校验，`aud=client_id`）+ Refresh Token（不透明随机串，存哈希）。
5. 刷新：`grant_type=refresh_token` → 轮换（旧 token 标 `rotated_at`，新 token 同 `family_id`）；若检测到已轮换 token 复用 → 吊销整个 family，审计告警事件。
6. `GET /oauth2/userinfo`（Bearer access token）返回 scope 允许的 claims；`POST /oauth2/revoke` 撤销 refresh；`POST /oauth2/introspect` 供需要中心校验的场景。
7. JWKS：`GET /oauth2/jwks` 返回 active + retired 公钥；密钥轮换脚本/命令生成新 key，旧 key 保留 ≥ 30 天。

**核心测试**（集成测试）：完整授权码 + PKCE 往返；错误 verifier 拒绝；code 重放拒绝；refresh 轮换与复用检测；禁用用户后 refresh 失败；回调白名单外地址 400。

### 5.3 申请、审核与发布

1. 负责人创建草稿（填元数据）；可保存多次。
2. 提交时按 `auth_mode` 走差异校验：
   - `sso`：至少一个 `redirect_uri`（登录回调），可选登出回调；
   - `listed`：前端先展示引导页 → 勾选「知悉」→ 才能提交；服务端校验 `listed_acknowledged=true`。
3. 附件必填检查（按 `action_type` 读取设置）；创建 `app_reviews`（`status=pending`、快照、模板版本）→ 应用状态转 `pending`。
4. 管理员审核页看待审列表 → 查看快照与附件 → 通过/驳回：
   - 通过：`app_reviews` 更新；`applications.status=published`；`published_at=now()`；若 `auth_mode=listed` 写 `listed_expires_at = 通过时间 + 有效期（默认 90 天，可改）`；若 `auth_mode=sso` 且尚无 client → identity 创建 client 并生成 secret（仅此时展示一次，或由管理员重置时展示）。
   - 驳回：`status=rejected`，`decision_comment` 必填。
   - 两次操作同事务写审计；并发审核用 `reviews.status='pending'` 的条件更新（乐观锁，`RowsAffected=0` 返回 409）。
5. 续期/变更/转 SSO：同一条申请流程生成新 review（`action_type` 区分），通过后更新应用对应字段；转 SSO 通过后原 `listed_expires_at` 清空。

### 5.4 看板查询与进入

- **查询**：`portal` 查询 `applications` 中 `status IN ('published','maintenance')` 的应用，再经 `access` 过滤当前用户可见项（按 `dept_id` 递归子树或指定用户匹配）；按 `auth_mode` 分组返回（SSO 在前，仅登记在后），空组不返回。搜索在 SQL 层 `name/summary/tags` 模糊匹配。
- **进入 `GET /api/v1/portal/apps/{id}/launch`**：
  1. 加载应用，状态非 `published`/`maintenance` → 拒绝：`expired` 提示「临时入口已过期，请联系负责人续期」；`offline/archived` 提示已下线；
  2. `access` 判定不可见 → 403（不泄露名称）；
  3. 写 `usage_events`（`result=success`；被拒也写 `denied`）；
  4. 返回 `{ redirect_url }`（入口 URL 原样，或应用要求时直接跳转）；前端新标签页打开。**SSO 应用**同样先跳入口 URL，由应用自身发起 OIDC 登录（应用已配置好平台 issuer）；平台不代替应用完成登录。
- **入口 URL 校验**：只允许 `http/https`，禁止 `file://`、`javascript:`，解析后拒绝回环/链路本地/云元数据地址（SSRF 基线，NFR-1.3）。

### 5.5 仅登记到期与续期

- 后台定时任务（每 60 秒）：`UPDATE applications SET status='expired' WHERE status='published' AND auth_mode='listed' AND listed_expires_at <= now()`（返回更新行数，逐行写审计 `app.listed_expired`）。单实例部署，多实例时用 PG advisory lock 防重。
- 续期：负责人在「我的应用」点「申请续期」→ 生成 `action_type=renew` 的 review（应用保持 `expired` 或原状态，看板仍隐藏/未恢复）；审核通过后写新的 `listed_expires_at` 并把状态恢复为 `published`。
- 倒计时：`remaining_days` 为查询时计算（`listed_expires_at - now()`），不落库；≤ 14 天标黄，≤ 3 天标红（管理后台 + 我的应用可见）。

### 5.6 用户禁用

- 管理员禁用：同事务 `users.status='disabled'` + 撤销该用户全部 `oauth_sessions` 与非轮换中的 `refresh_tokens` + 写审计。
- 效果：现有浏览器会话下一步请求即 401；refresh 失败；已签发 access token 在 ≤ 15 分钟内自然过期。AC-02。

### 5.7 批量导入

- 上传 CSV（UTF-8，带表头）或 XLSX；模板可下载（教职工、学生两张模板，或一张含身份类型的统一模板）。
- 逐行校验：必填、唯一（username/employee_no/student_no）、学院存在、班级匹配（不存在则自动建或报错——M1 建议**自动创建 `class_groups`** 并记录，可从设置关闭）；返回明细报告（成功数、失败行号与原因），全部在单事务内执行或分块提交（M1 选择单事务、上限 2,000 行）。

---

## 6. API 提纲（`/api/v1`，详见 `api/openapi.yaml`）

约定：
- 成功 `{ "data": ... }`；字段用 camelCase；时间为 UTC ISO 8601；
- 错误 `{ "error": { "code": "…", "message": "…", "traceId": "…", "details": {...} } }`；
- 列表 `{ "data": [...], "page": { "page": 1, "pageSize": 20, "total": 0 } }`，默认 pageSize 20、上限 100；
- 写接口支持 `Idempotency-Key` 头（M1 实现关键提交类接口即可）；
- 浏览器端会话走 Cookie；写请求需 `X-CSRF-Token`；OIDC 端点按标准协议。

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/api/v1/auth/login` | 公开 | 用户名密码登录（HTML 表单/POST；成功下发会话 Cookie） |
| POST | `/api/v1/auth/logout` | 登录 | 登出 |
| GET | `/api/v1/me` | 登录 | 当前用户、角色、权限点 |
| GET | `/api/v1/portal/apps` | `portal:read` | 看板列表：`q`、`category`、`authMode`、`sort`、分页；返回值含 `sections: {sso: [...], listed: [...]}` 或扁平列表带 `authMode`（前端分组） |
| GET | `/api/v1/portal/apps/{id}` | `portal:read` | 应用详情（可见性校验） |
| GET | `/api/v1/portal/apps/{id}/launch` | `portal:read` | 校验 + 记事件，返回 `{redirectUrl}` |
| POST | `/api/v1/apps` | `apps:apply` | 创建草稿 |
| GET | `/api/v1/apps` | 登录 | 「我的应用」/管理员看全部：`mine`、`status`、`authMode` |
| GET / PATCH | `/api/v1/apps/{id}` | 负责人/管理员 | 查看 / 编辑草稿与可改字段 |
| POST | `/api/v1/apps/{id}/submit` | 负责人/管理员 | 提交审核（`actionType=new/renew/change/to_sso`，`listedAcknowledged`） |
| POST | `/api/v1/apps/{id}/attachments` | 负责人/管理员 | multipart 上传附件；返回附件元数据 |
| GET | `/api/v1/apps/{id}/attachments/{aid}` | 本人/审核人/管理员 | 下载/预览（`Content-Disposition: inline`） |
| GET | `/api/v1/apps/{id}/credentials` | 负责人/管理员 | 显示 client_id、secret 前缀（明文仅创建/重置响应中一次返回） |
| POST | `/api/v1/apps/{id}/credentials/reset` | 负责人/管理员 | 重置 secret（返回新 secret 一次） |
| GET | `/api/v1/admin/reviews` | `apps:review` | 待审核/已办列表 |
| GET | `/api/v1/admin/reviews/{rid}` | `apps:review` | 审核详情（快照 + 附件列表） |
| POST | `/api/v1/admin/reviews/{rid}/decision` | `apps:review` | `{decision: "approve"/"reject", comment, listedExpiresAt?}` |
| GET | `/api/v1/admin/apps` | `apps:manage_all` | 全部应用（含已过期、即将到期筛选） |
| POST | `/api/v1/admin/apps/{id}/offline`、`/archive`、`/maintenance` | `apps:manage_all` | 状态操作（均写审计） |
| GET | `/api/v1/admin/apps/expiring` | `apps:manage_all` | 即将到期列表（`days=14`） |
| GET / POST | `/api/v1/departments`、PATCH `/api/v1/departments/{id}` | `org:write` | 组织树维护（GET 登录可读） |
| GET / POST | `/api/v1/class-groups`、PATCH `/api/v1/class-groups/{id}` | `org:write` | 班级维护 |
| GET / POST | `/api/v1/users`、PATCH `/api/v1/users/{id}`、POST `/api/v1/users/{id}/disable` 等 | `users:write` | 用户管理（`GET` 需 `users:read`） |
| POST | `/api/v1/users/import` | `users:write` | 上传 CSV/XLSX；返回导入结果摘要 |
| GET | `/api/v1/users/import-template` | `users:write` | 下载导入模板 |
| GET | `/api/v1/users/{id}/roles`、PUT 替换 | `users:write` | 角色分配 |
| GET / PATCH | `/api/v1/settings` | `settings:write` | 系统设置（读取登录可读） |
| GET | `/api/v1/settings/template` | 登录 | 下载申请表模板（当前版本或指定版本） |
| POST | `/api/v1/settings/template` | `settings:write` | 上传新版本模板 |
| GET | `/api/v1/audit-logs` | `audit:read` | 审计查询（`action`、`targetType`、`targetId`、`from`、`to`、分页） |

**OIDC 端点**（非 `/api/v1` 前缀）：`/.well-known/openid-configuration`、`/oauth2/authorize`、`/oauth2/token`、`/oauth2/userinfo`、`/oauth2/jwks`、`/oauth2/revoke`、`/oauth2/introspect`。

**运维端点**：`GET /healthz`（进程存活 + DB ping；不返回敏感细节）、`GET /readyz`。

---

## 7. 前端页面与路由（SPA）

| 路由 | 页面 | 主要角色 | 说明 |
|---|---|---|---|
| `/login` | 登录 | 公开 | 用户名/密码；支持 `next` 回跳 |
| `/` | 看板 | 登录用户 | 分区（统一登录 / 仅登记）、搜索、筛选、卡片、进入 |
| `/apps/:slug` 或 `/apps/:id` | 应用详情 | 登录用户 | 描述、负责人/部门、状态、进入按钮、升级/续期入口（负责人） |
| `/my-apps` | 我的应用 | 负责人 | 列表、状态、驳回原因、到期倒计时、操作入口 |
| `/my-apps/new`、`/my-apps/:id/edit` | 申请表单 | 负责人 | 分步表单：基本信息 → 接入方式（仅登记先出引导页）→ 附件 → 提交 |
| `/me` | 个人中心 | 登录用户 | 资料、角色、修改密码、登出 |
| `/admin/reviews`、`/admin/reviews/:id` | 审核列表/详情 | 管理员 | 快照、附件预览、通过/驳回、调整有效期、审批依据 |
| `/admin/apps`、`/admin/apps/:id` | 应用管理 | 管理员 | 列表、下线/维护/归档、授权项维护、凭证重置 |
| `/admin/users`、`/admin/org`、`/admin/class-groups` | 用户/组织/班级 | 管理员 | 增删改、禁用、导入（含模板下载）、筛选 |
| `/admin/settings` | 系统设置 | 管理员 | 站点、有效期默认值、附件策略与必填开关、模板版本、登录策略 |
| `/admin/audit` | 审计日志 | 管理员/审计员 | 过滤查询（只读） |

前端工程约定：React + TypeScript + Vite，`react-router-dom`、TanStack Query（服务端状态）、轻量表单校验；CSS 手写或极少工具类（不引入大体积 UI 库/CDN）；图标用本地 SVG sprue；`vite build.target` 设为 `['chrome108','firefox115']`（覆盖 Win7 基线）；不引用任何外部字体/脚本/图片。

---

## 8. 工程骨架

```
cmd/server/                 入口：配置加载、DB 连接、迁移、路由注册、定时任务启动
api/
  openapi.yaml              OpenAPI 3.1 契约（唯一接口真相）
internal/
  platform/                 配置、DB、pgx 事务助手、HTTP 中间件、RequestID/trace、日志、存储接口、定时任务、CSRF
    config/  db/  httpx/  storage/  jobs/  logging/
  identity/
    service.go  repo.go  handler.go  import.go  password.go
    oidc/                   authorize、token、jwks、discovery、client、keys、refresh
  catalog/
    service.go  repo.go  handler.go  state.go  expiry.go
  access/
    service.go  repo.go  eval.go（纯函数：canView(user, app, grants, orgTree)）
  portal/
    service.go  handler.go
  audit/  analytics/  admin/  integration/  kinds/app/
pkg/                       可选的对外可复用小包（如 oidc 客户端辅助，M1 可空）
migrations/                0001_init.sql ...（golang-migrate / goose 兼容命名）
web/                       React + TS + Vite；build 产物 dist/ 由 Go embed 打进二进制
  src/  public/  vite.config.ts  package.json  pnpm-lock.yaml
deploy/
  Dockerfile（多阶段，静态二进制；基础镜像选 arm64 可用的极简镜像）
  docker-compose.yml（server + postgres，volume 持久化）
  scripts/ (build-offline.sh、export-image.sh、load-image.sh)
docs/                      requirements、m1-design、templates、adr/
examples/                  最小 SSO demo RP（后补；先给配置说明）
AGENTS.md                  仓库说明书（NFR-7.4）
Makefile                   常用命令入口
```

构建要点：
- 交叉编译：`CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o dist/vibeatrium ./cmd/server`（x86_64 同理）；静态二进制 + `embed` 的前端产物与迁移文件，运行镜像可不带 shell（但便于排障 M1 可用 distroless/alpine）。
- 依赖离线：`go mod vendor` 提交 vendor/；前端 `pnpm install --frozen-lockfile` 产出的依赖缓存由有网构建机构建；生产镜像不需要 node。
- 数据库迁移：启动时自动执行（带 advisory lock），迁移命令也可独立执行；只增不改。
- 配置：`VIBEATRIUM_` 前缀环境变量 + 可选 `.env`；关键项 `LISTEN_ADDR`、`DATABASE_URL`、`PUBLIC_BASE_URL`、`SESSION_SECRET`、`ENCRYPTION_KEY`（签名私钥加密用）、`STORAGE_DIR`、`DEFAULT_LISTED_DAYS`。禁止把机构名/域名写死在代码里。

`AGENTS.md` 最小内容：项目一句话；目录与职责；运行/测试/构建/迁移命令；离线构建方式；代码规范（`gofmt`、`go vet`、sqlc 生成）；禁止事项（不手改库结构、不引入未评估依赖、不在日志中输出令牌/密码/密钥、不破坏模块依赖方向）。

---

## 9. 实施切片（每片可独立验收）

| 切片 | 内容 | 验收（Exit Criteria） |
|---|---|---|
| S0 工程底座 | 仓库骨架、config、迁移框架、OpenAPI 空壳、compose、Dockerfile、`AGENTS.md`、`/healthz`、CI 脚本（本地） | `make dev-up && make test` 通过；arm64 镜像可构建 |
| S1 身份与组织 | 组织树、用户、角色、班级、学生学籍、导入、密码登录、会话、基础管理页面 | 能导入含本科生/研究生的名单并登录；AC-15 前半通过 |
| S2 薄 IdP | discovery/JWKS、authorize、token、refresh 轮换与撤销、userinfo、revoke、introspect、密钥、client 管理、demo RP | 授权码 + PKCE 全流程集成测试通过；禁用用户后 refresh 失败 |
| S3 应用注册与审核 | 申请表单、模板下载、附件上传/预览、引导页、审核单级流、状态机、凭证生成/重置、仅登记到期任务 | 可完成 新建→提交→驳回→重提→通过→发布；到期自动过期（AC-04/11/12/13/14 对应逻辑） |
| S4 看板与授权 | 三档授权、看板分区、搜索筛选、launch 拦截与事件记录、我的应用倒计时/续期/转 SSO | AC-03、AC-11 后半、AC-12 后半通过；SSO 与仅登记分区正确 |
| S5 审计、设置与安全加固 | 审计写入与查询页、系统设置、登录锁定、CSRF/安全头、SSRF 校验、权限矩阵测试、端到端走查 | 审计覆盖度清单逐项勾选；安全自查项通过；Win7 浏览器基线实测清单就绪 |
| S6 离线交付与试点 | arm64/x86 镜像导出脚本、离线安装文档、种子数据、接入指南 v1、试点接入 2–3 个应用 | 内网单机 docker compose 离线拉起；试点应用完成接入 |

依赖关系：S1 → S2 → S3 → S4 → S5；S0 可与 S1 并行；S6 从 S3 起可提前准备打包脚本。每片结束同步更新 OpenAPI、迁移与文档（NFR-7.6）。

---

## 10. 本次设计待确认项（请评审时逐条确认）

| # | 问题 | 建议 |
|---|---|---|
| D-1 | 用户字段最终冻结（含学号/班级字段） | 按 4.1 `users` 表初稿冻结；扩展字段先进 `custom_attributes` |
| D-2 | 学生班级是否自动创建于导入过程 | 建议默认自动创建（可在设置关闭），减少导入前手工建班 |
| D-3 | 申请人角色门槛：所有登录用户都可提交申请，还是需管理员先授予 `app_owner` | 建议所有登录用户可提交，管理员审核把关；不额外增加申请前审批 |
| D-4 | 管理员当本人提交申请时能否自审 | 建议允许但审核记录标注「自我审核」，并写审计；有第二名管理员时建议交叉审核 |
| D-5 | 应用「维护中」是否仍可从看板进入 | 建议展示状态且允许进入（由应用自身决定），下线/过期/归档则拦截 |
| D-6 | 附件存储位置 | M1 本地磁盘目录（挂载 volume），接口按对象存储抽象；后续可切 MinIO |
| D-7 | 导入文件格式 | CSV + XLSX；单次上限 2,000 行、10 MB |
| D-8 | 站点访问地址 / 内网域名 | 待定，`PUBLIC_BASE_URL` 配置化；模板占位待替换 |

---

*本文件为 M1 设计初稿，随评审意见迭代；与 `docs/requirements.zh-CN.md` 冲突时以需求文档为准并回改本文。*
