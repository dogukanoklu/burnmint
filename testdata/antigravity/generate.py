#!/usr/bin/env python3
"""Generate the mock Antigravity conversations in this folder.

All content is invented. The tables and protobuf fields follow
internal/provider/antigravity/FORMAT.md. The content is reproducible; only the
write-ahead log contains random salts. Needs only the Python standard library:

    python testdata/antigravity/generate.py
"""
import json
import random
import shutil
import sqlite3
import uuid
from datetime import datetime, timedelta, timezone
from pathlib import Path

HERE = Path(__file__).resolve().parent
RNG = random.Random(20261228)

CHECKPOINT, USER_INPUT, PLANNER_RESPONSE, TOOL = 23, 14, 15, 5

# label, response model, model_enum
MODELS = {
    "pro": ("Gemini 3.1 Pro (High)", "gemini-pro-default", "MODEL_PLACEHOLDER_M16"),
    "pro-unlabeled": (None, "gemini-pro-default", "MODEL_PLACEHOLDER_M16"),
    "flash": ("Gemini 3.8 Flash (Medium)", "gemini-3.8-flash", "MODEL_PLACEHOLDER_M319"),
    "sonnet": ("Claude Sonnet 4.6", "claude-sonnet-4-6", "MODEL_PLACEHOLDER_M35"),
    # Has no published API price, so its cost must show as partial.
    "old-flash": ("Gemini 3.5 Flash", "gemini-3-flash-a", "MODEL_PLACEHOLDER_M84"),
}
TOOLS = {
    "view_file": 30, "run_command": 22, "replace_file_content": 14, "grep_search": 12,
    "write_to_file": 7, "list_dir": 6, "browser_subagent": 4, "search_web": 3, "read_url_content": 2,
}

# app, workspace, start (UTC), calls, models in order of use, first context
CONVERSATIONS = [
    ("antigravity", "/home/dev/orbit-dashboard", "2026-11-12T08:10", 46, ["pro"], 14_000),
    ("antigravity", "/home/dev/orbit-dashboard", "2026-11-13T13:40", 28, ["flash"], 11_000),
    ("antigravity-cli", "/home/dev/tide-api", "2026-11-17T19:05", 34, ["flash", "sonnet"], 12_500),
    ("antigravity", "/home/dev/orbit-dashboard", "2026-11-20T09:30", 88, ["pro"], 21_000),
    ("antigravity-ide", "/home/dev/lumen-mobile", "2026-11-24T11:15", 52, ["pro", "flash"], 16_000),
    ("antigravity-cli", "/home/dev/tide-api", "2026-11-26T20:45", 19, ["old-flash"], 9_500),
    ("antigravity", "/home/dev/lumen-mobile", "2026-12-02T07:50", 41, ["flash"], 13_000),
    ("antigravity", "/home/dev/orbit-dashboard", "2026-12-05T14:20", 63, ["sonnet"], 18_000),
    ("antigravity-ide", "/home/dev/field-notes", "2026-12-09T16:00", 23, ["pro-unlabeled"], 10_000),
    ("antigravity", "/home/dev/tide-api", "2026-12-14T10:05", 71, ["flash", "pro"], 15_000),
    ("antigravity-cli", "/home/dev/orbit-dashboard", "2026-12-18T18:30", 37, ["flash"], 12_000),
    ("antigravity", "/home/dev/lumen-mobile", "2026-12-22T09:00", 58, ["pro", "sonnet"], 17_000),
    ("antigravity", "/home/dev/tide-api", "2026-12-27T12:10", 31, ["flash"], 13_500),
]


def varint(n):
    out = bytearray()
    while n > 0x7F:
        out.append(n & 0x7F | 0x80)
        n >>= 7
    out.append(n)
    return bytes(out)


def field(number, value):
    """Encode an int, a string, or a nested message. None yields nothing."""
    if value is None:
        return b""
    if isinstance(value, int):
        return varint(number << 3) + varint(value)
    if isinstance(value, str):
        value = value.encode()
    return varint(number << 3 | 2) + varint(len(value)) + value


def timestamp(at):
    return field(1, int(at.timestamp())) + field(2, at.microsecond * 1000)


def usage(enum, fresh, cached, thinking, response, response_id):
    return (field(1, enum) + field(2, fresh) + field(3, thinking + response)
            + (field(5, cached) if cached else b"") + field(6, 24)
            + (field(9, thinking) if thinking else b"") + field(10, response) + field(11, response_id))


def new_id():
    return str(uuid.UUID(int=RNG.getrandbits(128), version=4))


def create(path):
    path.parent.mkdir(parents=True, exist_ok=True)
    con = sqlite3.connect(path)
    con.execute("PRAGMA journal_mode=WAL")
    con.execute("CREATE TABLE trajectory_metadata_blob (id text PRIMARY KEY DEFAULT 'main', data blob)")
    con.execute("CREATE TABLE steps (idx integer PRIMARY KEY, step_type integer NOT NULL DEFAULT 0,"
                " status integer NOT NULL DEFAULT 0, metadata blob, step_payload blob)")
    con.execute("CREATE TABLE gen_metadata (idx integer PRIMARY KEY, data blob, size integer NOT NULL DEFAULT 0)")
    return con


def write_conversation(con, workspace, start, calls, models, context):
    """Fill a conversation. The context grows until a compaction shrinks it."""
    uri = f"file://{workspace}"
    con.execute("INSERT INTO trajectory_metadata_blob (data) VALUES (?)",
                (field(1, field(1, uri) + field(2, uri) + field(4, "main")) + field(7, uri),))
    at, index = start, 0
    cached = 0

    def add_step(kind, metadata, payload=b""):
        nonlocal index
        con.execute("INSERT INTO steps (idx, step_type, status, metadata, step_payload) VALUES (?,?,3,?,?)",
                    (index, kind, metadata, payload))
        index += 1
        return index - 1

    for n in range(calls):
        label, response_model, enum = MODELS[models[n * len(models) // calls]]
        if n % 9 == 0:
            at += timedelta(minutes=RNG.choice([2, 4, 7, 12]))
            add_step(USER_INPUT, field(1, timestamp(at)), field(19, field(2, "redacted")))
        if context > 230_000:  # summarize and continue with a short context
            at += timedelta(seconds=35)
            stats = usage(1016, context - cached, cached, 0, 5_200, new_id())
            add_step(CHECKPOINT, field(1, timestamp(at)) + field(9, stats) + field(24, field(20, label)))
            context, cached = 26_000, 0
        at += timedelta(seconds=RNG.randint(8, 75))
        if n % 17 == 16:  # a pause after which the cache has expired
            at += timedelta(minutes=95)
            cached = 0
        thinking = 0 if response_model.startswith("claude") else RNG.randint(80, 1_900)
        response = RNG.randint(60, 1_400)
        stats = usage(1016, context - cached, cached, thinking, response, new_id())

        call_steps = [add_step(PLANNER_RESPONSE, field(1, timestamp(at)) + field(9, stats))]
        for _ in range(RNG.choices([0, 1, 2, 3], [15, 55, 20, 10])[0]):
            name = RNG.choices(list(TOOLS), list(TOOLS.values()))[0]
            tool = field(1, new_id()[:8]) + field(2, name) + field(3, "{}")
            call_steps.append(add_step(TOOL, field(1, timestamp(at + timedelta(seconds=3))) + field(4, tool)))

        chat = field(4, stats)
        if label:  # versions that omit the label also omit the time
            chat += field(9, field(4, timestamp(at)))
        chat += field(19, response_model) + field(20, field(1, "model_enum") + field(2, enum)) + field(21, label)
        data = field(1, chat) + field(2, b"".join(map(varint, call_steps))) + field(4, new_id())
        con.execute("INSERT INTO gen_metadata (idx, data, size) VALUES (?,?,?)", (n, data, len(data)))
        cached = context // 1024 * 1024
        context += response + RNG.randint(600, 7_800)
    return at


def main():
    for app in HERE.glob("antigravity*"):
        shutil.rmtree(app)
    summaries = {}
    for number, (app, workspace, start, *rest) in enumerate(CONVERSATIONS):
        identifier = new_id()
        path = HERE / app / "conversations" / f"{identifier}.db"
        con = create(path)
        begin = datetime.fromisoformat(start).replace(tzinfo=timezone.utc)
        if number == len(CONVERSATIONS) - 1:
            # An open conversation, whose latest changes are only in the log.
            con.execute("PRAGMA wal_autocheckpoint=0")
            con.commit()
            con.execute("PRAGMA wal_checkpoint(TRUNCATE)")
            end = write_conversation(con, workspace, begin, *rest)
            con.commit()
            live = path.with_suffix(".tmp")
            shutil.copy(path, live)
            shutil.copy(f"{path}-wal", f"{path}-keep")
            con.close()
            live.replace(path)
            Path(f"{path}-keep").replace(f"{path}-wal")
        else:
            end = write_conversation(con, workspace, begin, *rest)
            con.commit()
            con.execute("PRAGMA wal_checkpoint(TRUNCATE)")
            con.close()
        summaries.setdefault(app, []).append((identifier, f"Mock conversation {number + 1}", workspace, end))
        if number == 0:  # the IDE keeps a copy of a conversation of the app
            copy = HERE / "antigravity-ide" / "conversations" / path.name
            copy.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(path, copy)

    for app, rows in summaries.items():
        con = sqlite3.connect(HERE / app / "conversation_summaries.db")
        con.execute("CREATE TABLE conversation_summaries (conversation_id text PRIMARY KEY, title text NOT NULL DEFAULT '',"
                    " workspace_uris text NOT NULL DEFAULT '', last_modified_time text)")
        con.executemany("INSERT INTO conversation_summaries VALUES (?,?,?,?)",
                        [(i, t, json.dumps([f"file://{w}"]), e.isoformat()) for i, t, w, e in rows])
        con.commit()
        con.close()
    # Older versions encrypt conversations. The adapter ignores such files.
    (HERE / "antigravity" / "conversations" / f"{new_id()}.pb").write_bytes(RNG.randbytes(256))


if __name__ == "__main__":
    main()
