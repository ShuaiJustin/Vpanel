import shlex
import subprocess as sp
import sys

PORT = 39186


def rule(binary, table, chain, args):
    command = [binary, "-w", "-t", table]
    if sp.call(command + ["-C", chain] + args, stderr=sp.DEVNULL):
        sp.check_call(command + ["-I", chain, "1"] + args)


def redirect(port, dest, remove=False):
    for binary in ("iptables", "ip6tables"):
        spec = ["-p", "tcp", "--dport", str(dest)]
        note = ["-m", "comment", "--comment", "vp-account-compat"]
        rules = [
            ("filter", "INPUT", spec + note + ["-j", "DROP"]),
            (
                "filter",
                "INPUT",
                spec
                + ["-m", "conntrack", "--ctorigdstport", str(port)]
                + note
                + ["-j", "ACCEPT"],
            ),
            (
                "nat",
                "PREROUTING",
                [
                    "-p",
                    "tcp",
                    "--dport",
                    str(port),
                    "-m",
                    "addrtype",
                    "--dst-type",
                    "LOCAL",
                ]
                + note
                + ["-j", "REDIRECT", "--to-ports", str(dest)],
            ),
        ]
        for table, chain, args in (reversed(rules) if remove else rules):
            if remove:
                sp.call(
                    [binary, "-w", "-t", table, "-D", chain] + args, stderr=sp.DEVNULL
                )
            else:
                rule(binary, table, chain, args)


def cleanup(binary, table, marker, keep=()):
    # Delete only rules owned by this service, retaining current MSS sets.
    cmd = [binary, "-w", "-t", table]
    for line in sp.check_output(cmd + ["-S"]).decode().splitlines():
        if marker not in line:
            continue
        parts = shlex.split(line)
        if (
            parts[:1] != ["-A"]
            or "--comment" not in parts
            or parts[parts.index("--comment") + 1] != marker
        ):
            continue
        if any(
            flag in parts and parts[parts.index(flag) + 1] == value
            for flag, value in keep
        ):
            continue
        sp.check_call(cmd + ["-D"] + parts[1:])


def stop_network():
    for binary in ("iptables", "ip6tables"):
        # Leave direct access to the private compatibility ports blocked.
        cleanup(binary, "nat", "vp-account-compat")
        cleanup(binary, "filter", "vpanel-routes")


def firewall(ports, clamp, extra_ports):
    for binary in ("iptables", "ip6tables"):
        rule(
            binary,
            "filter",
            "INPUT",
            [
                "-p",
                "udp",
                "--dport",
                str(PORT),
                "-m",
                "comment",
                "--comment",
                "vpanel-routes",
                "-j",
                "ACCEPT",
            ],
        )
    if not clamp:
        return
    keep = []
    for chain, flag, extra in [
        ("PREROUTING", "--dports", []),
        ("OUTPUT", "--sports", [39185] + extra_ports),
    ]:
        numbers = sorted(set(ports + extra))
        for i in range(0, len(numbers), 15):
            batch = ",".join(map(str, numbers[i : i + 15]))
            keep.append((flag, batch))
            rule(
                "ip6tables",
                "mangle",
                chain,
                [
                    "-p",
                    "tcp",
                    "-m",
                    "multiport",
                    flag,
                    batch,
                    "--tcp-flags",
                    "SYN,RST",
                    "SYN",
                    "-m",
                    "tcpmss",
                    "--mss",
                    "1201:65535",
                    "-m",
                    "comment",
                    "--comment",
                    "vpanel-vless-mss",
                    "-j",
                    "TCPMSS",
                    "--set-mss",
                    "1200",
                ],
            )
    cleanup("ip6tables", "mangle", "vpanel-vless-mss", keep)


def start_network(ports, clamp, mappings):
    firewall(ports, clamp, list(mappings.values()))
    for src, target in mappings.items():
        redirect(src, target)
