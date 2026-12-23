#!/usr/bin/env python3
"""M1 end-to-end smoke test for VibeAtrium.

Covers the core M1 flows against a running server (default http://localhost:8080):
  identity/org/import (CSV + XLSX) -> application apply/review -> listed expiry -> board/visibility
  -> launch -> attachments (+file cleanup) -> change flow -> renew -> to_sso -> user disable
  -> OIDC signing key rotation -> audit trail.

Usage:
  python scripts/e2e/m1_smoke.py            # BASE_URL defaults to http://localhost:8080
  BASE_URL=http://localhost:12121 python scripts/e2e/m1_smoke.py
  STORAGE_DIR=E:/workplace/VibeAtrium/.data/storage python scripts/e2e/m1_smoke.py   # optional: verify file cleanup

Requires only the Python standard library. Admin password defaults to Admin@12345 (BOOTSTRAP_PASSWORD overrides).
"""
import http.cookiejar
import io
import json
import os
import secrets
import sys
import urllib.error
import urllib.parse
import urllib.request
import uuid
import zipfile

BASE = os.environ.get("BASE_URL", "http://localhost:8080").rstrip("/")
ADMIN_USER = os.environ.get("BOOTSTRAP_USER", "admin")
ADMIN_PASS = os.environ.get("BOOTSTRAP_PASSWORD", "Admin@12345")
STORAGE_DIR = os.environ.get("STORAGE_DIR", "")

results = []


def check(name, cond, extra=""):
    ok = bool(cond)
    results.append((name, ok, extra))
    print(("PASS " if ok else "FAIL ") + name + ((" :: " + str(extra)[:220]) if (extra and not ok) else ""))


class Client:
    def __init__(self):
        self.cj = http.cookiejar.CookieJar()
        self.opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(self.cj))
        self.request("GET", "/api/v1/public/site")

    def csrf(self):
        for c in self.cj:
            if c.name == "va_csrf":
                return c.value
        return ""

    def request(self, method, path, body=None, headers=None, raw=False):
        h = {"X-CSRF-Token": self.csrf()}
        data = None
        if body is not None:
            if isinstance(body, (bytes, bytearray)):
                data = bytes(body)
            else:
                data = json.dumps(body).encode()
                h["Content-Type"] = "application/json"
        if headers:
            h.update(headers)
        url = path if path.startswith("http") else BASE + path
        req = urllib.request.Request(url, data=data, method=method, headers=h)
        try:
            resp = self.opener.open(req)
            b = resp.read()
            if raw:
                return resp.status, b
            return resp.status, json.loads(b or b"{}")
        except urllib.error.HTTPError as e:
            b = e.read()
            if raw:
                return e.code, b
            try:
                return e.code, json.loads(b)
            except Exception:
                return e.code, {"raw": b[:200].decode("utf-8", "replace")}

    def get(self, path):
        return self.request("GET", path)

    def post(self, path, body=None):
        return self.request("POST", path, body)

    def put(self, path, body=None):
        return self.request("PUT", path, body)

    def delete(self, path):
        return self.request("DELETE", path)

    def upload(self, path, filename, content, content_type="application/octet-stream", fields=None):
        boundary = "----va" + uuid.uuid4().hex
        chunks = []
        for k, v in (fields or {}).items():
            chunks.append(f"--{boundary}\r\nContent-Disposition: form-data; name=\"{k}\"\r\n\r\n{v}\r\n".encode())
        chunks.append(
            f"--{boundary}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"{filename}\"\r\n"
            f"Content-Type: {content_type}\r\n\r\n".encode()
        )
        chunks.append(content if isinstance(content, bytes) else content.encode())
        chunks.append(f"\r\n--{boundary}--\r\n".encode())
        return self.request("POST", path, body=b"".join(chunks), headers={
            "Content-Type": f"multipart/form-data; boundary={boundary}",
        })

    def login(self, username, password):
        return self.post("/api/v1/auth/login", {"username": username, "password": password})


def data(resp):
    return resp[1].get("data", {})


def err(resp):
    return resp[1].get("error", {})


# ---------- XLSX builder (inline strings only, good enough for import tests) ----------

def xml_escape(s):
    return (str(s).replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")
            .replace('"', "&quot;").replace("'", "&apos;"))


def col_letter(idx):
    s = ""
    idx += 1
    while idx:
        idx, r = divmod(idx - 1, 26)
        s = chr(65 + r) + s
    return s


def build_xlsx(rows):
    sheet_rows = []
    for ri, row in enumerate(rows, 1):
        cells = []
        for ci, v in enumerate(row):
            if v is None or v == "":
                continue
            if isinstance(v, (int, float)):
                cells.append(f'<c r="{col_letter(ci)}{ri}"><v>{v}</v></c>')
            else:
                cells.append(f'<c r="{col_letter(ci)}{ri}" t="inlineStr"><is><t>{xml_escape(v)}</t></is></c>')
        sheet_rows.append(f'<row r="{ri}">' + "".join(cells) + "</row>")
    sheet = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
             '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>'
             + "".join(sheet_rows) + "</sheetData></worksheet>")
    content_types = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                     '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
                     '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
                     '<Default Extension="xml" ContentType="application/xml"/>'
                     '<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>'
                     '<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>'
                     "</Types>")
    root_rels = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                 '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
                 '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>'
                 "</Relationships>")
    workbook = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                '<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" '
                'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">'
                '<sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>')
    wb_rels = ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
               '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
               '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>'
               "</Relationships>")
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr("[Content_Types].xml", content_types)
        z.writestr("_rels/.rels", root_rels)
        z.writestr("xl/workbook.xml", workbook)
        z.writestr("xl/_rels/workbook.xml.rels", wb_rels)
        z.writestr("xl/worksheets/sheet1.xml", sheet)
    return buf.getvalue()


# ============================ setup ============================

admin = Client()
st, r = admin.login(ADMIN_USER, ADMIN_PASS)
check("admin login", st == 200, (st, r))
if st != 200:
    raise SystemExit(1)

st, r = admin.get("/api/v1/departments")
depts = {d["name"]: d["id"] for d in r["data"]["items"]}
for name, code, sort in (("计算机学院", "cs", 1), ("数学学院", "math", 2)):
    if name not in depts:
        st, r = admin.post("/api/v1/departments", {"name": name, "code": code, "sort": sort})
        assert st == 201, (st, r)
        depts[name] = r["data"]["id"]
cs, math = depts["计算机学院"], depts["数学学院"]

tag = secrets.token_hex(3)
pwd = "Passw0rd!x"


def ensure_user(username, dept, typ="staff", display=None):
    st, r = admin.get(f"/api/v1/users?q={urllib.parse.quote(username)}")
    for u in r["data"]["items"]:
        if u["username"] == username:
            return u["id"]
    st, r = admin.post("/api/v1/users", {
        "username": username, "password": pwd, "displayName": display or username,
        "identityType": typ, "deptId": dept, "roles": ["user"],
    })
    assert st == 201, (st, r)
    return r["data"]["id"]


cs_user = "cs_" + tag
math_user = "math_" + tag
ensure_user(cs_user, cs, display="计算机测试用户")
ensure_user(math_user, math, display="数学测试用户")

# ============================ XLSX import ============================

stu1 = "sxu" + tag + "1"
stu2 = "sxg" + tag + "2"
xlsx = build_xlsx([
    ["username", "display_name", "identity_type", "student_no", "email", "dept", "education_level", "grade", "major", "class_name", "password"],
    [stu1, "张三X", "本科生", f"2024{tag}01", f"{stu1}@example.edu.cn", "计算机学院", "undergrad", "2024", "计算机科学与技术", f"计科{tag}01班", pwd],
    [stu2, "李四X", "研究生", f"2023{tag}02", f"{stu2}@example.edu.cn", "计算机学院", "postgrad", "2023", "软件工程", f"软工{tag}01班", pwd],
])
st, r = admin.upload("/api/v1/users/import", "students.xlsx", xlsx,
                     "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
check("xlsx import accepted", st == 200 and data((st, r)).get("created") == 2, (st, r))
st, r = admin.get(f"/api/v1/users?q={stu1}")
u1 = next((u for u in r["data"]["items"] if u["username"] == stu1), None)
check("xlsx imported undergrad with class", bool(u1) and u1["identityType"] == "undergrad" and u1.get("className") == f"计科{tag}01班", u1)
st, r = admin.get("/api/v1/class-groups")
check("xlsx import auto-created class groups",
      {f"计科{tag}01班", f"软工{tag}01班"} <= {c["name"] for c in r["data"]["items"]})

bad_xlsx = b"not a zip file"
st, r = admin.upload("/api/v1/users/import", "bad.xlsx", bad_xlsx)
check("invalid xlsx rejected", st in (400, 422), (st, r))

csv_content = ("username,display_name,identity_type,employee_no,email,dept,title,password\n"
               f"csv{tag},王老师,教职工,{tag}01,csv{tag}@example.edu.cn,计算机学院,讲师,{pwd}\n")
st, r = admin.upload("/api/v1/users/import", "staff.csv", csv_content, "text/csv")
check("csv import still works", st == 200 and data((st, r)).get("created") == 1, (st, r))


# ============================ app lifecycle: listed ============================

def create_app(slug, name, dept, auth_mode, entry="https://example.edu.cn/demo"):
    st, r = admin.post("/api/v1/apps", {
        "slug": slug, "name": name, "summary": "M1 冒烟测试应用", "entryUrl": entry,
        "deptId": dept, "authMode": auth_mode, "category": "教学", "tags": ["测试"],
    })
    assert st == 201, (st, r)
    return r["data"]["id"]


def submit(app_id, body):
    return admin.post(f"/api/v1/apps/{app_id}/submit", body)


def decide(review_id, decision="approve", comment="同意", **extra):
    body = {"decision": decision, "comment": comment}
    body.update(extra)
    return admin.post(f"/api/v1/admin/reviews/{review_id}/decision", body)


app_listed = create_app("listed-" + tag, "课程展示页", cs, "listed", "https://example.edu.cn/course")
st, r = submit(app_listed, {"actionType": "new", "listedAcknowledged": False})
check("listed submit without ack blocked", st == 422, (st, r.get("error")))
st, r = submit(app_listed, {"actionType": "new", "listedAcknowledged": True})
check("listed submit with ack", st == 200 and data((st, r)).get("actionType") == "new", (st, r))
review_listed = data((st, r))["id"]
st, r = submit(app_listed, {"actionType": "new", "listedAcknowledged": True})
check("duplicate pending submission rejected", st == 409, (st, r.get("error")))
st, r = decide(review_listed)
check("listed approve -> published with 90d expiry", st == 200 and r["data"]["review"]["status"] == "approved"
      and r["data"]["review"].get("listedExpiresAtAfter"), (st, r.get("error")))
st, r = admin.get(f"/api/v1/apps/{app_listed}")
check("listed app status published", st == 200 and data((st, r))["app"]["status"] == "published"
      and data((st, r))["app"].get("listedExpiresAt"), data((st, r))["app"].get("status"))

# ============================ change flow ============================

st, r = admin.get(f"/api/v1/apps/{app_listed}")
before = data((st, r))["app"]
st, r = submit(app_listed, {"actionType": "change", "changes": {}})
check("change with no diff rejected", st == 422, (st, r.get("error")))
st, r = submit(app_listed, {"actionType": "change", "changes": {"entryUrl": "ftp://bad.example"}})
check("change with invalid url rejected", st == 422, (st, r.get("error")))
st, r = submit(app_listed, {"actionType": "change", "changes": {
    "name": "课程展示页（新版）", "entryUrl": "https://example.edu.cn/course-v2",
    "summary": "已更新简介", "tags": ["测试", "新版"]}})
check("change submit ok", st == 200 and data((st, r)).get("actionType") == "change", (st, r))
review_change = data((st, r))["id"]
snap = data((st, r)).get("snapshot") or {}
if isinstance(snap, str):
    snap = json.loads(snap)
diffs = snap.get("diffs", [])
changed_fields = {d["field"] for d in diffs}
check("change snapshot has diffs", {"name", "entryUrl", "summary", "tags"} <= changed_fields, diffs)
st, r = admin.get(f"/api/v1/apps/{app_listed}")
check("app unchanged while change pending", data((st, r))["app"]["name"] == "课程展示页"
      and data((st, r))["app"]["entryUrl"] == "https://example.edu.cn/course", data((st, r))["app"]["name"])
st, r = decide(review_change)
check("change approve ok", st == 200 and r["data"]["review"]["status"] == "approved", (st, r.get("error")))
st, r = admin.get(f"/api/v1/apps/{app_listed}")
after = data((st, r))["app"]
check("app updated after change approval",
      after["name"] == "课程展示页（新版）" and after["entryUrl"] == "https://example.edu.cn/course-v2"
      and after["summary"] == "已更新简介" and after["tags"] == ["测试", "新版"] and after["status"] == "published",
      {k: after.get(k) for k in ("name", "entryUrl", "summary", "tags", "status")})

st, r = admin.get("/api/v1/audit-logs?action=app.review_approve&pageSize=5")
check("audit records change approval", st == 200 and any(a.get("targetId") == app_listed for a in data((st, r))["items"]))

# another user cannot submit change; non-published app cannot change
other = Client()
st, r = other.login(cs_user, pwd)
assert st == 200, (st, r)
st, r = other.post(f"/api/v1/apps/{app_listed}/submit", {"actionType": "change", "changes": {"name": "越权修改"}})
check("non-owner change forbidden", st == 403, (st, r.get("error")))

# renew listed app
st, r = submit(app_listed, {"actionType": "renew"})
check("renew submit ok", st == 200, (st, r.get("error")))
st, r = decide(data((st, r))["id"])
check("renew approve ok", st == 200, (st, r.get("error")))

# to_sso on another listed app
app_tosso = create_app("tosso-" + tag, "待升级工具", cs, "listed")
st, r = submit(app_tosso, {"actionType": "new", "listedAcknowledged": True})
st, r = decide(data((st, r))["id"])
st, r = submit(app_tosso, {"actionType": "to_sso", "redirectUris": ["https://example.edu.cn/tosso/cb"]})
check("to_sso submit ok", st == 200, (st, r.get("error")))
st, r = decide(data((st, r))["id"])
check("to_sso approve issues client credentials", st == 200 and r["data"].get("clientId") and r["data"].get("clientSecret"), (st, r.get("error")))
st, r = admin.get(f"/api/v1/apps/{app_tosso}")
check("app switched to sso without expiry", data((st, r))["app"]["authMode"] == "sso" and not data((st, r))["app"].get("listedExpiresAt"), data((st, r))["app"].get("authMode"))

# ============================ board, visibility, launch ============================

st, r = admin.get("/api/v1/portal/apps")
check("board lists new app under listed", st == 200 and any(a["id"] == app_listed for a in data((st, r))["listed"]), st)
check("board lists sso app under sso", any(a["id"] == app_tosso for a in data((st, r))["sso"]))

app_math = create_app("mathonly-" + tag, "数学建模工具", math, "sso")
st, r = submit(app_math, {"actionType": "new", "redirectUris": ["https://example.edu.cn/math/cb"]})
st, r = decide(data((st, r))["id"])
st, r = admin.put(f"/api/v1/admin/apps/{app_math}/grants", {"grants": [{"subjectType": "department", "subjectId": math}]})
check("grants set to math dept", st == 200 and any(g["subjectId"] == math for g in data((st, r))["items"]), (st, r))

cs_client = Client()
st, r = cs_client.login(cs_user, pwd)
assert st == 200
st, r = cs_client.get("/api/v1/portal/apps")
visible = {a["id"] for a in data((st, r))["sso"] + data((st, r))["listed"]}
check("cs user cannot see math-only app", app_math not in visible, list(visible))
st, r = cs_client.get(f"/api/v1/portal/apps/{app_math}/launch")
check("cs user launch math-only app forbidden", st == 403, (st, r.get("error")))
st, r = cs_client.get(f"/api/v1/portal/apps/{app_listed}/launch")
check("cs user can launch public listed app", st == 200 and data((st, r)).get("redirectUrl") == "https://example.edu.cn/course-v2", (st, r))

math_client = Client()
st, r = math_client.login(math_user, pwd)
assert st == 200
st, r = math_client.get("/api/v1/portal/apps")
check("math user sees math-only app", app_math in {a["id"] for a in data((st, r))["sso"] + data((st, r))["listed"]})
st, r = math_client.get(f"/api/v1/portal/apps/{app_math}/launch")
check("math user can launch math app", st == 200 and data((st, r)).get("redirectUrl"), (st, r))

# student imported from xlsx lands in college dept -> covered by dept grant
app_cs = create_app("csonly-" + tag, "计算机学院内部工具", cs, "listed")
st, r = submit(app_cs, {"actionType": "new", "listedAcknowledged": True})
st, r = decide(data((st, r))["id"])
st, r = admin.put(f"/api/v1/admin/apps/{app_cs}/grants", {"grants": [{"subjectType": "department", "subjectId": cs}]})
check("grants set to cs dept", st == 200)
stu_client = Client()
st, r = stu_client.login(stu1, pwd)
check("xlsx-imported student can login", st == 200, (st, r.get("error")))
st, r = stu_client.get("/api/v1/portal/apps")
check("cs student sees college-granted app", app_cs in {a["id"] for a in data((st, r))["listed"]})
st, r = stu_client.get(f"/api/v1/portal/apps/{app_cs}/launch")
check("cs student can launch college-granted app", st == 200, (st, r))

# ============================ attachments + physical cleanup ============================

pdf = b"%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n"
st, r = admin.upload(f"/api/v1/apps/{app_listed}/attachments", "form-signed.pdf", pdf, "application/pdf")
check("attachment upload ok", st == 201 and data((st, r)).get("id"), (st, r))
att_id = data((st, r))["id"]
att_dir = os.path.join(STORAGE_DIR, "apps", app_listed) if STORAGE_DIR else ""
if STORAGE_DIR:
    check("attachment file exists on disk", os.path.isdir(att_dir) and len(os.listdir(att_dir)) >= 1, att_dir)
st, raw = admin.request("GET", f"/api/v1/attachments/{att_id}/download", raw=True)
check("attachment download ok", st == 200 and raw.startswith(b"%PDF"), st)
st, r = admin.delete(f"/api/v1/apps/{app_listed}/attachments/{att_id}")
check("attachment delete ok", st == 200, (st, r))
st, r = admin.get(f"/api/v1/attachments/{att_id}/download")
check("deleted attachment no longer downloadable", st == 404, (st, r))
if STORAGE_DIR:
    remaining = os.listdir(att_dir) if os.path.isdir(att_dir) else []
    check("attachment physical file removed", len(remaining) == 0, remaining)
st, r = admin.get("/api/v1/audit-logs?action=app.attachment_deleted&pageSize=5")
check("audit records attachment deletion", st == 200 and any(a.get("targetId") == app_listed for a in data((st, r))["items"]))

# reject an invalid attachment type
st, r = admin.upload(f"/api/v1/apps/{app_listed}/attachments", "evil.exe", b"MZ\x90\x00fake exe")
check("unsupported attachment type rejected", st in (400, 422), (st, r))

# ============================ user disable invalidates session & OIDC tokens ============================

st, r = admin.post(f"/api/v1/users/{ensure_user(cs_user, cs)}/status", {"status": "disabled"})
check("disable user ok", st == 200, (st, r))
st, r = cs_client.get("/api/v1/me")
check("disabled user session rejected", st == 401, st)
st, r = Client().login(cs_user, pwd)
check("disabled user login rejected", st in (401, 403), (st, r))
st, r = admin.post(f"/api/v1/users/{ensure_user(cs_user, cs)}/status", {"status": "active"})
check("re-enable user ok", st == 200)

# ============================ OIDC signing key rotation ============================

st, r = admin.get("/api/v1/admin/oidc/keys")
keys_before = data((st, r)).get("items", [])
check("list signing keys", st == 200 and len(keys_before) >= 1 and keys_before[0].get("current"), (st, r.get("error")))
st, r = admin.get("/oauth2/keys")
old_jwks = {k["kid"] for k in r.get("keys", [])}

st, r = admin.post("/api/v1/admin/oidc/keys/rotate", {})
check("rotate signing key ok", st == 200 and data((st, r)).get("kid") not in old_jwks, (st, r.get("error")))
new_kid = data((st, r)).get("kid")
st, r = admin.get("/oauth2/keys")
new_jwks = {k["kid"] for k in r.get("keys", [])}
check("jwks keeps old key and adds new key", new_kid in new_jwks and old_jwks <= new_jwks, (sorted(new_jwks), sorted(old_jwks)))
st, r = admin.get("/api/v1/admin/oidc/keys")
cur = [k for k in data((st, r)).get("items", []) if k.get("current")]
check("new key is current signer", len(cur) == 1 and cur[0]["kid"] == new_kid, cur)
st, r = admin.post("/api/v1/admin/oidc/keys/prune", {"graceDays": 30})
check("prune with grace keeps retained old keys", st == 200 and data((st, r)).get("removed") == 0, (st, r))
st, r = admin.get("/api/v1/audit-logs?action=oidc.signing_key_rotated&pageSize=5")
check("audit records key rotation", st == 200 and any(a.get("targetId") == new_kid for a in data((st, r))["items"]))

# ============================ summary ============================

failed = [n for n, ok, _ in results if not ok]
print("\n==== SUMMARY: %d passed, %d failed ====" % (len(results) - len(failed), len(failed)))
if failed:
    print("FAILED:")
    for n, ok, extra in results:
        if not ok:
            print("  -", n, "::", extra)
    sys.exit(1)
print("M1 SMOKE OK")
