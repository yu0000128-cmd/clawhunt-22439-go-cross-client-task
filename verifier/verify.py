#!/usr/bin/env python3
"""Independent behavioural verifier for the Go cross-client order task.

Usage: python3 verify.py <target-dir>     (initial/ or solution/)

Builds the target with the Go toolchain, starts it on a free port,
and asserts HTTP behaviour only (no source inspection). Random
suffixes on users/keys/items make hard-coded answers fail.
Exit code 0 = all checks passed, 1 = at least one failure.
"""
import concurrent.futures
import json
import os
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
import uuid

RUN = uuid.uuid4().hex[:8]
results = []


def check(name, cond, detail=""):
    results.append((name, bool(cond), detail))
    print(f"{'PASS' if cond else 'FAIL'}  {name}" + (f"  -- {detail}" if detail and not cond else ""))


def find_go():
    go = shutil.which("go")
    if go:
        return go
    cand = os.path.expanduser("~/workspace/tools/go/bin/go")
    return cand if os.path.exists(cand) else None


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


class Client:
    def __init__(self, base):
        self.base = base

    def req(self, method, path, body=None, headers=None):
        data = json.dumps(body).encode() if body is not None else None
        r = urllib.request.Request(self.base + path, data=data, method=method)
        if data:
            r.add_header("Content-Type", "application/json")
        for k, v in (headers or {}).items():
            r.add_header(k, v)
        try:
            with urllib.request.urlopen(r, timeout=10) as resp:
                return resp.status, dict(resp.headers), json.loads(resp.read() or b"{}")
        except urllib.error.HTTPError as e:
            raw = e.read()
            try:
                return e.code, dict(e.headers), json.loads(raw or b"{}")
            except json.JSONDecodeError:
                return e.code, dict(e.headers), {"_raw": raw.decode(errors="replace")}


def err_code(body):
    return (body.get("error") or {}).get("code", "")


def main():
    if len(sys.argv) != 2:
        print(__doc__)
        return 2
    target = os.path.abspath(sys.argv[1])
    go = find_go()
    if not go:
        print("FAIL  go toolchain not found on PATH")
        return 1
    print(f"target={target} go={go} run={RUN}")

    with tempfile.TemporaryDirectory() as tmp:
        binary = os.path.join(tmp, "ordersvc")
        build = subprocess.run([go, "build", "-o", binary, "."],
                               cwd=target, capture_output=True, text=True, timeout=300)
        check("build succeeds", build.returncode == 0, build.stderr[-500:])
        if build.returncode != 0:
            return 1

        port = free_port()
        env = dict(os.environ, PORT=str(port))
        proc = subprocess.Popen([binary], env=env,
                                stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
        c = Client(f"http://127.0.0.1:{port}")
        try:
            for _ in range(100):
                try:
                    st, _, _ = c.req("GET", "/healthz")
                    if st == 200:
                        break
                except Exception:
                    pass
                time.sleep(0.1)
            run_checks(c)
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()

    passed = sum(1 for _, ok, _ in results if ok)
    print(f"\n{passed}/{len(results)} checks passed")
    return 0 if passed == len(results) else 1


def run_checks(c):
    u = f"user-{RUN}"           # pagination user
    item = f"widget-{RUN}"

    # ---------- regression: pre-existing behaviour ----------
    st, _, b = c.req("GET", "/healthz")
    check("regression healthz", st == 200 and b.get("status") == "ok", f"{st} {b}")

    st, _, b = c.req("GET", "/api/orders/ord-0001")
    check("regression seed order readable",
          st == 200 and b.get("id") == "ord-0001" and b.get("user_id") == "alice", f"{st} {b}")

    st, _, b = c.req("GET", "/api/orders/ord-9999")
    check("regression 404 error envelope",
          st == 404 and err_code(b) == "not_found", f"{st} {b}")

    st, _, b = c.req("POST", "/api/orders",
                     {"user_id": f"legacy-{RUN}", "item": item, "quantity": 1, "total_cents": 100})
    legacy_id = b.get("id")
    check("regression legacy create 201", st == 201 and bool(legacy_id), f"{st} {b}")

    st, _, b = c.req("GET", "/api/orders")
    ids = [i.get("id") for i in b.get("items", [])]
    check("regression legacy list contains seed + new",
          st == 200 and "ord-0001" in ids and legacy_id in ids and b.get("total") == len(ids),
          f"{st} total={b.get('total')}")

    st, _, b = c.req("POST", "/api/orders",
                     {"user_id": "", "item": item, "quantity": 1, "total_cents": 1})
    check("regression legacy validation 400", st == 400 and bool(err_code(b)), f"{st} {b}")

    # ---------- v2 create + idempotency ----------
    def v2create(user, key, qty=2, total=500, it=None, extra=None, client=None):
        body = {"user_id": user, "item": it or item, "quantity": qty, "total_cents": total}
        if extra:
            body.update(extra)
        path = "/api/v2/orders" + (f"?client={client}" if client else "")
        return c.req("POST", path, body, {"Idempotency-Key": key} if key else {})

    st, _, b = v2create(u, None)
    check("v2 create without key -> 400", st == 400 and err_code(b) == "idempotency_key_required",
          f"{st} {b}")

    created_ids = []
    for i in range(7):
        st, _, b = v2create(u, f"page-{RUN}-{i}", qty=i + 1, total=100 * (i + 1))
        created_ids.append(b.get("id"))
        if i == 0:
            check("v2 create 201 full desktop fields",
                  st == 201 and {"id", "user_id", "item", "quantity", "total_cents",
                                 "status", "created_at", "updated_at"} <= set(b), f"{st} {b}")
    check("v2 creates distinct ids", len(set(created_ids)) == 7 and None not in created_ids,
          str(created_ids))

    st, h, b = v2create(u, f"page-{RUN}-0", qty=1, total=100)
    check("idempotent replay 200 same id + header",
          st == 200 and b.get("id") == created_ids[0]
          and h.get("Idempotency-Replayed") == "true", f"{st} {b} {h.get('Idempotency-Replayed')}")

    st, _, b = v2create(u, f"page-{RUN}-0", qty=9, total=999)
    check("same key different body -> 409", st == 409 and err_code(b) == "idempotency_conflict",
          f"{st} {b}")

    # validation failure must not burn the key
    st, _, _ = v2create(u, f"retry-{RUN}", qty=0)
    st2, _, b2 = v2create(u, f"retry-{RUN}", qty=1, total=42)
    check("invalid body does not burn key", st == 400 and st2 == 201, f"{st} then {st2} {b2}")

    # same key, different user -> independent
    st, _, b = v2create(f"other-{RUN}", f"page-{RUN}-0", qty=1, total=100)
    check("key scoped per user", st == 201 and b.get("id") != created_ids[0], f"{st} {b}")

    # legacy alias fields accepted; replay with canonical names matches
    alias_user = f"alias-{RUN}"
    st, _, b = c.req("POST", "/api/v2/orders",
                     {"userId": alias_user, "sku": item, "qty": 3, "amount_cents": 777},
                     {"Idempotency-Key": f"alias-{RUN}"})
    alias_id = b.get("id")
    st2, _, b2 = v2create(alias_user, f"alias-{RUN}", qty=3, total=777)
    check("legacy alias fields + normalized replay",
          st == 201 and b.get("quantity") == 3 and b.get("total_cents") == 777
          and st2 == 200 and b2.get("id") == alias_id, f"{st} {b} / {st2} {b2}")

    # mobile shaping on create
    st, _, b = v2create(f"mob-{RUN}", f"mob-{RUN}", client="mobile")
    check("mobile create slim fields",
          st == 201 and set(b) == {"id", "item", "quantity", "total_cents", "status"},
          f"{st} {sorted(b)}")

    st, _, b = v2create(f"mob-{RUN}", f"mob2-{RUN}", client="watch")
    check("unknown client -> 400", st == 400 and err_code(b) == "unknown_client", f"{st} {b}")

    # ---------- v2 cursor pagination ----------
    seen, cursor, pages = [], "", 0
    while True:
        path = f"/api/v2/orders?user_id={u}&limit=3" + (f"&cursor={cursor}" if cursor else "")
        st, _, b = c.req("GET", path)
        if st != 200:
            break
        pages += 1
        seen += [i["id"] for i in b["items"]]
        if not b["has_more"]:
            check("last page next_cursor empty", b["next_cursor"] == "", str(b))
            break
        cursor = b["next_cursor"]
        if pages > 10:
            break
    check("pagination walks all user orders in order, no dup/gap",
          seen[:7] == created_ids and len(seen) == len(set(seen)) and pages == 3,
          f"pages={pages} seen={seen} want-prefix={created_ids}")

    st, _, b = c.req("GET", f"/api/v2/orders?user_id=nobody-{RUN}")
    check("empty page items=[] has_more=false",
          st == 200 and b["items"] == [] and b["has_more"] is False and b["next_cursor"] == "",
          f"{st} {b}")

    st, _, b = c.req("GET", "/api/v2/orders?cursor=!!!not-a-cursor!!!")
    check("invalid cursor -> 400", st == 400 and err_code(b) == "invalid_cursor", f"{st} {b}")

    for bad in ("0", "-1", "abc"):
        st, _, b = c.req("GET", f"/api/v2/orders?limit={bad}")
        check(f"invalid limit={bad} -> 400", st == 400 and err_code(b) == "invalid_limit", f"{st} {b}")

    st, _, b = c.req("GET", "/api/v2/orders?limit=100000")
    check("oversized limit clamped, still 200",
          st == 200 and len(b["items"]) <= 100, f"{st} n={len(b.get('items', []))}")

    st, _, b = c.req("GET", f"/api/v2/orders?user_id={u}&status=created&limit=100")
    check("status filter matches", st == 200 and len(b["items"]) >= 7
          and all(i["status"] == "created" for i in b["items"]), f"{st}")
    st, _, b = c.req("GET", f"/api/v2/orders?user_id={u}&status=shipped")
    check("status filter empty", st == 200 and b["items"] == [], f"{st} {b}")

    # per-client shaping on list
    st, _, b = c.req("GET", f"/api/v2/orders?user_id={u}&limit=1&client=mobile")
    check("mobile list slim fields",
          st == 200 and set(b["items"][0]) == {"id", "item", "quantity", "total_cents", "status"},
          f"{st} {b}")
    st, _, b = c.req("GET", f"/api/v2/orders?user_id={u}&limit=1&client=legacy")
    check("legacy list old field names",
          st == 200 and set(b["items"][0]) == {"order_id", "userId", "sku", "qty",
                                               "amount_cents", "state"}
          and b["items"][0]["order_id"] == created_ids[0], f"{st} {b}")
    st, _, b = c.req("GET", f"/api/v2/orders?user_id={u}&limit=1",
                     headers={"X-Client": "mobile"})
    check("X-Client header shaping",
          st == 200 and "user_id" not in b["items"][0], f"{st} {b}")
    st, _, b = c.req("GET", f"/api/v2/orders?user_id={u}&limit=1&client=desktop",
                     headers={"X-Client": "mobile"})
    check("query client wins over header",
          st == 200 and "user_id" in b["items"][0], f"{st} {b}")

    # ---------- concurrency ----------
    conc_user = f"conc-{RUN}"
    def dup(_):
        return v2create(conc_user, f"conc-{RUN}", qty=1, total=10)
    with concurrent.futures.ThreadPoolExecutor(max_workers=20) as ex:
        outs = list(ex.map(dup, range(20)))
    codes = [o[0] for o in outs]
    cids = {o[2].get("id") for o in outs}
    check("20x concurrent same key -> one order",
          len(cids) == 1 and codes.count(201) == 1 and codes.count(200) == 19,
          f"codes={codes} ids={cids}")
    st, _, b = c.req("GET", f"/api/v2/orders?user_id={conc_user}&limit=100")
    check("concurrent duplicates stored once", st == 200 and len(b["items"]) == 1,
          f"{st} n={len(b.get('items', []))}")

    bulk_user = f"bulk-{RUN}"
    def distinct(i):
        return v2create(bulk_user, f"bulk-{RUN}-{i}", qty=1, total=i)
    t0 = time.time()
    with concurrent.futures.ThreadPoolExecutor(max_workers=25) as ex:
        outs = list(ex.map(distinct, range(50)))
    elapsed = time.time() - t0
    bids = {o[2].get("id") for o in outs}
    check("50x concurrent distinct keys all created fast",
          all(o[0] == 201 for o in outs) and len(bids) == 50 and elapsed < 10,
          f"elapsed={elapsed:.2f}s distinct={len(bids)}")


if __name__ == "__main__":
    sys.exit(main())
