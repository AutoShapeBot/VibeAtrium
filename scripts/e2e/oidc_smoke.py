import base64
import hashlib
import http.cookiejar
import json
import secrets
import urllib.error
import urllib.parse
import urllib.request

BASE = "http://localhost:8080"
REDIRECT = "http://127.0.0.1:9999/callback"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def make_opener():
    cj = http.cookiejar.CookieJar()
    return urllib.request.build_opener(urllib.request.HTTPCookieProcessor(cj), NoRedirect), cj


def send(opener, method, url, data=None, headers=None):
    if not url.startswith("http"):
        url = BASE + url
    h = dict(headers or {})
    body = None
    if data is not None:
        if isinstance(data, dict):
            body = urllib.parse.urlencode(data).encode()
            h.setdefault("Content-Type", "application/x-www-form-urlencoded")
        elif isinstance(data, bytes):
            body = data
    req = urllib.request.Request(url, data=body, method=method, headers=h)
    try:
        resp = opener.open(req)
        return resp.status, resp.headers, resp.read()
    except urllib.error.HTTPError as e:
        return e.code, e.headers, e.read()


def csrf_of(cj):
    for c in cj:
        if c.name == "va_csrf":
            return c.value
    return ""


def api(opener, cj, method, path, body=None):
    h = {"X-CSRF-Token": csrf_of(cj)}
    if body is not None:
        h["Content-Type"] = "application/json"
        data = json.dumps(body).encode()
    else:
        data = None
    st, _, raw = send(opener, method, path, data=data, headers=h)
    try:
        return st, json.loads(raw or b"{}")
    except Exception:
        return st, {"raw": raw[:300].decode("utf-8", "replace")}


def b64url(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).decode().rstrip("=")


def decode_jwt(tok: str):
    payload = tok.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    return json.loads(base64.urlsafe_b64decode(payload))


results = []


def check(name, cond, extra=""):
    results.append((name, bool(cond), extra))
    print(("PASS " if cond else "FAIL ") + name + ((" :: " + str(extra)[:160]) if extra else ""))


def form_post(opener, path, data, basic=None, headers=None):
    h = dict(headers or {})
    if basic:
        h["Authorization"] = "Basic " + base64.b64encode(("%s:%s" % basic).encode()).decode()
    return send(opener, "POST", path, data=data, headers=h)


# ---------- admin setup ----------
admin_op, admin_cj = make_opener()
send(admin_op, "GET", "/api/v1/public/site")
st, r = api(admin_op, admin_cj, "POST", "/api/v1/auth/login", {"username": "admin", "password": "Admin@12345"})
check("admin login", st == 200, st)

st, r = api(admin_op, admin_cj, "GET", "/api/v1/departments")
items = r["data"]["items"]
cs = next((d for d in items if d["name"] == "计算机学院"), None)
if not cs:
    st, r = api(admin_op, admin_cj, "POST", "/api/v1/departments", {"name": "计算机学院", "code": "cs", "parentId": None})
    cs = r["data"]
math = next((d for d in items if d["name"] == "数学学院"), None)
if not math:
    st, r = api(admin_op, admin_cj, "POST", "/api/v1/departments", {"name": "数学学院", "code": "math", "parentId": None})
    math = r["data"]
print("depts:", cs["id"], math["id"])

uname = "oidc" + secrets.token_hex(3)
pwd = "Passw0rd!x"
st, r = api(admin_op, admin_cj, "POST", "/api/v1/users", {
    "username": uname, "password": pwd, "displayName": "OIDC 测试用户", "identityType": "staff",
    "email": uname + "@example.edu.cn", "deptId": cs["id"], "title": "实验员",
})
check("create user", st == 201, (st, r.get("error")))
user_id = r["data"]["id"]


def create_sso_app(name, tag, dept_id, grants=None):
    slug = tag + "-" + secrets.token_hex(3)
    st, r = api(admin_op, admin_cj, "POST", "/api/v1/apps", {
        "slug": slug, "name": name, "summary": "OIDC 冒烟测试应用", "entryUrl": "http://127.0.0.1:9999/",
        "deptId": dept_id, "authMode": "sso",
    })
    assert st == 201, (st, r)
    app_id = r["data"]["id"]
    st, r = api(admin_op, admin_cj, "POST", f"/api/v1/apps/{app_id}/submit", {"actionType": "new", "redirectUris": [REDIRECT]})
    assert st in (200, 201), (st, r)
    rid = r["data"]["id"]
    st, r = api(admin_op, admin_cj, "POST", f"/api/v1/admin/reviews/{rid}/decision", {"decision": "approve", "comment": "同意"})
    assert st == 200, (st, r)
    cid, sec = r["data"]["clientId"], r["data"]["clientSecret"]
    if grants is not None:
        st, r = api(admin_op, admin_cj, "PUT", f"/api/v1/admin/apps/{app_id}/grants", {"grants": grants})
        assert st == 200, (st, r)
    return app_id, cid, sec


app_id, client_id, client_secret = create_sso_app("OIDC 报销工具", "oidcapp", cs["id"])
print("app:", app_id, "client:", client_id)

# ---------- user browser session ----------
uop, ucj = make_opener()
send(uop, "GET", "/api/v1/public/site")
st, r = api(uop, ucj, "POST", "/api/v1/auth/login", {"username": uname, "password": pwd})
check("user login", st == 200, (st, r.get("error")))

verifier = b64url(secrets.token_bytes(32))
challenge = b64url(hashlib.sha256(verifier.encode()).digest())
state = "st" + secrets.token_hex(4)
nonce = "n" + secrets.token_hex(6)


def start_authorize(opener, cid, scope="openid profile email department offline_access", redirect=REDIRECT, state_=state, nonce_=nonce):
    q = urllib.parse.urlencode({
        "response_type": "code", "client_id": cid, "redirect_uri": redirect, "scope": scope,
        "state": state_, "nonce": nonce_, "code_challenge": challenge, "code_challenge_method": "S256",
    })
    return send(opener, "GET", "/oauth2/authorize?" + q)


def authorize_to_code(opener, cid):
    st, hdr, body = start_authorize(opener, cid)
    print("  authorize ->", st, hdr.get("Location"))
    if st != 302:
        return None, (st, body[:300])
    loc = hdr["Location"]
    if urllib.parse.urlparse(loc).path != "/oauth2/login":
        return None, ("unexpected redirect", loc)
    st, hdr, body = send(opener, "GET", loc)
    print("  bridge ->", st, hdr.get("Location"))
    if st != 302:
        return None, (st, body[:300])
    cb = hdr["Location"]
    st, hdr, body = send(opener, "GET", cb)
    print("  callback ->", st, hdr.get("Location"))
    if st != 302:
        return None, (st, body[:300])
    final = urllib.parse.urlparse(hdr["Location"])
    qs = urllib.parse.parse_qs(final.query)
    return qs.get("code", [None])[0], qs


code, extra = authorize_to_code(uop, client_id)
check("authorization code issued", bool(code), extra)

# ---------- token endpoint ----------
st, hdr, raw = form_post(uop, "/oauth2/token", {
    "grant_type": "authorization_code", "code": code, "redirect_uri": REDIRECT, "code_verifier": verifier,
}, basic=(client_id, client_secret))
tok = json.loads(raw or b"{}")
check("token endpoint returns tokens", st == 200 and "access_token" in tok and "id_token" in tok and "refresh_token" in tok,
      (st, list(tok.keys()), raw[:200]))

idt = decode_jwt(tok["id_token"])
print("  id_token claims:", {k: idt.get(k) for k in ("iss", "sub", "aud", "nonce", "name", "preferred_username", "email", "dept_id", "dept_name", "identity_type", "title")})
aud = idt.get("aud")
aud_ok = aud == client_id or aud == [client_id]
check("id_token claims correct", idt.get("sub") == user_id and aud_ok and idt.get("nonce") == nonce
      and idt.get("dept_name") == "计算机学院" and idt.get("name") == "OIDC 测试用户" and idt.get("identity_type") == "staff"
      and idt.get("preferred_username") == uname and idt.get("email") == uname + "@example.edu.cn",
      {k: idt.get(k) for k in ("sub", "aud", "nonce", "dept_name", "name", "identity_type", "preferred_username", "email")} | {"user_id": user_id})

# ---------- userinfo ----------
st, hdr, raw = send(uop, "GET", "/oauth2/userinfo", headers={"Authorization": "Bearer " + tok["access_token"]})
ui = json.loads(raw or b"{}")
check("userinfo returns claims", st == 200 and ui.get("sub") == user_id and ui.get("dept_id") == cs["id"] and ui.get("name") == "OIDC 测试用户", (st, ui))

# ---------- introspection ----------
st, hdr, raw = form_post(uop, "/oauth2/introspect", {"token": tok["access_token"]}, basic=(client_id, client_secret))
intro = json.loads(raw or b"{}")
check("introspection active", st == 200 and intro.get("active") is True and intro.get("sub") == user_id, (st, intro))

# ---------- refresh rotation ----------
st, hdr, raw = form_post(uop, "/oauth2/token", {"grant_type": "refresh_token", "refresh_token": tok["refresh_token"]}, basic=(client_id, client_secret))
tok2 = json.loads(raw or b"{}")
check("refresh token rotates", st == 200 and tok2.get("refresh_token") and tok2["refresh_token"] != tok["refresh_token"], (st, raw[:200]))

# reuse detection
st, hdr, raw = form_post(uop, "/oauth2/token", {"grant_type": "refresh_token", "refresh_token": tok["refresh_token"]}, basic=(client_id, client_secret))
err1 = json.loads(raw or b"{}")
check("reused refresh token rejected", st == 400 and err1.get("error") == "invalid_grant", (st, err1))
st, hdr, raw = form_post(uop, "/oauth2/token", {"grant_type": "refresh_token", "refresh_token": tok2.get("refresh_token", "")}, basic=(client_id, client_secret))
err2 = json.loads(raw or b"{}")
check("family revoked after reuse", st == 400 and err2.get("error") in ("invalid_grant", "invalid_token"), (st, err2))

# ---------- code replay ----------
st, hdr, raw = form_post(uop, "/oauth2/token", {
    "grant_type": "authorization_code", "code": code, "redirect_uri": REDIRECT, "code_verifier": verifier,
}, basic=(client_id, client_secret))
check("authorization code single-use", st == 400, (st, raw[:120]))

# ---------- wrong secret ----------
code3, _ = authorize_to_code(uop, client_id)
st, hdr, raw = form_post(uop, "/oauth2/token", {
    "grant_type": "authorization_code", "code": code3, "redirect_uri": REDIRECT, "code_verifier": verifier,
}, basic=(client_id, "wrong-secret"))
check("wrong client secret rejected", st == 401 and b"invalid_client" in raw, (st, raw[:160]))

# ---------- bad redirect_uri ----------
st, hdr, body = send(uop, "GET", "/oauth2/authorize?" + urllib.parse.urlencode({
    "response_type": "code", "client_id": client_id, "redirect_uri": "http://evil.example/cb", "scope": "openid", "state": "x",
    "code_challenge": challenge, "code_challenge_method": "S256",
}))
check("unregistered redirect_uri rejected", st == 400, (st, body[:160]))

# ---------- revoke refresh token ----------
code4, _ = authorize_to_code(uop, client_id)
st, hdr, raw = form_post(uop, "/oauth2/token", {
    "grant_type": "authorization_code", "code": code4, "redirect_uri": REDIRECT, "code_verifier": verifier,
}, basic=(client_id, client_secret))
tok4 = json.loads(raw or b"{}")
st, hdr, raw = form_post(uop, "/oauth2/revoke", {"token": tok4["refresh_token"]}, basic=(client_id, client_secret))
check("revoke returns 200", st == 200, (st, raw[:120]))
st, hdr, raw = form_post(uop, "/oauth2/token", {"grant_type": "refresh_token", "refresh_token": tok4["refresh_token"]}, basic=(client_id, client_secret))
check("revoked refresh token rejected", st == 400, (st, raw[:120]))

# ---------- visibility restricted app ----------
app2_id, cid2, _ = create_sso_app("数学学院专属工具", "mathapp", math["id"], grants=[{"subjectType": "department", "subjectId": math["id"]}])
st, hdr, body = start_authorize(uop, cid2)
if st == 302 and urllib.parse.urlparse(hdr["Location"]).path == "/oauth2/login":
    st, hdr, body = send(uop, "GET", hdr["Location"])
check("invisible app blocked at login bridge", st == 403 and "没有访问该应用的权限".encode() in body, (st, body[:120]))

# ---------- unauthenticated bridge redirects to login ----------
anon_op, anon_cj = make_opener()
send(anon_op, "GET", "/api/v1/public/site")
st, hdr, body = start_authorize(anon_op, client_id)
if st == 302 and urllib.parse.urlparse(hdr["Location"]).path == "/oauth2/login":
    st2, hdr2, body2 = send(anon_op, "GET", hdr["Location"])
    check("anonymous redirected to login page with next", st2 == 302 and hdr2.get("Location", "").startswith("/login?next="), (st2, hdr2.get("Location")))
else:
    check("anonymous redirected to login page with next", False, (st, hdr.get("Location")))

# ---------- JWKS ----------
st, hdr, raw = send(uop, "GET", "/oauth2/keys")
jwks = json.loads(raw or b"{}")
check("jwks exposes RSA key", st == 200 and len(jwks.get("keys", [])) >= 1 and jwks["keys"][0].get("kty") == "RSA", (st, jwks.get("keys", [{}])[0].get("kid")))

failed = [n for n, ok, _ in results if not ok]
print("\n==== SUMMARY: %d passed, %d failed ====" % (len(results) - len(failed), len(failed)))
if failed:
    print("FAILED:", failed)
    raise SystemExit(1)
print("OIDC SMOKE OK")
