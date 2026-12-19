"""Periodic protocol checks and provisioning on the Docker host. Requires mihomo."""

import datetime
import json
import os
import secrets
import socket
import sqlite3
import subprocess as sp
import tempfile
import time
import uuid
import concurrent.futures as pool
from pathlib import Path

BASE = Path("/var/lib/docker/volumes")
DATA = BASE / "v-panel-data/_data"
CONF = BASE / "v-panel-config/_data"
MANAGED = CONF / "account-routes.json"
REPORT = DATA / "protocol-health.json"
SYNC = "/usr/local/lib/vpanel/route-sync"


def load(file):
    return json.loads(file.read_text()) if file.exists() else {}


def save(file, obj):
    with tempfile.NamedTemporaryFile("w", dir=file.parent, delete=False) as f:
        json.dump(obj, f)
        os.fchmod(f.fileno(), 0o600)
        os.fchown(f.fileno(), file.parent.stat().st_uid, file.parent.stat().st_gid)
        f.flush()
        os.fsync(f.fileno())
    os.replace(f.name, file)


def route(row, profile, previous):
    settings = json.loads(row["settings"])
    route = dict(
        user_id=row["user_id"],
        node_id=row["node_id"],
        server=profile["server"],
        type=profile["type"],
        port=39186,
        source_uuid=settings["uuid"],
        source_port=row["port"],
    )
    if (
        all(previous.get(k) == v for k, v in route.items())
        and previous.get("password")
        and previous.get("uuid")
    ):
        return previous
    return dict(route, password=secrets.token_urlsafe(32), uuid=str(uuid.uuid4()))


def eligible(db, node_id):
    return db.execute(
        """SELECT p.id,p.user_id,p.node_id,p.port,p.settings,p.remark,u.role
       FROM proxies p JOIN users u ON p.user_id=u.id
       WHERE p.node_id=? AND p.enabled AND u.enabled AND p.protocol='vless'
       AND CASE WHEN json_valid(p.settings) THEN json_extract(p.settings,'$.security')='reality'
       AND json_extract(p.settings,'$.uuid')!='' AND json_extract(p.settings,'$.pbk')!=''
       AND json_extract(p.settings,'$.sid') IS NOT NULL AND json_extract(p.settings,'$.sni')!=''
       AND json_extract(p.settings,'$.flow') IS NOT NULL ELSE 0 END
       AND (u.role='admin' OR (u.role='user' AND
         (datetime(u.expires_at)>datetime('now') OR (u.expires_at IS NULL AND u.traffic_limit>0))
         AND (u.traffic_limit<=0 OR u.traffic_used<u.traffic_limit)
         AND NOT EXISTS (SELECT 1 FROM subscription_pauses s WHERE s.user_id=u.id AND s.resumed_at IS NULL)))
       ORDER BY p.id""",
        (node_id,),
    ).fetchall()


def sync(node, rows, profile, original, managed):
    node_id = node["id"]
    desired, accounts = {}, []
    for row in rows:
        key = str(row["id"])
        if (
            key in original
            or row["role"] != "user"
            or row["remark"] not in ("auto provisioned", "auto-provisioned")
        ):
            continue
        s = json.loads(row["settings"])
        server = s.get("external_host") or node["access_domain"] or node["address"]
        if server != profile["server"]:
            continue
        desired[key] = route(row, profile, managed.get(key, {}))
        accounts.append(
            dict(
                desired[key],
                id=row["id"],
                flow=s["flow"],
                sni=s["sni"],
                pbk=s["pbk"],
                sid=s["sid"],
            )
        )
    job = dict(
        protocol=profile["type"],
        rows=accounts,
        ports=[r["port"] for r in rows],
        clamp=profile.get("clamp", False),
    )
    sp.run([SYNC, str(node_id)], input=json.dumps(job).encode(), check=True, timeout=45)
    for key in list(managed):
        if managed[key]["node_id"] == node_id:
            del managed[key]
    managed.update(desired)
    save(MANAGED, managed)


def run(tests):
    configs = []
    listeners = []
    cases = []
    socks = []
    for tag, config in tests:
        s = socket.socket()
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
        socks.append(s)
        configs.append(dict(name=tag, **config))
        listeners.append(
            dict(name="l" + tag, type="socks", listen="127.0.0.1", port=port, proxy=tag)
        )
        cases.append((tag, port))
    with tempfile.TemporaryDirectory(dir="/dev/shm") as wd:
        path = wd + "/config.yaml"
        with open(path, "w") as file:
            json.dump(
                dict(listeners=listeners, proxies=configs, rules=["MATCH,REJECT"]), file
            )
        for s in socks:
            s.close()
        proc = sp.Popen(
            ["/usr/local/bin/mihomo", "-d", wd, "-f", path],
            stdout=sp.DEVNULL,
            stderr=sp.DEVNULL,
        )
        try:
            time.sleep(1)
            if proc.poll() is not None:
                raise RuntimeError("mihomo startup failed")

            def check(c):
                t, p = c
                res = sp.run(
                    [
                        "curl",
                        "-q",
                        "--noproxy",
                        "",
                        "-s",
                        "--max-time",
                        "9",
                        "--proxy",
                        "socks5h://127.0.0.1:" + str(p),
                        "-w",
                        "%{http_code} %{time_total}",
                        "-o",
                        "/dev/null",
                        "https://www.gstatic.com/generate_204",
                    ],
                    capture_output=True,
                    text=True,
                )
                status, s = res.stdout.split()
                return t, int(float(s) * 1000) if status == "204" else -1

            with pool.ThreadPoolExecutor(6) as ex:
                return dict(ex.map(check, cases))
        finally:
            proc.terminate()
            proc.wait()


def vless(ip, p, z):
    return dict(
        type="vless",
        server=ip,
        port=p,
        uuid=z["uuid"],
        flow=z["flow"],
        tls=True,
        servername=z["sni"],
        **{
            "client-fingerprint": "chrome",
            "reality-opts": {"public-key": z["pbk"], "short-id": z["sid"]},
        },
    )


def quic(ip, d):
    proxy = dict(
        type=d["type"],
        server=ip,
        port=d["port"],
        password=d["password"],
        sni=d["server"],
        alpn=["h3"],
        udp=True,
    )
    if d["type"] == "tuic":
        proxy["uuid"] = d["uuid"]
        proxy["congestion-controller"] = "bbr"
    return proxy


def main():
    db = sqlite3.connect(f"file:{DATA}/v.db?mode=ro", uri=True)
    db.row_factory = sqlite3.Row
    original = load(CONF / "shadowrocket-routes.json")
    managed = load(MANAGED)
    checks, report = [], {}
    sync_errors = []
    for key, profile in load(Path("/etc/vpanel-routes.json")).items():
        node = db.execute(
            "SELECT * FROM nodes WHERE id=? AND status='online' AND sync_status='synced'",
            (int(key),),
        ).fetchone()
        if not node:
            continue
        rows = eligible(db, node["id"])
        try:
            sync(node, rows, profile, original, managed)
        except (sp.SubprocessError, OSError, KeyError) as err:
            sync_errors.append(key)
            print("Account sync failed", key, type(err).__name__, flush=True)
        for row in rows:
            k = str(row["id"])
            settings = json.loads(row["settings"])
            primary = original.get(k, managed.get(k))
            if primary and (
                primary["user_id"],
                primary["node_id"],
                primary["source_port"],
                primary["source_uuid"],
            ) != (row["user_id"], row["node_id"], row["port"], settings["uuid"]):
                primary = None
            report[k] = dict(
                port=row["port"], node_id=node["id"], user_id=row["user_id"], samples={}
            )
            if not primary and row["remark"] in (
                "auto provisioned",
                "auto-provisioned",
            ):
                # Do not report full health if a managed protocol is missing.
                report[k]["primary"] = profile["type"]
            for fam, addr in [("4", profile["ipv4"]), ("6", node["ipv6_address"])]:
                if not addr:
                    continue
                checks.append((k + "v" + fam, vless(addr, row["port"], settings)))
                if primary:
                    report[k]["primary"] = primary["type"]
                    checks.append((k + "q" + fam, quic(addr, primary)))
    if not checks:
        save(REPORT, {})
        if sync_errors:
            raise SystemExit(1)
        return
    now = datetime.datetime.now(datetime.timezone.utc).isoformat()
    results = run(checks)
    retry = [c for c in checks if results[c[0]] < 0]
    if retry:
        results.update(run(retry))
    for tag, ms in results.items():
        item = report[tag[:-2]]
        item["samples"][tag[-2:]] = ms
        item["checked_at"] = now
    save(REPORT, report)
    print(
        "Checked",
        len(results),
        "retried",
        len(retry),
        "failed",
        [k for k, v in results.items() if v < 0],
    )

    if sync_errors:
        raise SystemExit(1)


if __name__ == "__main__":
    main()
