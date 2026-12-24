# 应用接入与开发指引（OIDC / API）

> 适用对象：接入统一登录（SSO）的应用开发者、负责对接平台接口的老师与运维同学。
> 本平台采用标准 **OIDC（授权码 + PKCE）**，不自定义认证协议；应用只需使用任意成熟的 OIDC / OAuth2 客户端库。

## 1. 选择接入方式

| | 统一登录（SSO / OIDC） | 仅登记（临时入口） |
|---|---|---|
| 是否需要改造 | 需要按本文接入 OIDC（或前置网关代理） | 不需要 |
| 用户登录 | 平台已确认身份，应用直接拿到可信用户信息 | 跳到应用后仍需在应用里登录 |
| 有效期 | 长期有效，随应用状态 | 默认 90 天，到期下线需续期 |
| 禁用联动 | 用户禁用后令牌撤销、刷新被拒 | 平台无法联动应用内会话 |
| 凭证 | 审核通过后生成 `client_id` / `client_secret` | 无 |

**建议**：涉及成绩、财务、人事、科研等敏感数据或已有独立账号体系的应用优先走 SSO；临时页面与短周期小工具可先「仅登记」，再按需升级为 SSO。

## 2. 接入参数速查

- **Issuer**：平台对外访问地址（`VIBE_PUBLIC_BASE_URL`，无末尾斜杠），例如 `https://vibe.example.edu.cn` 或内网 `http://vibe.edu.cn`。请以管理员告知的地址为准。
- **Discovery**：`{issuer}/.well-known/openid-configuration` —— **请从 discovery 自动读取端点，不要在代码中硬编码路径**。

以下端点均为相对于 issuer 的路径（OIDC 库会自动拼接）：

| 端点 | 路径 | 用途 |
|---|---|---|
| Authorization | `/oauth2/authorize` | 浏览器跳转发起授权（授权码 + PKCE） |
| Token | `/oauth2/token` | 授权码换令牌 / 刷新令牌 |
| UserInfo | `/oauth2/userinfo` | 用访问令牌读取用户信息 |
| JWKS | `/oauth2/keys` | 获取 RS256 公钥验签 ID Token |
| Introspect | `/oauth2/introspect` | 内省访问令牌 / 刷新令牌 |
| Revoke | `/oauth2/revoke` | 撤销令牌 |
| Logout | `/oauth2/logout` | 结束该应用侧的 OIDC 会话 |

客户端认证推荐 **HTTP Basic**（`Authorization: Basic base64(client_id:client_secret)`），也支持表单字段 `client_id` / `client_secret`。

### Scopes 与 claims

| scope | 返回的 claims（`id_token` 与 `/oauth2/userinfo`） |
|---|---|
| `openid`（必需） | `sub`：平台用户唯一 ID（UUID，永不变，**应用应以 `sub` 作为本地用户唯一键**） |
| `profile` | `name`（显示名）、`preferred_username`（登录账号） |
| `email` | `email`、`email_verified` |
| `phone` | `phone_number`、`phone_number_verified` |
| `department` | `dept_id`、`dept_name`、`identity_type`（`staff` / `undergrad` / `postgrad`）、`title`、`employee_no`、`student_no`、`education_level`、`grade`、`major`、`class_name`（按用户类型与已填字段出现） |
| `offline_access` | 不产生 claims；申请后令牌端点才会返回 `refresh_token` |

- 未申请的 scope 不会返回对应 claims；`sub` 始终返回。
- 平台默认将资料 claims 同时写入 `id_token` 与 userinfo 响应，便于减少一次网络请求；如需实时性可调用 userinfo。
- 学生主归属 `dept_id` 指向所在**学院**，学籍细粒度（年级 / 专业 / 班级 / 层次）通过 `department` scope 获取。

## 3. 授权流程（授权码 + PKCE，必须 S256）

1. **在平台登记应用**：负责人在「我的应用」新建 SSO 应用，提交时填写登录回调地址与可选登出回调地址；审核通过后得到 `client_id`（形如 `va_xxxxxxxxxx`）与一次性显示的 `client_secret`。
2. **应用生成参数**：`state`（防 CSRF）、`nonce`（写入 ID Token 供校验）、`code_verifier`（43–128 位随机串）、`code_challenge = base64url(SHA256(code_verifier))`。
3. **跳转授权**：浏览器访问 `{issuer}/oauth2/authorize`，参数：`response_type=code`、`client_id`、`redirect_uri`、`scope`、`state`、`nonce`、`code_challenge`、`code_challenge_method=S256`。
4. **平台登录与校验**：未登录时平台会先带用户完成平台登录，再继续授权；平台会校验应用已发布/维护中，以及用户在该应用的可见范围内（全员 / 部门含子部门 / 指定用户）。无权限用户会看到「无权访问该应用」提示页，不会获得授权码。
5. **回调换令牌**：应用校验 `state` 后，用 `code` + `code_verifier` 调用令牌端点：

```bash
curl -X POST {issuer}/oauth2/token \
  -u "$CLIENT_ID:$CLIENT_SECRET" \
  -d grant_type=authorization_code \
  -d code="$CODE" \
  -d redirect_uri="https://app.example.edu.cn/oauth/callback" \
  -d code_verifier="$CODE_VERIFIER"
```

成功响应（示例）：

```json
{
  "access_token": "…不透明令牌…",
  "token_type": "Bearer",
  "expires_in": 1800,
  "refresh_token": "…仅申请 offline_access 时返回…",
  "id_token": "eyJhbGciOiJSUzI1NiIs…",
  "scope": "openid profile email department offline_access"
}
```

6. **校验 ID Token**：用 `{issuer}/oauth2/keys`（或库自动拉取 JWKS）验签 RS256，并检查 `iss`、`aud`（包含你的 `client_id`）、`exp`、`nonce`。成熟库会自动完成这些检查。
7. **建立本地登录态**：以 `sub` 为键创建/绑定本地用户并签发应用自己的会话；`client_secret` 与 `refresh_token` 只保存在应用服务端，绝不能下发到浏览器。

### 刷新、内省与撤销

```bash
# 刷新（refresh_token 每次轮换，旧的立即作废）
curl -X POST {issuer}/oauth2/token -u "$CLIENT_ID:$CLIENT_SECRET" \
  -d grant_type=refresh_token -d refresh_token="$REFRESH_TOKEN"

# 内省访问令牌（或刷新令牌）
curl -X POST {issuer}/oauth2/introspect -u "$CLIENT_ID:$CLIENT_SECRET" -d token="$ACCESS_TOKEN"

# 撤销
curl -X POST {issuer}/oauth2/revoke -u "$CLIENT_ID:$CLIENT_SECRET" -d token="$REFRESH_TOKEN"
```

令牌生命周期与规则：

| 令牌 | 有效期 | 说明 |
|---|---|---|
| 授权码 | 5 分钟 | 一次性使用，重复使用会被拒绝 |
| 访问令牌 | 30 分钟 | 不透明令牌，用于调用 userinfo / introspect |
| ID Token | 1 小时 | RS256 JWT |
| Refresh Token | 30 天 | 每次刷新轮换；若重复使用已轮换的旧值，平台判定泄漏并撤销**整族**刷新令牌 |

- 用户被禁用后，平台会撤销其令牌，刷新返回 `invalid_grant`；应用被下线 / 过期 / 归档后授权与刷新同样被拒绝。
- 登出端点 `{issuer}/oauth2/logout` 会撤销该用户在该应用名下的令牌。当前版本尚未实现平台与各应用之间的联动单点登出，用户回平台左侧栏底部退出可结束平台会话。

## 4. 代码示例（Go，go-oidc）

```go
provider, err := oidc.NewProvider(ctx, issuer) // issuer 来自配置，如 https://vibe.example.edu.cn

// 生成 PKCE、state、nonce 后保存到服务端会话（省略生成细节）
verifier := oauth2.GenerateVerifier()
authURL := oauth2.Config{
	ClientID:     clientID,
	ClientSecret: clientSecret,
	Endpoint:     provider.Endpoint(),
	RedirectURL:  "https://app.example.edu.cn/oauth/callback",
	Scopes:       []string{"openid", "profile", "email", "department", "offline_access"},
}.AuthCodeURL(state,
	oauth2.S256ChallengeOption(verifier),
	oidc.Nonce(nonce),
)

// 回调中换令牌（服务端）
tok, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
rawIDToken, ok := tok.Extra("id_token").(string)
idToken, err := provider.Verifier(&oidc.Config{ClientID: clientID}).Verify(ctx, rawIDToken)
// 额外校验 nonce 与 state 后再信任 claims
claim := struct {
	Name          string `json:"name"`
	PreferredUser string `json:"preferred_username"`
	DeptID        string `json:"dept_id"`
	DeptName      string `json:"dept_name"`
	IdentityType  string `json:"identity_type"`
	Email         string `json:"email"`
}{}
_ = idToken.Claims(&claim)
userKey := idToken.Subject // 以 sub 作为本地用户唯一键
```

其他语言（Node `openid-client`、Python `authlib`、Java Spring Security OIDC 等）均按同样流程：读取 discovery → 生成 PKCE → 授权 → 服务端换令牌 → 库验签 ID Token → 以 `sub` 绑定本地用户。

## 5. 回调地址、可见性与状态规则

- **回调地址白名单**：`redirect_uri` 必须与登记值**完全一致**（协议、域名、端口、路径、末尾斜杠）；未登记会被拒绝。修改回调在「我的应用 → 管理 → 凭证与回调」保存，立即生效并写入审计。
- **登录/登出回调**：登出回调（`post_logout_redirect_uris`）同样必须提前登记，未登记不会跳转。
- **可见范围**：仅授权范围内的用户能完成授权并拿到授权码；管理员在「应用管理 → 可见范围」按全员 / 部门（含子部门）/ 指定用户配置（并集）。
- **应用状态**：只有「已发布」与「维护中」的应用可以使用统一登录；下线、归档、仅登记过期应用会拒绝授权/刷新。

## 6. 排障对照

| 现象 | 原因与处理 |
|---|---|
| 授权端点 400 `redirect_uri missing` 或类似错误 | 回调地址未登记或与登记值不完全一致（多余斜杠、端口不同、http/https 不同） |
| 跳平台提示「无权访问该应用」 | 当前用户不在可见范围；让管理员在「应用管理 → 可见范围」补充授权 |
| 提示应用未发布 / 统一登录不可用 | 应用已下线、归档或仅登记已过期；联系管理员恢复上线或升级 SSO |
| 令牌端点 401 `invalid_client` | `client_id` / `client_secret` 错误，或管理员重置了密钥；更新配置后重试 |
| 令牌端点 400 `invalid_grant` | 授权码过期/已使用、`code_verifier` 不匹配、`redirect_uri` 不一致，或刷新令牌无效/被轮换/被判定泄漏撤销 |
| userinfo 401/403 | 访问令牌过期或已撤销，或用户已被禁用 |
| ID Token 验签失败 | 未取到最新 JWKS，或未正确校验 `iss` / `aud` / `nonce` |
| 登录后不断循环跳登录页 | `state` / `nonce` 未在服务端会话中保持；或应用 Cookie/SameSite 导致会话丢失 |

## 7. 上线自检清单

- [ ] 使用 discovery 自动获取端点，issuer 来自配置
- [ ] 授权请求携带 `state`、`nonce`、PKCE（S256）
- [ ] 回调地址与登记值完全一致，且仅接受平台发起的回调
- [ ] 服务端校验 ID Token 签名、`iss`、`aud`、`exp`、`nonce`
- [ ] 以 `sub` 作为本地用户唯一键，不依赖用户名或邮箱做主键
- [ ] 只申请所需的最小 scope（通常 `openid profile email department`）
- [ ] `client_secret`、`refresh_token` 仅保存在服务端，日志不打印
- [ ] 保存每次刷新返回的新 `refresh_token`；捕获 `invalid_grant` 并重新登录
- [ ] 用户禁用后，应用侧下一次刷新/校验能及时失效
- [ ] 登出时调用撤销或 `logout` 端点，而不是只清本地 Cookie

## 8. 平台开放 API 与机器可读文档

平台所有界面能力都对应 `/api/v1` 下的 JSON 接口，便于运维脚本与未来大模型 / Agent 调用。

- **接口规范**：`GET /api/v1/openapi.yaml` 返回 OpenAPI 3.1 文档（需登录）；`docs/manual/*.md` 与 `api/openapi.yaml` 随二进制离线发布，不依赖公网。
- **本手册 API**：`GET /api/v1/manuals` 返回当前账号可读的手册元数据列表；`GET /api/v1/manuals/{slug}` 返回正文；`GET /api/v1/manuals/{slug}?format=markdown` 返回原始 Markdown（适合 Agent 直接阅读）。权限按角色自动过滤（例如审计员拿不到管理员手册）。
- **统一响应格式**：成功 `{"data": ...}`；失败 `{"error": {"code", "message", "traceId"}}`，同名 `traceId` 也在响应头 `X-Request-Id` 中，可用于与服务端日志关联。
- **分页**：`page`（从 1 开始）与 `pageSize`（最大 100）。
- **认证方式**：当前为浏览器会话 Cookie `va_session`（HttpOnly）+ CSRF 双提交。调用写接口（POST / PUT / PATCH / DELETE）必须携带请求头 `X-CSRF-Token`，其值等于 Cookie `va_csrf` 的值。自动化脚本需要先 `GET /api/v1/public/site` 获取 CSRF Cookie，再登录并保存 Cookie：

```bash
curl -c cookies.txt http://vibe.example.edu.cn/api/v1/public/site
curl -b cookies.txt -c cookies.txt \
  -H "Content-Type: application/json" \
  -H "X-CSRF-Token: $(awk '$6=="va_csrf"{print $7}' cookies.txt)" \
  -d '{"username":"admin","password":"…"}' \
  http://vibe.example.edu.cn/api/v1/auth/login
```

- **服务端安全原则**：
  - 不要在前端或客户端代码中存放管理员密码、`client_secret`、Cookie 文件；
  - 自动化任务使用专用的最小权限账号并妥善保管凭据，当前尚未提供个人访问令牌 / 服务账号，请勿将管理员会话 Cookie 写入脚本仓库；
  - 写接口都会做角色校验与 CSRF 校验，并写入审计日志；生产环境通过 HTTPS 部署时 Cookie 会自动带 `Secure` 标志；
  - 附件上传限制为 PDF / JPG / PNG；不要尝试向平台写入未经验证的外部内容。

## 9. 相关文档

- 页面内手册：本指南为本手册「应用接入与开发指引」；管理员可读 [平台管理员手册](/help/admin-guide)，审计员可读 [审计员手册](/help/auditor-guide)。
- 仓库文档：`docs/oidc-integration.zh-CN.md`（OIDC 接入规范 v1）、`api/openapi.yaml`。
