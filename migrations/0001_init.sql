-- VibeAtrium M1 initial schema

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE departments (
    dept_id    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_id  uuid REFERENCES departments(dept_id),
    name       text NOT NULL,
    code       text UNIQUE,
    sort       int  NOT NULL DEFAULT 0,
    status     text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_departments_parent ON departments(parent_id);

CREATE TABLE class_groups (
    class_id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    college_dept_id  uuid NOT NULL REFERENCES departments(dept_id),
    major            text NOT NULL,
    grade            text NOT NULL,
    name             text NOT NULL,
    education_level  text NOT NULL DEFAULT 'undergrad',
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (college_dept_id, major, grade, name, education_level)
);

CREATE TABLE users (
    user_id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    username          text NOT NULL UNIQUE,
    password_hash     text,
    identity_type     text NOT NULL DEFAULT 'staff' CHECK (identity_type IN ('staff','undergrad','postgrad')),
    display_name      text NOT NULL,
    email             text,
    mobile            text,
    employee_no       text,
    student_no        text,
    dept_id           uuid NOT NULL REFERENCES departments(dept_id),
    title             text,
    education_level   text,
    grade             text,
    major             text,
    class_id          uuid REFERENCES class_groups(class_id),
    custom_attributes jsonb NOT NULL DEFAULT '{}'::jsonb,
    status            text NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled','locked','resigned')),
    failed_login_count int NOT NULL DEFAULT 0,
    locked_until      timestamptz,
    last_login_at     timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX idx_users_email ON users(lower(email)) WHERE email IS NOT NULL;
CREATE UNIQUE INDEX idx_users_employee_no ON users(employee_no) WHERE employee_no IS NOT NULL;
CREATE UNIQUE INDEX idx_users_student_no ON users(student_no) WHERE student_no IS NOT NULL;
CREATE INDEX idx_users_dept ON users(dept_id);
CREATE INDEX idx_users_class ON users(class_id);

CREATE TABLE roles (
    code        text PRIMARY KEY,
    name        text NOT NULL,
    description text NOT NULL DEFAULT ''
);
INSERT INTO roles(code, name, description) VALUES
    ('user', '普通用户', '浏览看板、申请应用、进入被授权应用'),
    ('platform_admin', '平台管理员', '审核、用户与组织管理、系统设置、全部数据'),
    ('auditor', '审计员', '只读查询审计日志与应用/用户信息');

CREATE TABLE user_roles (
    user_id    uuid NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    role_code  text NOT NULL REFERENCES roles(code),
    granted_by uuid,
    granted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role_code)
);

CREATE TABLE sessions (
    session_id   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    ip           text,
    user_agent   text,
    revoked_at   timestamptz
);
CREATE INDEX idx_sessions_user ON sessions(user_id);

CREATE TABLE applications (
    app_id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug              text NOT NULL UNIQUE,
    name              text NOT NULL,
    summary           text NOT NULL DEFAULT '',
    icon              text,
    entry_url         text NOT NULL,
    dept_id           uuid NOT NULL REFERENCES departments(dept_id),
    auth_mode         text NOT NULL DEFAULT 'listed' CHECK (auth_mode IN ('sso','listed')),
    status            text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','pending','rejected','published','maintenance','offline','expired','archived')),
    category          text,
    tags              text[] NOT NULL DEFAULT '{}',
    environment       text NOT NULL DEFAULT 'prod',
    listed_expires_at timestamptz,
    contact           text,
    description       text,
    published_at      timestamptz,
    offline_at        timestamptz,
    archived_at       timestamptz,
    created_by        uuid NOT NULL REFERENCES users(user_id),
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_applications_status ON applications(status);
CREATE INDEX idx_applications_dept ON applications(dept_id);
CREATE INDEX idx_applications_listed_expiry ON applications(listed_expires_at)
    WHERE status = 'published' AND auth_mode = 'listed';

CREATE TABLE app_owners (
    app_id     uuid NOT NULL REFERENCES applications(app_id) ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users(user_id),
    is_primary boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (app_id, user_id)
);

CREATE TABLE app_clients (
    client_id                  text PRIMARY KEY,
    app_id                     uuid NOT NULL UNIQUE REFERENCES applications(app_id) ON DELETE CASCADE,
    secret_hash                text NOT NULL,
    redirect_uris              jsonb NOT NULL DEFAULT '[]'::jsonb,
    post_logout_redirect_uris  jsonb NOT NULL DEFAULT '[]'::jsonb,
    status                     text NOT NULL DEFAULT 'active',
    created_at                 timestamptz NOT NULL DEFAULT now(),
    updated_at                 timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE app_reviews (
    review_id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    app_id                  uuid NOT NULL REFERENCES applications(app_id) ON DELETE CASCADE,
    action_type             text NOT NULL CHECK (action_type IN ('new','renew','change','to_sso')),
    step_no                 int NOT NULL DEFAULT 1,
    total_steps             int NOT NULL DEFAULT 1,
    status                  text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
    submitted_by            uuid NOT NULL REFERENCES users(user_id),
    submitted_at            timestamptz NOT NULL DEFAULT now(),
    snapshot                jsonb NOT NULL DEFAULT '{}'::jsonb,
    reviewer_id             uuid REFERENCES users(user_id),
    decision_comment        text,
    listed_expires_at_after timestamptz,
    template_version        text,
    decided_at              timestamptz,
    created_at              timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_app_reviews_app ON app_reviews(app_id, submitted_at DESC);
CREATE INDEX idx_app_reviews_status ON app_reviews(status);

CREATE TABLE app_attachments (
    attachment_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    app_id        uuid NOT NULL REFERENCES applications(app_id) ON DELETE CASCADE,
    review_id     uuid REFERENCES app_reviews(review_id) ON DELETE SET NULL,
    file_name     text NOT NULL,
    mime          text NOT NULL,
    size_bytes    bigint NOT NULL,
    sha256        text NOT NULL,
    storage_key   text NOT NULL,
    uploaded_by   uuid NOT NULL REFERENCES users(user_id),
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_app_attachments_app ON app_attachments(app_id);
CREATE INDEX idx_app_attachments_review ON app_attachments(review_id);

CREATE TABLE app_grants (
    grant_id     uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    app_id       uuid NOT NULL REFERENCES applications(app_id) ON DELETE CASCADE,
    subject_type text NOT NULL CHECK (subject_type IN ('all','department','user')),
    subject_id   uuid,
    created_by   uuid,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CHECK ((subject_type = 'all' AND subject_id IS NULL) OR (subject_type <> 'all' AND subject_id IS NOT NULL))
);
CREATE UNIQUE INDEX idx_app_grants_unique ON app_grants(app_id, subject_type, COALESCE(subject_id, '00000000-0000-0000-0000-000000000000'::uuid));

CREATE TABLE audit_logs (
    log_id      bigserial PRIMARY KEY,
    ts          timestamptz NOT NULL DEFAULT now(),
    actor_type  text NOT NULL DEFAULT 'user',
    actor_id    text,
    action      text NOT NULL,
    target_type text,
    target_id   text,
    detail      jsonb NOT NULL DEFAULT '{}'::jsonb,
    ip          text,
    trace_id    text
);
CREATE INDEX idx_audit_logs_ts ON audit_logs(ts DESC);
CREATE INDEX idx_audit_logs_target ON audit_logs(target_type, target_id);
CREATE INDEX idx_audit_logs_action ON audit_logs(action);

CREATE TABLE usage_events (
    event_id bigserial PRIMARY KEY,
    app_id   uuid NOT NULL,
    user_id  uuid NOT NULL,
    dept_id  uuid,
    ts       timestamptz NOT NULL DEFAULT now(),
    result   text NOT NULL,
    source   text NOT NULL DEFAULT 'portal'
);
CREATE INDEX idx_usage_events_app ON usage_events(app_id, ts);
CREATE INDEX idx_usage_events_user ON usage_events(user_id, ts);

CREATE TABLE system_settings (
    key        text PRIMARY KEY,
    value      jsonb NOT NULL,
    updated_by uuid,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE outbox_events (
    id           bigserial PRIMARY KEY,
    event_type   text NOT NULL,
    payload      jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at   timestamptz NOT NULL DEFAULT now(),
    processed_at timestamptz
);
