"""Apply panel-owned listeners without replacing the existing private listener."""

import copy
import json
import os
import subprocess as sp
import sys

BASE = "/etc/vp-fast/server.json"
DIR = "/etc/vpanel-routes"
UNIT = "vpanel-routes.service"


def config(template, rows, compatibility=None):
    inbounds = []
    if compatibility:
        template_in, local = compatibility
        for row in rows:
            port = row["source_port"]
            upstream = local.get(port)
            if not upstream:
                raise ValueError("source listener missing")
            ids = [client["id"] for client in upstream["settings"]["clients"]]
            reality = upstream["streamSettings"]["realitySettings"]
            if (
                row["source_uuid"] not in ids
                or row["sid"] not in reality["shortIds"]
                or row["sni"] not in reality["serverNames"]
            ):
                raise ValueError("stale source listener")
            item = copy.deepcopy(template_in)
            item.update(
                tag="local" + str(port),
                listen_port=row["compat_port"],
                users=[dict(uuid=row["source_uuid"], flow=row["flow"])],
            )
            item["tls"]["server_name"] = row["sni"]
            item["tls"]["reality"].update(
                private_key=reality["privateKey"], short_id=[row["sid"]]
            )
            inbounds.append(item)

    inbound = copy.deepcopy(template["inbounds"][0])
    inbound.update(listen_port=PORT, users=[])
    outbound = template["outbounds"][0]
    rules = copy.deepcopy(template["route"]["rules"])
    outbounds = []
    for row in rows:
        tag = "p" + str(int(row["id"]))
        user = dict(name=tag, password=row["password"])
        if inbound["type"] == "tuic":
            user["uuid"] = row["uuid"]
        inbound["users"].append(user)
        target = copy.deepcopy(outbound)
        target.update(
            tag=tag,
            server="127.0.0.1",
            server_port=int(row["source_port"]),
            uuid=row["source_uuid"],
            flow=row["flow"],
        )
        target["tls"]["server_name"] = row["sni"]
        target["tls"]["reality"].update(public_key=row["pbk"], short_id=row["sid"])
        outbounds.append(target)
        if compatibility:
            rules.append(
                dict(
                    inbound=["local" + str(row["source_port"])],
                    action="route",
                    outbound=tag,
                )
            )
        rules.append(dict(auth_user=[tag], action="route", outbound=tag))
    rules.append(dict(action="reject"))
    return dict(
        log=template["log"],
        inbounds=[inbound] + inbounds,
        outbounds=outbounds,
        route=dict(rules=rules),
    )


def install(job):
    rows = job["rows"]
    dest = DIR + "/server.json"
    old = open(dest, "rb").read() if os.path.exists(dest) else None
    old_ports = (
        {
            int(i["tag"][5:]): i["listen_port"]
            for i in json.loads(old)["inbounds"]
            if i.get("tag", "").startswith("local")
        }
        if old
        else {}
    )
    if not rows:
        if old:
            for src, dst in old_ports.items():
                redirect(src, dst, True)
            sp.check_call(["systemctl", "stop", UNIT])
            stop_network()
            if job["clamp"]:
                firewall(job["ports"], True, [])
                stop_network()
            os.unlink(dest)
        return
    with open(BASE) as f:
        template = json.load(f)
    if template["inbounds"][0]["type"] != job["protocol"]:
        raise ValueError("listener type mismatch")
    executable = (
        "/usr/local/bin/vp-fast"
        if os.path.isfile("/usr/local/bin/vp-fast")
        else "/opt/vp-fast"
    )
    group = os.stat(BASE).st_gid
    uid = (
        int(sp.check_output(["id", "-u", "vpfast"]))
        if executable.startswith("/usr/")
        else group
    )
    os.makedirs(DIR, mode=0o750, exist_ok=True)
    os.chown(DIR, 0, group)
    compat = None
    mappings = {}
    if job["clamp"]:
        import socket

        with open("/etc/vp-compat/server.json") as f:
            template_in = json.load(f)["inbounds"][0]
        with open("/usr/local/etc/xray/config.json") as f:
            local = {
                int(i["port"]): i
                for i in json.load(f)["inbounds"]
                if i.get("protocol") == "vless"
            }
        compat = (template_in, local)
        used = set(old_ports.values()) | set(local.keys())
        for row in rows:
            src = row["source_port"]
            target = old_ports.get(src)
            if not target:
                for port in range(39200, 40200):
                    if port in used:
                        continue
                    with socket.socket(socket.AF_INET6) as sock:
                        try:
                            sock.bind(("::", port))
                        except OSError:
                            continue
                    target = port
                    used.add(target)
                    break
            if not target:
                raise ValueError("no free local port")
            row["compat_port"] = target
            mappings[src] = target
    data = json.dumps(config(template, rows, compat), sort_keys=True).encode()
    # Install a self-contained hook from the same bundled source. It needs
    # no SSH credentials or account secrets and runs after each boot/restart.
    hook = DIR + "/network.py"
    net = NETWORK_SOURCE
    ports = [int(p) for p in job["ports"]]
    net += (
        "\nif sys.argv[1]=='stop': stop_network()\nelse: start_network(%r,%r,%r)\n"
        % (ports, bool(job["clamp"]), mappings)
    )
    if not os.path.exists(hook) or open(hook).read() != net:
        with open(hook + ".new", "w") as f:
            f.write(net)
        os.replace(hook + ".new", hook)
    service = """[Unit]
Description=V Panel account routes
After=network-online.target
ConditionPathExists={dest}
[Service]
PermissionsStartOnly=true
ExecStartPost=/usr/bin/python3 /etc/vpanel-routes/network.py start
ExecStopPost=/usr/bin/python3 /etc/vpanel-routes/network.py stop
User={uid}
Group={gid}
ExecStart={exe} run -c {dest}
Restart=on-failure
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=full
[Install]
WantedBy=multi-user.target
""".format(uid=uid, gid=group, exe=executable, dest=dest)
    unit_dir = (
        "/usr/local/lib/systemd/system/"
        if executable.startswith("/opt/")
        else "/etc/systemd/system/"
    )
    if executable.startswith("/opt/"):
        service = service.replace(
            f"User={uid}\nGroup={group}\nExecStart=",
            f"ExecStart=/usr/bin/setpriv --reuid={uid} --regid={group} --clear-groups ",
        )
    unit_file = unit_dir + UNIT
    unit_changed = not os.path.exists(unit_file) or open(unit_file).read() != service
    if unit_changed:
        with open(unit_file, "w") as f:
            f.write(service)
        sp.check_call(["systemctl", "daemon-reload"])
    if old != data:
        tmp = dest + ".new.json"
        with open(tmp, "wb") as f:
            os.fchmod(f.fileno(), 0o640)
            os.fchown(f.fileno(), 0, group)
            f.write(data)
        sp.check_call([executable, "check", "-c", tmp], stdout=sp.DEVNULL)
        os.replace(tmp, dest)
    for src, old_target in old_ports.items():
        if src not in mappings:
            redirect(src, old_target, True)
    if unit_dir.startswith("/usr/local"):
        path = unit_dir + "multi-user.target.wants/" + UNIT
        if not os.path.lexists(path):
            os.symlink("../" + UNIT, path)
            sp.check_call(["systemctl", "daemon-reload"])
    elif sp.call(["systemctl", "is-enabled", "--quiet", UNIT]):
        sp.check_call(["systemctl", "enable", UNIT])
    if (
        old != data
        or unit_changed
        or sp.call(["systemctl", "is-active", "--quiet", UNIT])
    ):
        sp.check_call(["systemctl", "restart", UNIT])
        import time

        time.sleep(1)
        sp.check_call(["systemctl", "is-active", "--quiet", UNIT])
    else:
        start_network(ports, job["clamp"], mappings)


if __name__ == "__main__":
    install(json.load(sys.stdin))
