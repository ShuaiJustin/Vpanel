import json
import runpy
import unittest
from pathlib import Path

import monitor

root = Path(__file__).resolve().parents[3] / "cmd/route-sync"
network = runpy.run_path(str(root / "network.py"))
node = runpy.run_path(str(root / "node.py"), init_globals=network)


class TestRoutes(unittest.TestCase):
    def test_owner_isolation_and_rotation(self):
        profile = dict(server="edge.example.com", type="tuic")
        template = dict(
            inbounds=[dict(type="tuic", users=["legacy"])],
            outbounds=[dict(tls=dict(reality={}))],
            route=dict(rules=[]),
            log={},
        )
        rows = []
        for uid in [1, 2]:
            record = dict(
                user_id=uid,
                node_id=3,
                port=10000 + uid,
                settings=json.dumps(dict(uuid=str(uid))),
            )
            r = monitor.route(record, profile, {})
            self.assertEqual(r, monitor.route(record, profile, r))
            self.assertNotEqual(
                r["password"],
                monitor.route(dict(record, user_id=55), profile, r)["password"],
            )
            rows.append(
                dict(r, id=uid, flow="vision", sni="example.com", pbk="key", sid="id")
            )
        out = node["config"](template, rows)
        self.assertEqual(template["inbounds"][0]["users"], ["legacy"])
        users = out["inbounds"][0]["users"]
        self.assertNotEqual(users[0]["password"], users[1]["password"])
        for i, user in enumerate(users):
            rule = out["route"]["rules"][i]
            target = out["outbounds"][i]
            self.assertEqual(rule["auth_user"], [user["name"]])
            self.assertEqual(rule["outbound"], target["tag"])
            self.assertEqual(target["uuid"], str(i + 1))
            self.assertEqual(target["server_port"], 10001 + i)
        self.assertEqual(out["route"]["rules"][-1], dict(action="reject"))
        with self.assertRaises(ValueError):
            node["config"](template, rows, ({}, {}))
