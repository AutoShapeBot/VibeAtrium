# VibeAtrium

> **One lobby, one pass, every employee-built app.**
> 一个大厅、一张通行证，装下公司里所有自建应用。

`Status: M1 complete (requirements v0.8 · M1 design v0.1 · tested locally on amd64 & arm64 images) · Last updated: 2026-12-23`

VibeAtrium 是企业/校园内自建应用（vibe-coded apps）的**统一门户、应用注册中心、身份中枢与使用洞察平台**。
它让信息部门对分散在各处的员工自建系统做到「看得见、进得来、管得住、算得清」，也让员工在一个看板里发现并直接进入所有已接入系统，登录一次即可通行。

**Target deployment**: 校园/企业内网、离线环境、Docker 部署（ARM64 + 麒麟/统信）；PC 浏览器优先（含 Win7 上的 Chrome 109 / Firefox ESR 115）；LLM 通过 OpenAI 兼容网关对接本地模型（Qwen / DeepSeek）。

**Stack**: Go backend · React + TypeScript + Vite SPA · PostgreSQL · modular monolith on single-host Docker Compose. Engineering baseline for LLM-written maintenance: spec-first, tests as guardrails, anti-magic modules, `AGENTS.md`, reproducible offline builds (NFR-7).

**It is not**: 低代码搭建平台、应用托管/运行环境、业务流量网关，也不替代企业现有账号体系（可与之对接）。

## Core pillars

| # | Pillar | What it delivers | Spec |
|---|--------|------------------|------|
| 1 | **Unified Portal Board** | 统一入口看板：应用卡片、分类检索、状态与健康标识、常用/收藏 | FR-1 |
| 2 | **App Registry & Lifecycle** | 应用注册、审核、发布、版本、健康巡检、凭证轮换、下线归档 | FR-2 |
| 3 | **Identity & SSO** | 用户/组织模型、统一身份源、OIDC 单点登录与单点登出、子系统接入规范 | FR-3 ~ FR-5 |
| 4 | **Usage Analytics** | 按应用/部门/时间的访问、活跃、可用性统计与导出 | FR-6 |
| 5 | **AI Copilot** | 页面右下角内置 Agent，按自然语言需求检索与推荐系统；可插拔 LLM | FR-7 |
| 6 | **API-first & Agent-operable** | 全功能开放 API（无 UI 亦可完成全部操作）、OpenAPI 文档、细粒度鉴权与限流 | FR-8 |

## Design principles

- **Front-end / back-end decoupled** — SPA or SSR front-end consumes the same public API as any external client.
- **API-first, headless-capable** — every user-facing capability has a documented, scoped API.
- **Agent-ready security** — OAuth2 scopes, service accounts, token rate limiting, audit for every machine action.
- **Modular monolith first** — clean domain modules (`identity`, `registry`, `analytics`, `agent`, `audit`) with an event bus, ready to split later.
- **Pluggable by design** — identity providers, LLM providers, notification channels and dashboard widgets are adapters behind interfaces.
- **Convention over protocol invention** — reuse OIDC / OAuth2 / JWT / OpenAPI / MCP rather than custom auth.
- **LLM-maintainable engineering** — code is mostly written and maintained by LLMs; humans own specs, review and ops. Spec-first (OpenAPI, migrations, Markdown), tests as guardrails, anti-magic modules, `AGENTS.md`, reproducible offline builds.

## Implementation status

**M1 (MVP) is implemented and tested locally** (Go backend + React SPA + PostgreSQL; single binary with embedded web assets; Docker images build for amd64 and arm64; `docker compose` stack runs):

- ✅ Identity & org tree, students (college → major/grade → class, undergrad/postgrad), roles, **CSV & XLSX import**, local login with lockout
- ✅ Application registry: draft → submit → single-step review → publish; `new / renew / to_sso / change` requests; listed-mode SSO-guidance acknowledgement, 90-day expiry job, renew & upgrade-to-SSO, post-publish **change requests** with review diffs, evidence attachments (upload/download/delete with physical file cleanup), form template download/upload, client credentials generation/reset
- ✅ Portal board split into SSO / listed sections, search, three-tier visibility (all / department incl. sub-departments / specific users), launch interception + usage event recording
- ✅ OIDC Provider（thin IdP on `zitadel/oidc`）: discovery, `/oauth2/authorize`（平台登录桥 `/oauth2/login`）, `/oauth2/token`（authorization code + PKCE S256, refresh token rotation with reuse detection）, `/oauth2/userinfo`, `/oauth2/keys`（RS256 JWKS）, `/oauth2/introspect`, `/oauth2/revoke`, `/oauth2/logout`; scopes `openid profile email phone department offline_access`; **signing key rotation & pruning** via admin API/UI
- ✅ Audit log (append-only), system settings, admin console pages
- ✅ Engineering baseline: `AGENTS.md`, OpenAPI outline, versioned migrations, Go unit tests + end-to-end smoke scripts (`scripts/e2e/m1_smoke.py`, `scripts/e2e/oidc_smoke.py`), multi-stage Dockerfile + compose (verified on amd64; arm64 image built with buildx/QEMU)
- ⏳ Next (M2): usage analytics dashboard, single logout across apps, notifications, announcements/favorites

Quick start (local): start PostgreSQL on `127.0.0.1:55432` (data dir `.data/pg`, see `AGENTS.md`), run `bin/vibeatrium.exe` with `VIBE_DATABASE_URL`, `VIBE_STORAGE_DIR`, `VIBE_PUBLIC_BASE_URL`, or `docker compose -f deploy/docker-compose.yml up -d --build` (`TARGETARCH=amd64` for local x86, default `arm64` for 信创 hosts). Default admin `admin` / `Admin@12345` — change it after first login.

## Documentation

- [需求规格说明书（中文，完整版）](docs/requirements.zh-CN.md)
- [M1 详细设计（功能清单、模块边界、数据模型、API 提纲、工程骨架）](docs/m1-design.zh-CN.md)
- [OIDC 接入规范（子系统接入 v1）](docs/oidc-integration.zh-CN.md)
- [使用手册（平台内置，按角色展示）](docs/manual/) — 门户使用、应用负责人、平台管理员、审计员、OIDC/API 接入开发；页面入口 `/help`，亦可通过 `GET /api/v1/manuals` 读取（`?format=markdown`）
- [OpenAPI 契约](api/openapi.yaml) — 运行时可通过 `GET /api/v1/openapi.yaml` 获取（需登录）
- [应用接入申请表模板 v1.0](docs/templates/VibeAtrium应用接入申请表-v1.0.docx) — 线下两级会签用，平台内提供下载入口（FR-2.17）

## Roadmap (draft)

| Milestone | Scope |
|-----------|-------|
| M0 | 需求评审、用户字段冻结、技术选型、接入规范 v1 |
| M1 (MVP) | 看板（SSO / 仅登记分区）+ 应用注册/审核（模板、附件、仅登记 90 天有效期）+ 三档可见性授权 + 本地用户与组织（含学生学籍）+ OIDC SSO + 审计日志 |
| M2 | 使用统计看板 + 角色权限 + 凭证轮换 + 单点登出 + 通知 |
| M3 | 开放 API 体系完善（OpenAPI、Service Account、限流）+ AI Copilot |
| M4 | 扩展点生态：身份源适配器、MCP Server、观测告警、可选的 OLAP 分析 |

## Repository layout (planned)

```
docs/         requirements, integration specs, templates (接入申请表)
apps/         portal (front-end) and api (back-end) — TBD
packages/     shared SDKs, OIDC client helpers, OpenAPI clients
```
