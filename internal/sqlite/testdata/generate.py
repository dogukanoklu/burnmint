#!/usr/bin/env python3
"""Generate the databases used by the tests of this package."""
import os
import shutil
import sqlite3

os.chdir(os.path.dirname(os.path.abspath(__file__)))
for name in ("types.db", "edge.db", "wal.db", "wal.db-wal"):
    if os.path.exists(name):
        os.remove(name)

con = sqlite3.connect("types.db")
con.execute("PRAGMA page_size=512")
con.execute("CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT, score REAL, data BLOB)")
for i in range(1, 301):
    if i == 299:
        con.execute("ALTER TABLE items ADD COLUMN added INTEGER")
    row = (i, "näme", i + 0.5, bytes([i & 255]) * (i * 10))
    if i < 299:
        con.execute("INSERT INTO items VALUES (?,?,?,?)", row)
    else:
        con.execute("INSERT INTO items VALUES (?,?,?,?,?)", (*row, -i * 10**12))
con.commit()
con.close()

con = sqlite3.connect("edge.db")
con.execute("PRAGMA page_size=512")
con.execute("CREATE TABLE empty (idx INTEGER PRIMARY KEY, x)")
con.execute("CREATE TABLE keyed (x, idx integer NOT NULL PRIMARY KEY)")
con.execute("CREATE TABLE separate (`idx` integer, x, PRIMARY KEY (`idx`))")
con.execute("""CREATE TABLE commented (
    idx integer PRIMARY KEY, -- the agent's position, from 0
    y int, /* a, b */
    x)""")
con.execute("CREATE TABLE plain (idx integer, x)")
con.execute("CREATE TABLE unordered (idx integer PRIMARY KEY, x) WITHOUT ROWID")
for table in ("keyed", "separate", "commented", "plain", "unordered"):
    con.execute(f"INSERT INTO {table} (idx, x) VALUES (7, 'seven')")
con.execute("CREATE TABLE numbers (n)")
for shift in (0, 7, 15, 23, 31, 47, 63):  # the limits of each storage size
    con.execute("INSERT INTO numbers VALUES (?)", (2**shift - 1,))
    con.execute("INSERT INTO numbers VALUES (?)", (-2**shift,))
con.execute("CREATE TABLE loose (n INTEGER, r REAL, t TEXT, b BLOB)")
con.execute("INSERT INTO loose VALUES ('text', 5.0, x'ff00', 1.5)")
con.commit()
con.close()

con = sqlite3.connect("live.tmp", isolation_level=None)
con.execute("PRAGMA page_size=512")
con.execute("PRAGMA journal_mode=WAL")
con.execute("PRAGMA wal_autocheckpoint=0")
con.execute("CREATE TABLE t (x)")
con.execute("INSERT INTO t VALUES (0)")
con.execute("PRAGMA wal_checkpoint(TRUNCATE)")
for x in range(1, 4):
    con.execute("INSERT INTO t VALUES (?)", (x,))
shutil.copy("live.tmp", "wal.db")
shutil.copy("live.tmp-wal", "wal.db-wal")
con.close()
os.remove("live.tmp")
