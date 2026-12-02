#!/usr/bin/env python3
"""Static checks for the failure classes this repository has shipped.

Usage: checks.py <repo root>
Prints one finding per line as `<check>\t<file>:<line>\t<message>`.
Exit codes: 0 no findings, 1 findings, 2 a check could not run.
"""
import re
import shutil
import subprocess
import sys
from pathlib import Path

TMP_DIR = ".hl-invariants-tmp"
FUNC_RE = re.compile(r"^func (?:\((\w+ )?\*?(\w+)\) )?(\w+)\(([^)]*)\)[^{]*\{\n(.*?)^\}", re.M | re.S)


class Checker:
    def __init__(self, root):
        self.root = root
        self.findings = []
        self.examined = []

    def flag(self, check, path, line, message):
        self.findings.append(f"{check}\t{path}:{line}\t{message}")

    def library_files(self):
        return sorted(
            p for p in self.root.glob("*.go")
            if not p.name.endswith("_test.go") and not p.name.endswith("_easyjson.go")
        )

    def funcs(self, name):
        text = (self.root / name).read_text()
        for m in FUNC_RE.finditer(text):
            line = text.count("\n", 0, m.start()) + 1
            yield m.group(2), m.group(3), m.group(4), m.group(5), line

    def check_panics(self):
        files = self.library_files()
        self.examined.append(f"panic-in-library: {len(files)} library files")
        for path in files:
            for n, text in enumerate(path.read_text().splitlines(), 1):
                if re.search(r"\b(panic|log\.Fatal\w*|os\.Exit)\(", text) and not text.lstrip().startswith("//"):
                    self.flag("panic-in-library", path.name, n, "library code panics or exits the process, return an error")

    def check_sign_bypass(self):
        files = [p for p in self.library_files() if p.name.startswith("exchange_")]
        self.examined.append(f"sign-bypass: {len(files)} exchange files")
        for path in files:
            for n, text in enumerate(path.read_text().splitlines(), 1):
                if "e.privateKey" in text:
                    self.flag("sign-bypass", path.name, n, "reads e.privateKey directly, which ignores an injected signer")

    def check_ws_delivery_tests(self):
        tests = "\n".join(p.read_text() for p in self.root.glob("*_test.go"))
        subs = sorted(self.root.glob("ws_sub_*.go"))
        self.examined.append(f"ws-untested-subscription: {len(subs)} subscription files")
        for path in subs:
            methods = [
                (name, line) for recv, name, _, _, line in self.funcs(path.name)
                if recv == "WebsocketClient" and name[0].isupper()
            ]
            if not methods:
                self.flag("ws-untested-subscription", path.name, 1, "no exported WebsocketClient method found")
            for name, line in methods:
                if not re.search(rf"\bclient\.{name}\(", tests):
                    self.flag("ws-untested-subscription", path.name, line, f"{name} is never called from a test, so nothing proves its callback runs")

    def check_ws_keys(self):
        names = []
        for _, name, params, body, line in self.funcs("ws_utils.go"):
            if not re.fullmatch(r"key[A-Z]\w*", name) or name in ("keyUser", "keyUserDex"):
                continue
            names.append(name)
            if re.search(r"(^|,\s*)_ ", params):
                self.flag("ws-key-ignores-param", "ws_utils.go", line, f"{name} drops a parameter, two subscriptions that differ in it share callbacks")
            if re.search(r"\buser\b", params) and not re.search(r"\bkeyUser(Dex)?\(", body):
                self.flag("ws-user-not-normalised", "ws_utils.go", line, f"{name} does not build its key with keyUser, a user address in mixed case never matches the lower case one of the message")
        keys = [
            f for name in ("ws_types_subscriptable.go", "ws_types_remote.go")
            for f in [(name, *g) for g in self.funcs(name)] if f[2] == "Key"
        ]
        self.examined.append(f"ws keys: {len(names)} key functions, {len(keys)} Key methods")
        for name, recv, _, _, body, line in keys:
            for value in re.findall(r"return (.+)", body):
                if value.strip() != '""' and not re.match(r"key[A-Z]\w*\(", value.strip()):
                    self.flag("ws-key-mismatch", name, line, f"{recv}.Key builds its key by hand, the subscription and the message must call the same key function")

    def check_golden_inputs(self):
        text = (self.root / "golden_test.go").read_text()
        m = re.search(r"^func goldenRows\(in goldenInputs\)[^{]*\{\n(.*?)^\}", text, re.M | re.S)
        if not m:
            raise RuntimeError("goldenRows(in goldenInputs) not found in golden_test.go")
        first = text.count("\n", 0, m.start(1)) + 1
        lines = m.group(1).splitlines()
        self.examined.append(f"golden-literal-input: {len(lines)} lines of goldenRows")
        for n, line in enumerate(lines, first):
            if re.search(r"0x[0-9a-fA-F]{32,}|\bgolden(Other|Token|Cloid)\b", line):
                self.flag("golden-literal-input", "golden_test.go", n, "a row writes an address, token or cloid itself, take it from goldenInputs so the live test also sends it in upper case")

    def check_readme(self):
        blocks = re.findall(r"^```go\n(.*?)^```", (self.root / "README.md").read_text(), re.M | re.S)
        programs = [b for b in blocks if re.search(r"^package main$", b, re.M)]
        self.examined.append(f"readme-block: {len(programs)} of {len(blocks)} go blocks are full programs")
        tmp = self.root / TMP_DIR
        if tmp.exists():
            raise RuntimeError(f"{tmp} already exists, remove it first")
        try:
            for i, block in enumerate(programs, 1):
                pkg = tmp / f"block{i}"
                pkg.mkdir(parents=True)
                (pkg / "main.go").write_text(block)
                res = subprocess.run(
                    ["go", "vet", f"./{TMP_DIR}/block{i}"], cwd=self.root, capture_output=True, text=True
                )
                if res.returncode != 0:
                    first = next((l for l in res.stderr.splitlines() if not l.startswith("#")), "go vet failed")
                    self.flag("readme-block", "README.md", 1, f"go block {i} does not vet: {first.strip()}")
        finally:
            shutil.rmtree(tmp, ignore_errors=True)


def main():
    if len(sys.argv) != 2:
        print(__doc__, file=sys.stderr)
        return 2
    checker = Checker(Path(sys.argv[1]))
    try:
        checker.check_panics()
        checker.check_sign_bypass()
        checker.check_ws_delivery_tests()
        checker.check_ws_keys()
        checker.check_golden_inputs()
        checker.check_readme()
    except (OSError, RuntimeError) as err:
        print(f"check could not run: {err}", file=sys.stderr)
        return 2
    print(f"# findings: {len(checker.findings)}")
    for line in checker.findings:
        print(line)
    print("# examined")
    for line in checker.examined:
        print(f"# {line}")
    return 1 if checker.findings else 0


if __name__ == "__main__":
    sys.exit(main())
