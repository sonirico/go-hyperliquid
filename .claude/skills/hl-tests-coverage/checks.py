#!/usr/bin/env python3
"""Lists the public surface of this repository that no test exercises.

Usage: checks.py <repo root> <coverage profile>
Prints one finding per line as `<check>\t<file>:<line>\t<message>`.
Exit codes: 0 no findings, 1 findings, 2 a check could not run.
"""
import re
import subprocess
import sys
from pathlib import Path

FUNC_RE = re.compile(r"^func (?:\((\w+ )?\*?(\w+)\) )?(\w+)\(([^)]*)\)[^{]*\{\n(.*?)^\}", re.M | re.S)


class Checker:
    def __init__(self, root, profile):
        self.root = root
        self.profile = profile
        self.findings = []
        self.examined = []

    def flag(self, check, path, line, message):
        self.findings.append(f"{check}\t{path}:{line}\t{message}")

    def methods(self, receiver, prefix):
        for path in sorted(self.root.glob(f"{prefix}*.go")):
            if path.name.endswith("_test.go") or path.name.endswith("_easyjson.go"):
                continue
            text = path.read_text()
            for m in FUNC_RE.finditer(text):
                if m.group(2) == receiver and m.group(3)[0].isupper():
                    yield path.name, text.count("\n", 0, m.start()) + 1, m.group(3), m.group(5)

    def check_exchange_golden(self):
        golden = (self.root / "golden_test.go").read_text()
        signing = [m for m in self.methods("Exchange", "exchange") if re.search(r"\b(sign\w+|post\w*|executeAction)\(", m[3])]
        self.examined.append(f"exchange-no-golden: {len(signing)} Exchange methods that sign or post")
        for name, line, method, _ in signing:
            if not re.search(rf"\bex\.{method}\(", golden):
                self.flag("exchange-no-golden", name, line, f"Exchange.{method} has no row in golden_test.go, nothing compares its action and signature with the Python SDK")

    def check_uncovered(self):
        res = subprocess.run(
            ["go", "tool", "cover", f"-func={self.profile}"], cwd=self.root, capture_output=True, text=True
        )
        if res.returncode != 0:
            raise RuntimeError(res.stderr.strip())
        rows = [l.split() for l in res.stdout.splitlines() if not l.startswith("total:")]
        rows = [r for r in rows if len(r) == 3 and not r[0].split(":")[0].endswith("_easyjson.go")]
        self.examined.append(f"uncovered: {len(rows)} functions in the coverage profile")
        for location, func, percent in rows:
            if percent == "0.0%" and func[0].isupper():
                path, line = location.split(":")[:2]
                self.flag("uncovered", Path(path).name, line, f"{func} has no statement run by the unit tests")


def main():
    if len(sys.argv) != 3:
        print(__doc__, file=sys.stderr)
        return 2
    checker = Checker(Path(sys.argv[1]), sys.argv[2])
    try:
        checker.check_exchange_golden()
        checker.check_uncovered()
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
