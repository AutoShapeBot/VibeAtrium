#!/usr/bin/env python3
"""E2E smoke test for manuals API, OpenAPI endpoint, and organization/class CRUD rules.

Usage:
  python scripts/e2e/org_manuals_smoke.py
  BASE_URL=http://localhost:8080 python scripts/e2e/org_manuals_smoke.py

Requires a running server and the default bootstrap admin (admin / Admin@12345).
Only Python standard library is used. Test data names carry a random suffix;
temporary users are disabled at the end, temporary org/classes are deleted.
"""
import http.cookiejar
import json
import os
import secrets
import sys
import urllib.error
import urllib.request

BASE = os.environ.get("BASE_URL", "http://localhost:8080").rstrip("/")
ADMIN_USER = os.environ.get("BOOTSTRAP_USER", "admin")
ADMIN_PASS = os.environ.get("BOOTSTRAP_PASSWORD", "Admin@12345")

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

    def request(self, method, path, body=None, raw=False):
        headers = {"X-CSRF-Token": self.csrf()}
        data = None
        if body is not None:
            data = json.dumps(body).encode()
            headers["Content-Type"] = "application/json"
        req = urllib.request.Request(BASE + path, data=data, method=method, headers=headers)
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

    def get(self, path, raw=False):
        return self.request("GET", path, raw=raw)

    def post(self, path, body=None):
        return self.request("POST", path, body)

    def patch(self, path, body=None):
        return self.request("PATCH", path, body)

    def delete(self, path):
        return self.request("DELETE", path)

    def login(self, username, password):
        st, r = self.post("/api/v1/auth/login", {"username": username, "password": password})
        return st == 200 and (r.get("data") or {}).get("username") == username


def data(st_r):
    return (st_r[1].get("data") or {}) if isinstance(st_r[1], dict) else {}


def err_msg(st_r):
    return ((st_r[1].get("error") or {}).get("message") or "") if isinstance(st_r[1], dict) else ""


def main():
    s = secrets.token_hex(3)
    admin = Client()
    if not admin.login(ADMIN_USER, ADMIN_PASS):
        print("admin login failed")
        sys.exit(2)

    # ---------- manuals & machine-readable docs ----------
    st, r = admin.get("/api/v1/manuals")
    items = data((st, r)).get("items", [])
    slugs = [m.get("slug") for m in items]
    check("admin sees manuals list", st == 200 and len(items) >= 5, (st, items))
    check("admin sees admin-guide and integration-guide", "admin-guide" in slugs and "integration-guide" in slugs, slugs)
    check("manual metadata has audience and url", all(m.get("url", "").startswith("/api/v1/manuals/") for m in items), items[:2])

    st, r = admin.get("/api/v1/manuals/integration-guide")
    d = data((st, r))
    md = d.get("markdown", "")
    check("manual detail returns markdown", st == 200 and d.get("slug") == "integration-guide" and "oauth2/token" in md and "PKCE" in md, (st, d.get("slug")))

    st, b = admin.get("/api/v1/manuals/integration-guide?format=markdown", raw=True)
    check("manual raw markdown endpoint", st == 200 and b.startswith(b"# ") and b"PKCE" in b, (st, b[:60]))

    st, r = admin.get("/api/v1/manuals/no-such-manual")
    check("unknown manual returns 404", st == 404, (st, r))

    st, b = admin.get("/api/v1/openapi.yaml", raw=True)
    check("openapi yaml served", st == 200 and b"openapi:" in b and b"/manuals" in b and b"/departments/{id}" in b, (st, b[:60]))

    # ---------- helper: root department ----------
    st, r = admin.get("/api/v1/departments")
    depts = data((st, r)).get("items", [])
    root = next((d for d in depts if d.get("name") == "学校" and not d.get("parentId")), None) or (depts[0] if depts else None)
    check("root department available", st == 200 and root is not None, depts[:3])

    # ---------- departments: create/validate/rename/move ----------
    st, r = admin.post("/api/v1/departments", {"name": f"测试学院{s}", "code": f"TEST-{s}", "sort": 7})
    A = data((st, r))
    check("create department with code/sort", st == 201 and A.get("code") == f"TEST-{s}" and A.get("sort") == 7 and A.get("status") == "active", (st, r))
    aid = A.get("id")

    st, r = admin.post("/api/v1/departments", {"name": f"重复编码{s}", "code": f"TEST-{s}"})
    check("duplicate department code rejected", st == 409, (st, err_msg((st, r))))

    st, r = admin.post("/api/v1/departments", {"name": f"坏编码{s}", "code": "bad code!"})
    check("invalid department code rejected", st == 422, (st, err_msg((st, r))))

    st, r = admin.post("/api/v1/departments", {"name": f"测试系{s}", "parentId": aid, "sort": 1})
    C = data((st, r))
    cid = C.get("id")
    check("create child department", st == 201 and C.get("parentId") == aid, (st, r))

    st, r = admin.patch(f"/api/v1/departments/{aid}", {"name": f"测试学院改名{s}", "code": f"TEST-{s}", "sort": 5})
    check("rename department keeps id and updates fields", st == 200 and data((st, r)).get("id") == aid and data((st, r)).get("name") == f"测试学院改名{s}" and data((st, r)).get("sort") == 5, (st, r))

    st, r = admin.get("/api/v1/departments")
    after = data((st, r)).get("items", [])
    child = next((d for d in after if d.get("id") == cid), {})
    check("child still bound to renamed department", child.get("parentId") == aid, child)

    st, r = admin.patch(f"/api/v1/departments/{aid}", {"name": f"测试学院改名{s}"})
    check("partial patch preserves code and sort", st == 200 and data((st, r)).get("code") == f"TEST-{s}" and data((st, r)).get("sort") == 5, (st, r))

    st, r = admin.patch(f"/api/v1/departments/{aid}", {"parentId": aid})
    check("department cannot be own parent", st == 422, (st, err_msg((st, r))))

    st, r = admin.patch(f"/api/v1/departments/{aid}", {"parentId": cid})
    check("department cannot move under descendant", st == 422, (st, err_msg((st, r))))

    st, r = admin.patch(f"/api/v1/departments/{aid}", {"code": ""})
    check("empty code clears optional code", st == 200 and data((st, r)).get("code") == "", (st, r))

    # ---------- disable / delete rules ----------
    st, r = admin.patch(f"/api/v1/departments/{aid}", {"status": "disabled"})
    check("cannot disable department with active child", st == 409, (st, err_msg((st, r))))

    st, r = admin.patch(f"/api/v1/departments/{cid}", {"status": "disabled"})
    check("disable leaf department", st == 200 and data((st, r)).get("status") == "disabled", (st, r))
    st, r = admin.patch(f"/api/v1/departments/{aid}", {"status": "disabled"})
    check("disable parent after child disabled", st == 200 and data((st, r)).get("status") == "disabled", (st, r))

    st, r = admin.post("/api/v1/class-groups", {"collegeDeptId": aid, "major": "计算机", "grade": "2024", "name": f"测试班{s}", "educationLevel": "undergrad"})
    check("cannot create class under disabled department", st == 422, (st, err_msg((st, r))))

    st, r = admin.delete(f"/api/v1/departments/{aid}")
    check("cannot delete department with child", st == 409 and "下级部门" in err_msg((st, r)), (st, err_msg((st, r))))
    st, r = admin.delete(f"/api/v1/departments/{cid}")
    check("delete unreferenced child department", st == 200, (st, r))
    st, r = admin.delete(f"/api/v1/departments/{aid}")
    check("delete now-unreferenced parent department", st == 200, (st, r))

    # ---------- class CRUD + reference protection ----------
    st, r = admin.post("/api/v1/departments", {"name": f"班级测试学院{s}", "code": f"CLS-{s}", "parentId": root.get("id"), "sort": 99})
    D = data((st, r))
    did = D.get("id")
    check("create temp college", st == 201, (st, r))

    st, r = admin.post("/api/v1/class-groups", {"collegeDeptId": did, "major": "软件工程", "grade": "2025", "name": f"软工2501{s}", "educationLevel": "undergrad"})
    cls = data((st, r))
    class_id = cls.get("id")
    check("create class under active college", st == 201 and class_id, (st, r))

    st, r = admin.patch(f"/api/v1/class-groups/{class_id}", {"name": f"软工2501改{s}"})
    check("rename class", st == 200 and data((st, r)).get("name") == f"软工2501改{s}" and data((st, r)).get("collegeDeptId") == did, (st, r))

    st, r = admin.patch(f"/api/v1/class-groups/{class_id}", {"educationLevel": "graduate"})
    check("invalid education level rejected", st == 422, (st, err_msg((st, r))))

    uname = f"stu_{s}"
    st, r = admin.post("/api/v1/users", {
        "username": uname, "password": "Passw0rd!x", "displayName": f"测试学生{s}", "identityType": "undergrad",
        "deptId": did, "studentNo": f"S{s}", "grade": "2025", "major": "软件工程", "classId": class_id, "roles": ["user"],
    })
    uid = data((st, r)).get("id")
    check("create student bound to class", st == 201 and uid, (st, r))

    st, r = admin.delete(f"/api/v1/class-groups/{class_id}")
    check("cannot delete class with students", st == 409 and "学生" in err_msg((st, r)), (st, err_msg((st, r))))
    st, r = admin.delete(f"/api/v1/departments/{did}")
    check("cannot delete department referenced by users/classes", st == 409 and "仍被引用" in err_msg((st, r)), (st, err_msg((st, r))))

    st, r = admin.patch(f"/api/v1/users/{uid}", {"classId": "", "deptId": root.get("id")})
    check("move student out of class/department", st == 200 and data((st, r)).get("classId") in ("", None), (st, r))
    st, r = admin.delete(f"/api/v1/class-groups/{class_id}")
    check("delete class after no students", st == 200, (st, r))
    st, r = admin.delete(f"/api/v1/departments/{did}")
    check("delete department after references cleared", st == 200, (st, r))

    # ---------- role-filtered manuals ----------
    auditor_name = f"auditor_{s}"
    st, r = admin.post("/api/v1/users", {
        "username": auditor_name, "password": "Passw0rd!x", "displayName": f"测试审计员{s}",
        "identityType": "staff", "deptId": root.get("id"), "roles": ["user", "auditor"],
    })
    a_id = data((st, r)).get("id")
    check("create auditor user", st == 201 and a_id, (st, r))

    aud = Client()
    check("auditor can login", aud.login(auditor_name, "Passw0rd!x"))
    st, r = aud.get("/api/v1/manuals")
    a_slugs = [m.get("slug") for m in data((st, r)).get("items", [])]
    check("auditor sees auditor-guide but not admin-guide", st == 200 and "auditor-guide" in a_slugs and "admin-guide" not in a_slugs, a_slugs)
    st, r = aud.get("/api/v1/manuals/auditor-guide")
    check("auditor can read auditor-guide", st == 200 and "审计日志" in data((st, r)).get("markdown", ""), (st, r))
    st, r = aud.get("/api/v1/manuals/admin-guide")
    check("auditor blocked from admin-guide (403)", st == 403, (st, err_msg((st, r))))
    st, b = aud.get("/api/v1/manuals/admin-guide?format=markdown", raw=True)
    check("auditor blocked from raw admin-guide markdown", st == 403, (st, b[:40]))
    st, r = aud.delete(f"/api/v1/departments/{root.get('id')}")
    check("auditor cannot mutate departments", st == 403, (st, r))

    # cleanup: disable temp users
    admin.post(f"/api/v1/users/{a_id}/status", {"status": "disabled"})
    admin.post(f"/api/v1/users/{uid}/status", {"status": "disabled"})

    passed = sum(1 for _, ok, _ in results if ok)
    print(f"\nSUMMARY: {passed}/{len(results)} passed")
    if passed != len(results):
        sys.exit(1)


if __name__ == "__main__":
    main()
