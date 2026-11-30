#!/usr/bin/env python3
"""Breaks the code one line at a time and requires the unit tests to fail.

Usage: mutate.py <repo root> <receipt path>
Mutants: every `return` of a websocket message `Key()` and every row of mutations.tsv
(`<file>\t<text to find, once in the file>\t<replacement>`).
Prints one finding per surviving mutant as `<check>\t<file>:<line>\t<message>`.
Exit codes: 0 every mutant killed, 1 survivors, 2 a mutant could not run.
"""
import json
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

KEY_FILE = "ws_types_subscriptable.go"
KEY_RE = re.compile(r"^func \((?:\w+ )?(\w+)\) Key\(\) string \{.*?^\}", re.M | re.S)
TEST_TIMEOUT = 600


def key_mutants(root):
    text = (root / KEY_FILE).read_text()
    for m in KEY_RE.finditer(text):
        for r in re.finditer(r"^(\s*)return (.+)$", m.group(0), re.M):
            if r.group(2) == '""':
                continue
            start = m.start() + r.start()
            end = m.start() + r.end()
            line = text.count("\n", 0, start) + 1
            mutated = text[:start] + r.group(1) + 'return "mutated"' + text[end:]
            yield "ws-key-unguarded", KEY_FILE, line, f"{m.group(1)}.Key can return a wrong key and every test still passes, no test proves the message reaches its callback", mutated


def table_mutants(root, table):
    for n, row in enumerate(table.read_text().splitlines(), 1):
        if not row or row.startswith("#"):
            continue
        name, find, replace = row.split("\t")
        text = (root / name).read_text()
        if text.count(find) != 1:
            raise RuntimeError(f"mutations.tsv:{n}: `{find}` occurs {text.count(find)} times in {name}, expected 1")
        line = text.count("\n", 0, text.index(find)) + 1
        yield "mutant-survived", name, line, f"`{find}` can become `{replace}` and every test still passes", text.replace(find, replace)


def run_mutant(root, name, mutated, backup_dir):
    target = root / name
    backup = Path(backup_dir) / name
    shutil.copy2(target, backup)
    try:
        target.write_text(mutated)
        res = subprocess.run(
            ["go", "test", "-count=1", "."], cwd=root, capture_output=True, text=True, timeout=TEST_TIMEOUT
        )
    finally:
        shutil.copy2(backup, target)
    if subprocess.run(["git", "diff", "--quiet", "--", name], cwd=root).returncode != 0:
        raise RuntimeError(f"{name} differs from HEAD after the restore")
    return res.returncode


def main():
    if len(sys.argv) != 3:
        print(__doc__, file=sys.stderr)
        return 2
    root, receipt = Path(sys.argv[1]), Path(sys.argv[2])
    findings, results = [], []
    try:
        mutants = list(key_mutants(root)) + list(table_mutants(root, Path(__file__).with_name("mutations.tsv")))
        dirty = subprocess.run(
            ["git", "status", "--porcelain", "--"] + sorted({m[1] for m in mutants}),
            cwd=root, capture_output=True, text=True,
        ).stdout.strip()
        if dirty:
            raise RuntimeError(f"refusing to mutate files with uncommitted changes:\n{dirty}")
        with tempfile.TemporaryDirectory() as backup_dir:
            for check, name, line, message, mutated in mutants:
                code = run_mutant(root, name, mutated, backup_dir)
                results.append({"check": check, "file": name, "line": line, "test_exit_code": code, "killed": code != 0})
                if code == 0:
                    findings.append(f"{check}\t{name}:{line}\t{message}")
    except (OSError, RuntimeError, ValueError, subprocess.TimeoutExpired) as err:
        print(f"mutation run stopped: {err}", file=sys.stderr)
        return 2
    receipt.parent.mkdir(parents=True, exist_ok=True)
    receipt.write_text(json.dumps({"mutants": len(results), "survivors": len(findings), "results": results}, indent=2) + "\n")
    print(f"# findings: {len(findings)}")
    for line in findings:
        print(line)
    print("# examined")
    print(f"# mutants: {len(results)} run, {len(results) - len(findings)} killed")
    print(f"# receipt: {receipt}")
    return 1 if findings else 0


if __name__ == "__main__":
    sys.exit(main())
