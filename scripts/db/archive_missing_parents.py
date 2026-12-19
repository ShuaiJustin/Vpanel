#!/usr/bin/env python3
"""Offline SQLite maintenance. Only insert explicitly reviewed, archived parents.
Compare every original business row with a read-only pre-deployment snapshot.
Run while the panel is stopped. No balances or deployment credentials are inferred.
"""
import argparse
import collections
import datetime
import hashlib
import json
import sqlite3
from pathlib import Path


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def manifest(db, users, nodes):
    specs = [
        ('orders', 'user_id', users, 'users'),
        ('balance_transactions', 'user_id', users, 'users'),
        ('gift_cards', 'redeemed_by', users, 'users'),
        ('node_operations', 'node_id', nodes, 'nodes'),
    ]
    result = {}
    for table, column, ids, _ in specs:
        marks = ','.join('?' for _ in ids)
        rows = db.execute(f'SELECT * FROM {table} WHERE {column} IN ({marks}) ORDER BY rowid', ids).fetchall()
        result[table] = (len(rows), hashlib.sha256(repr(rows).encode()).hexdigest())
    return result


def compare(db, expected):
    require(db.execute("PRAGMA foreign_key_check").fetchone() is None, 'foreign key check failed')
    require(db.execute('SELECT count(*) FROM users WHERE id IN (' + placeholders(users) +
                       ') AND deleted_at IS NOT NULL AND enabled=0 AND password=?',
                       users + ['!']).fetchone()[0] == len(users), 'archive user state')
    require(db.execute('SELECT count(*) FROM nodes WHERE id IN (' + placeholders(nodes) +
                       ") AND deleted_at IS NOT NULL AND status='archived' AND token IS NULL",
                       nodes).fetchone()[0] == len(nodes), 'archive node state')
    require(manifest(db, users, nodes) == expected, 'historical rows have changed')


def placeholders(ids):
    return ','.join('?' for _ in ids)


def repair(db, expected):
    violations = db.execute('PRAGMA foreign_key_check').fetchall()
    if not violations:
        compare(db, expected)
        return
    require(len(violations) == args.count, 'unexpected foreign key count')
    require(manifest(db, users, nodes) == expected, 'historical records changed since snapshot')
    require(sum(row[0] for row in expected.values()) == args.count, 'unexpected history count')
    for table, ids in [('users', users), ('nodes', nodes)]:
        require(not db.execute(f'SELECT 1 FROM {table} WHERE id IN ({placeholders(ids)})', ids).fetchone(),
                'parent already exists')
        if 'deleted_at' not in [r[1] for r in db.execute(f'PRAGMA table_info({table})')]:
            db.execute(f'ALTER TABLE {table} ADD COLUMN deleted_at datetime')
    now = datetime.datetime.now(datetime.timezone.utc).isoformat(' ', timespec='seconds')
    for i in users:
        db.execute("""INSERT INTO users
        (id,username,password,enabled,role,notify_email,notify_telegram,deleted_at,created_at,updated_at)
        VALUES(?,?,'!',0,'user',0,0,?,?,?)""", (i, 'archived-user-' + str(i), now, now, now))
    for i in nodes:
        db.execute("""INSERT INTO nodes
        (id,name,address,token,status,sync_status,deleted_at,created_at,updated_at)
        VALUES(?,?,'',NULL,'archived','archived',?,?,?)""", (i, 'archived-node-' + str(i), now, now, now))
    compare(db, expected)


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('database', type=Path)
    p.add_argument('baseline', type=Path)
    p.add_argument('--users', required=True, type=int, nargs='+')
    p.add_argument('--nodes', required=True, type=int, nargs='+')
    p.add_argument('--count', required=True, type=int)
    p.add_argument('--apply', action='store_true')
    args = p.parse_args()
    users, nodes = args.users, args.nodes
    require(not args.database.samefile(args.baseline), 'separate baseline required')
    require(all(i > 0 for i in users + nodes), 'invalid IDs')
    baseline = sqlite3.connect(args.baseline.resolve().as_uri() + '?mode=ro&immutable=1', uri=True)
    expected = manifest(baseline, users, nodes)
    baseline.close()
    db = sqlite3.connect(args.database.resolve().as_uri() + ('?mode=rw' if args.apply else '?mode=ro'), uri=True)
    db.execute('PRAGMA foreign_keys=ON')
    with db:
        if args.apply:
            db.execute('BEGIN IMMEDIATE')
            repair(db, expected)
        compare(db, expected)
    db.close()
    print('All historical rows identical, FK violations 0', {k: v[0] for k, v in expected.items()})
