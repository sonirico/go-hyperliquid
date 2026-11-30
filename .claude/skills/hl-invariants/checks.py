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
                if re.search(r"\bpanic\(", text) and not text.lstrip().startswith("//"):
                    self.flag("panic-in-library", path.name, n, "library code panics, return an error")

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
                if not re.search(rf"\.{name}\(", tests):
                    self.flag("ws-untested-subscription", path.name, line, f"{name} is never called from a test, so nothing proves its callback runs")

    def check_ws_keys(self):
        key_funcs = {}
        users = []
        for _, name, params, body, line in self.funcs("ws_utils.go"):
            if not name.startswith("key") or name == "key":
                continue
            m = re.search(r"key\((Channel\w+)", body)
            if not m:
                continue
            key_funcs[m.group(1)] = (name, bool(re.search(r"key\(Channel\w+,", body)))
            if re.search(r"(^|,\s*)_ ", params):
                self.flag("ws-key-ignores-param", "ws_utils.go", line, f"{name} drops a parameter, two subscriptions that differ in it share callbacks")
            if re.search(r"\buser string", params) and "ToLower" not in body:
                users.append(name)
        self.examined.append(f"ws keys: {len(key_funcs)} key functions")
        if users:
            self.flag("ws-user-not-normalised", "ws_utils.go", 1, f"{len(users)} key functions use the user address as given, the server answers in lower case: {', '.join(users)}")
        messages = [f for f in self.funcs("ws_types_subscriptable.go") if f[1] == "Key"]
        receivers = {f[0] for f in messages}
        for recv, name, _, body, line in messages:
            if recv + "Message" in receivers:
                continue
            returns = re.findall(r"return (.+)", body)
            bare = [r for r in returns if re.fullmatch(r"Channel\w+", r.strip())]
            for channel in bare:
                func = key_funcs.get(channel.strip())
                if func and func[1]:
                    self.flag("ws-key-mismatch", "ws_types_subscriptable.go", line, f"{recv}.Key returns the bare channel but {func[0]} adds parameters, the message never reaches its subscriber")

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
