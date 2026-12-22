# VibeAtrium OIDC 接入规范（子系统接入 v1）

| 项目 | 说明 |
|---|---|
| 版本 | v1.0（随 M1 实现） |
| 适用对象 | 接入 VibeAtrium 统一登录（`auth_mode=sso`）的自建应用开发者 |
| 协议 | OAuth 2.0 授权码流程 + PKCE（S256）、OpenID Connect 1.0 |

VibeAtrium 内置薄 IdP（基于 `zitadel/oidc`）。每个 SSO 应用在审核通过后会获得一套 `client_id` / `client_secret`，应用通过标准 OIDC 接入即可获得用户的统一身份，无需再维护独立账号密码。

---

## 1. 端点

`issuer` 为平台对外访问地址（`VIBE_PUBLIC_BASE_URL`，不带末尾斜杠）。以 `https://vibe.example.edu.cn` 为例：

| 端点 | 地址 |
|---|---|
| Discovery | `https://vibe.example.edu.cn/.well-known/openid-configuration` |
| 授权端点 | `https://vibe.example.edu.cn/oauth2/authorize` |
| 令牌端点 | `https://vibe.example.edu.cn/oauth2/token` |
| 用户信息 | `https://vibe.example.edu.cn/oauth2/userinfo` |
| 签名公钥（JWKS） | `https://vibe.example.edu.cn/oauth2/keys` |
| 令牌撤销 | `https://vibe.example.edu.cn/oauth2/revoke` |
| 令牌内省 | `https://vibe.example.edu.cn/oauth2/introspect` |
| 登出端点 | `https://vibe.example.edu.cn/oauth2/logout` |

推荐应用直接读取 Discovery 文档获取各端点，不要硬编码。平台内网可能使用 `http://` 地址，这属正常情况（`issuer` 以 `VIBE_PUBLIC_BASE_URL` 为准）。

## 2. 在平台注册应用

1. 负责人在「我的应用」新建应用，接入方式选择 **SSO 接入（OIDC）**，填写入口 URL。
2. 提交申请时填写 **登录回调地址**（如 `https://app.example.edu.cn/oauth/callback`）及可选登出回调地址。
3. 平台管理员审核通过后，应用获得 `client_id`（形如 `va_xxxxxxxxxx`）与 `client_secret`（**明文只显示一次**，请立即保存到应用的配置中；丢失可在「应用管理 → 凭证」重置，重置后旧凭证立即失效）。
4. 后续可修改回调地址白名单（需负责人或管理员操作）；任何变更都会写审计日志。
5. 只有审核状态为 `已发布`（或 `维护中`）的应用才能使用统一登录；应用下线、归档、仅登记过期后，SSO 端点会直接拒绝该客户端。

## 3. 授权流程（授权码 + PKCE）

### 3.1 生成 PKCE 参数并跳转授权

```text
code_verifier  = 43~128 位随机字符串（如 32 字节随机数的 base64url）
code_challenge = base64url( SHA256(code_verifier) )      // 必须使用 S256
state          = 随机字符串（应用侧防 CSRF，原样返回）
nonce          = 随机字符串（会写入 id_token，应用侧须校验）
```

将浏览器重定向到（参数已做 URL 编码）：

```text
GET {issuer}/oauth2/authorize
  ?response_type=code
  &client_id=va_xxxxxxxxxx
  &redirect_uri=https://app.example.edu.cn/oauth/callback
  &scope=openid profile email department
  &state=...
  &nonce=...
  &code_challenge=...
  &code_challenge_method=S256
```

### 3.2 平台登录

- 未登录平台时，平台会先把用户带到自己的登录页，登录成功后自动回到授权流程，用户无需在应用里再次输入密码。
- 平台在放行前会校验：应用是否已发布/维护中、登录用户是否在该应用的可见范围内（全员 / 部门含子部门 / 指定用户）。无权限的用户会看到「无权访问该应用」的提示页，不会拿到授权码。
- 用户在平台被禁用后，授权、刷新令牌都会失败，已签发的令牌也会被撤销。

### 3.3 用授权码换令牌

```bash
curl -X POST {issuer}/oauth2/token \
  -u "$CLIENT_ID:$CLIENT_SECRET" \
  -d grant_type=authorization_code \
  -d code="$CODE" \
  -d redirect_uri="https://app.example.edu.cn/oauth/callback" \
  -d code_verifier="$CODE_VERIFIER"
```

客户端认证支持 HTTP Basic（推荐）或表单 `client_id` + `client_secret`。成功响应示例：

```json
{
  "access_token": "…不透明令牌…",
  "token_type": "Bearer",
  "expires_in": 1800,
  "refresh_token": "…仅在申请了 offline_access 时返回…",
  "id_token": "eyJhbGciOiJSUzI1NiIs…",
  "scope": "openid profile email department offline_access"
}
```

- 授权码有效期 5 分钟，**一次性使用**，重复使用会被拒绝。
- `code_verifier` 必须与生成 `code_challenge` 时一致。
- `redirect_uri` 必须与注册的回调地址完全一致。

### 3.4 校验 ID Token

用 JWKS（`{issuer}/oauth2/keys`，RS256）验证 `id_token` 签名，并检查：`iss` 等于平台 issuer、`aud` 包含你的 `client_id`、`nonce` 等于你发出的值、`exp` 未过期。常用库（按语言选用 `go-oidc`、`openid-client`、`authlib` 等）会自动完成。

平台签发的 `id_token` 还包含 `azp`、`at_hash`、`c_hash`、`auth_time`、`amr`。

### 3.5 读取用户信息

两种方式任选：

- 直接读取 `id_token` 中你申请的 scope 对应 claims（平台默认把 profile/email/phone/department 的 claims 写入 `id_token`，便于接入方免去额外的 userinfo 请求）；
- 或携带访问令牌调用用户信息端点（推荐用于需要按当前状态实时查询的场景）：

```bash
curl {issuer}/oauth2/userinfo -H "Authorization: Bearer $ACCESS_TOKEN"
```

## 4. Scopes 与 Claims

| scope | 返回的 claims（userinfo 与 id_token） |
|---|---|
| `openid`（必需） | `sub`：平台用户 ID（UUID，永不变，**应用应以此作为本地用户的唯一键**） |
| `profile` | `name`（显示名）、`preferred_username`（登录账号） |
| `email` | `email`、`email_verified` |
| `phone` | `phone_number`、`phone_number_verified` |
| `department` | `dept_id`（所属学院/部门 ID）、`dept_name`、`identity_type`（`staff`/`undergrad`/`postgrad`）、`title`（教职工）、`employee_no`、`student_no`、`education_level`、`grade`、`major`、`class_name`（学生） |
| `offline_access` | 不产生 claims；申请后令牌端点才会返回 `refresh_token` |

说明：

- 未申请的 scope 不会返回对应 claims；`sub` 始终返回。
- 学生的主归属为所在学院（`dept_id` 指向学院节点），学籍细粒度信息通过 `department` scope 的 claims 获取。
- 用户档案变更后，新签发的 `id_token` / userinfo 立即反映新值；应用可定期用 refresh 或重新授权刷新资料。

## 5. 令牌生命周期与续期

| 令牌 | 有效期 | 说明 |
|---|---|---|
| 授权码 | 5 分钟 | 一次性 |
| 访问令牌 | 30 分钟 | 不透明令牌，仅用于调用 `/oauth2/userinfo`、`/oauth2/introspect` 等平台端点；可通过内省了解是否仍有效 |
| ID Token | 1 小时 | JWT（RS256） |
| 刷新令牌 | 30 天 | 每次刷新会**轮换**并返回新的 `refresh_token`，旧值立即作废 |

刷新请求：

```bash
curl -X POST {issuer}/oauth2/token \
  -u "$CLIENT_ID:$CLIENT_SECRET" \
  -d grant_type=refresh_token \
  -d refresh_token="$REFRESH_TOKEN"
```

安全约定：

- 若应用重复使用了已经轮换过的旧 `refresh_token`，平台会判定为令牌泄漏，**撤销整个刷新令牌族**；应用必须重新走授权流程。
- 用户被禁用、应用被下线后，刷新会返回 `invalid_grant`。
- 应用应把 `refresh_token` 存放在服务端，不要暴露给浏览器。

## 6. 内省与撤销

```bash
# 内省访问令牌
curl -X POST {issuer}/oauth2/introspect -u "$CLIENT_ID:$CLIENT_SECRET" -d token="$ACCESS_TOKEN"
# 返回至少包含 active、sub、client_id、scope、exp

# 撤销刷新令牌（同时使该族失效）；也可传访问令牌
curl -X POST {issuer}/oauth2/revoke -u "$CLIENT_ID:$CLIENT_SECRET" -d token="$REFRESH_TOKEN"
```

## 7. 登出

- M1 提供标准 `end_session_endpoint`：`{issuer}/oauth2/logout`（可带 `id_token_hint` 与已登记的 `post_logout_redirect_uri`）。调用后，平台会撤销**该用户在该应用**签发的访问令牌与刷新令牌。
- **M1 尚未实现平台会话与其他应用的联动单点登出**（计划在 M2 提供）：在应用 A 退出不会自动让应用 B 与平台看板的登录态失效；用户可回平台点击右上角「退出」结束平台会话。

## 8. 错误码与排障

| 现象 | 原因与处理 |
|---|---|
| 授权端点返回 400「redirect_uri missing」 | 回调地址未在应用申请的「登录回调地址」中登记，或存在多余斜杠/端口不一致 |
| 跳到平台提示「你没有访问该应用的权限」 | 当前用户的部门/身份不在此应用的可见范围内；请在「应用管理 → 可见范围」调整授权 |
| 提示「应用当前未发布或统一登录已停用」 | 应用处于未发布/下线/过期状态，或凭证被停用 |
| 令牌端点 401 `invalid_client` | `client_id` / `client_secret` 错误，或凭证被重置；重置后需更新应用配置 |
| 令牌端点 400 `invalid_grant` | 授权码过期/已用、`code_verifier` 不匹配、`redirect_uri` 不一致、刷新令牌无效或已被轮换（可能已被判定泄漏而整族撤销） |
| userinfo 401/403 | 访问令牌过期/已撤销，或用户已被禁用 |
| `id_token` 验签失败 | 未使用 `/oauth2/keys` 最新公钥或未校验 `iss`/`aud`/`nonce` |

## 9. 接入自检清单

- [ ] 使用 Discovery 获取端点；`client_id` / `client_secret` 只在服务端保存
- [ ] 授权请求带 `state`、`nonce`、PKCE（S256）
- [ ] 回调地址与平台登记完全一致，且只接受平台回调到白名单地址
- [ ] 校验 `id_token` 签名、`iss`、`aud`、`exp`、`nonce`
- [ ] 以 `sub` 作为本地用户唯一键；首次登录时按需创建/绑定本地账号
- [ ] 按最小需要申请 scope（通常 `openid profile email department`）
- [ ] 正确保存轮换后的 `refresh_token`；捕获 `invalid_grant` 并引导用户重新登录
- [ ] 登出时调用 `revoke` 或 `end_session`，不要仅删除本地 Cookie

## 10. 示例（Go 校验 ID Token，使用 go-oidc）

```go
provider, err := oidc.NewProvider(ctx, "https://vibe.example.edu.cn")
verifier := provider.Verifier(&oidc.Config{ClientID: clientID})
tok, err := verifier.Verify(ctx, rawIDToken) // 校验签名、iss、aud、exp
claim := struct {
    Name          string `json:"name"`
    PreferredUser string `json:"preferred_username"`
    DeptID        string `json:"dept_id"`
    DeptName      string `json:"dept_name"`
    IdentityType  string `json:"identity_type"`
}{}
_ = tok.Claims(&claim)
```

> 其他语言按同样步骤：用任意 JWT/JWK 库按 `issuer + /.well-known/openid-configuration` 取 JWKS，校验 RS256 签名与 `iss`/`aud`/`exp`/`nonce`，再从 claims 中读取 `sub` 与所需属性。

---

变更记录

- v1.0（2026-12-23）：随 M1 S2 首次发布；授权码 + PKCE、refresh 轮换与复用检测、userinfo、内省、撤销、end_session、JWKS。
