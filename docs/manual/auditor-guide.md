# 审计员手册（只读）

> 适用对象：拥有「审计员（`auditor`）」角色的监督人员。
> 审计员用于查看与检查，不参与业务变更；所有审核、状态调整、授权与设置修改按钮对审计员不可见，服务端接口也会拒绝。

## 1. 能看什么、不能做什么

| 区域 | 审计员可见 | 说明 |
|---|---|---|
| 工作台（看板、我的应用） | 可见 | 看板会展示全部已发布 / 维护中应用（审计员不按可见范围过滤） |
| 申请审核（列表与详情） | 只读 | 可查看申请快照、变更对比与凭据附件；无「通过 / 驳回」按钮 |
| 应用管理 | 只读 | 可查看应用、状态、有效期与可见范围；无状态按钮与保存授权按钮 |
| 用户管理 / 组织与班级 | 只读 | 可查看列表与组织树；无新建、重置密码、编辑、停用、删除按钮 |
| 系统设置 | 不可见 | 仅平台管理员可见 |
| 审计日志 | 可见 | 可按动作和对象类型筛选 |

## 2. 审计日志字段

- **时间**：服务器记录的写入时间（本地时区显示）。
- **操作人**：用户 ID 前缀；系统任务显示「系统」，未登录操作显示「匿名」。
- **动作**：机器可读的动作代码与中文说明，例如 `app.review_approve`（审核通过）。
- **对象**：对象类型（`application` / `user` / `department` / `class_group` / `settings` / `session` 等）与对象 ID。
- **详情**：变更的关键参数 JSON（如审核决定意见、状态值、授权项、导入统计）。
- **IP / Trace**：来源 IP 与请求 trace_id，用于与服务日志关联排查。

审计日志只追加、不可修改；应用、用户、审计记录不提供物理删除入口。

## 3. 常用审计动作速查

| 类别 | 动作 |
|---|---|
| 登录与会话 | `login.succeeded`、`login.failed`、`logout` |
| 应用申请与审核 | `app.submitted`、`app.review_approve`、`app.review_reject` |
| 应用状态与配置 | `app.status_changed`、`app.grants_updated`、`app.listed_expired`、`app.credentials_reset`、`app.callbacks_updated` |
| 附件与设置 | `app.attachment_uploaded`、`settings.updated`、`settings.template_updated` |
| 用户 | `user.created`、`user.updated`、`user.status_changed`、`user.roles_updated`、`user.password_reset`、`users.imported` |
| 组织与班级 | `department.created`、`department.updated`、`department.deleted`、`class_group.created`、`class_group.updated`、`class_group.deleted` |
| OIDC 密钥 | `oidc.signing_key_rotated`、`oidc.signing_keys_pruned` |
| OIDC 授权行为 | `oidc.authorize`、`oidc.authorize_denied`（应用授权与拒绝记录） |

## 4. 日常检查建议

1. **人员离校 / 离职**：筛选 `user.status_changed`，确认是否及时禁用；结合 `login.succeeded` 检查异常时间登录。
2. **权限边界**：关注 `user.roles_updated` 与 `app.grants_updated`，确认管理员与可见范围调整有依据。
3. **敏感应用**：关注 `app.submitted` 中敏感数据应用是否改为 SSO；关注仅登记应用到期（`app.listed_expired`）与续期审核记录。
4. **系统设置与密钥**：`settings.updated`、`settings.template_updated`、`oidc.signing_key_rotated` 是否在计划内。
5. **异常访问**：`login.failed` 短时间集中出现、或 `oidc.authorize_denied` 激增时，与管理员确认是否存在越权尝试。

## 5. 限制说明

- 当前审计查询为页面筛选，**不提供一键导出**；如需留档，可复制页面内容或由管理员通过接口获取（`GET /api/v1/audit-logs`）。
- 审计员不能修改任何配置；如发现需要处理的问题，请联系平台管理员操作并保留对应审计记录。
- 凭据附件为申请人上传的线下会签扫描件，审计员可查看或下载，请遵守学校保密要求。
