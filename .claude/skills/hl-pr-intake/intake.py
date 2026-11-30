#!/usr/bin/env python3
"""Checks a pull request of this repository before anyone spends time on it.

Usage: intake.py check <repo root> <pr number> <diff path>
       intake.py prove <repo root> <pr number> <worktree path>
check: state, release prefix, receipt of the skills, overlap with other open pull requests, removed exported
declarations, changed tests. Writes the diff to <diff path>. Runs no code of the pull request.
prove: runs the unit tests of the pull request, then again with the non-test files of the
base, and requires the second run to fail.
Prints one finding per line as `<check>\t<file>:<line>\t<message>`.
Exit codes: 0 no findings, 1 findings, 2 a check could not run.
"""
import json
import re
import subprocess
import sys
from pathlib import Path

PREFIX_RE = re.compile(r"^(fix|feat|test|refactor|chore|docs|ci)(\([\w-]+\))?(!)?: ")
DECL_RE = re.compile(r"^(?:func (?:\([^)]*\) )?[A-Z]|type [A-Z]).*", re.M)
FIELDS = "number,state,title,body,baseRefName,baseRefOid,headRefOid,files"


def run(args, cwd, check=True):
    res = subprocess.run(args, cwd=cwd, capture_output=True, text=True)
    if check and res.returncode != 0:
        raise RuntimeError(f"{' '.join(args)}: {res.stderr.strip()}")
    return res


class Intake:
    def __init__(self, root, number):
        self.root = root
        self.findings = []
        self.examined = []
        self.pr = json.loads(run(["gh", "pr", "view", number, "--json", FIELDS], root).stdout)
        run(["git", "fetch", "--quiet", "origin", f"pull/{number}/head", self.pr["baseRefName"]], root)
        self.head = self.pr["headRefOid"]
        self.base = run(["git", "merge-base", self.pr["baseRefOid"], self.head], root).stdout.strip()
        self.paths = [f["path"] for f in self.pr["files"]]
        self.tests = [p for p in self.paths if p.endswith("_test.go")]
        self.code = [p for p in self.paths if p.endswith(".go") and not p.endswith("_test.go")]

    def flag(self, check, path, line, message):
        self.findings.append(f"{check}\t{path}:{line}\t{message}")

    def show(self, rev, path):
        res = run(["git", "show", f"{rev}:{path}"], self.root, check=False)
        return res.stdout if res.returncode == 0 else ""

    def check_state(self):
        self.examined.append(f"state: {self.pr['state']}, base {self.base[:7]}, head {self.head[:7]}, {len(self.paths)} files")
        if self.pr["state"] != "OPEN":
            self.flag("pr-not-open", "-", 0, f"the pull request is {self.pr['state']}, it accepts no more commits")

    def check_title(self):
        m = PREFIX_RE.match(self.pr["title"])
        self.examined.append(f"title: {self.pr['title']}")
        if not m:
            self.flag("title-prefix", "-", 0, "the title has no conventional prefix, a squash merge with it cuts no release")
        return bool(m and m.group(3))

    def check_receipt(self):
        marker = f"hl-receipt {self.head}"
        self.examined.append(f"receipt: looked for `{marker}` in the description")
        if marker not in self.pr["body"]:
            self.flag("no-receipt", "-", 0, "the description has no receipt of the skills for the head commit, see AGENTS.md")

    def check_overlap(self):
        others = json.loads(run(["gh", "pr", "list", "--state", "open", "--limit", "100", "--json", "number,title,files"], self.root).stdout)
        others = [o for o in others if o["number"] != self.pr["number"]]
        self.examined.append(f"overlap: {len(others)} other open pull requests")
        for other in others:
            shared = sorted(set(self.paths) & {f["path"] for f in other["files"]})
            if shared:
                self.flag("overlap", shared[0], 0, f"pull request {other['number']} ({other['title']}) also changes {', '.join(shared)}")

    def check_api(self, breaking):
        removed = []
        for path in self.code:
            before = set(DECL_RE.findall(self.show(self.base, path)))
            after = set(DECL_RE.findall(self.show(self.head, path)))
            removed += [(path, decl) for decl in sorted(before - after)]
        self.examined.append(f"api: {len(self.code)} non-test go files compared, first line of each exported func and type")
        if breaking:
            return
        for path, decl in removed:
            self.flag("breaking-without-bang", path, 0, f"`{decl.rstrip(' {')}` is gone or changed and the title has no `!`")

    def check_tests(self):
        self.examined.append(f"tests: {len(self.tests)} test files changed, {len(self.code)} non-test go files changed")
        if self.code and not self.tests:
            self.flag("no-test", self.code[0], 0, "the pull request changes code and no test")

    def prove(self, worktree):
        if not self.tests or not self.code:
            self.examined.append("prove: not run, it needs a changed test and a changed non-test go file")
            return
        run(["git", "worktree", "add", "--detach", str(worktree), self.head], self.root)
        try:
            # The examples package needs a private key, as `make test` knows.
            listed = run(["go", "list", "./..."], worktree).stdout.split()
            packages = [p for p in listed if not p.endswith("/examples")]
            with_fix = run(["go", "test", "-count=1"] + packages, worktree, check=False)
            self.examined.append(f"prove: unit tests at the head exit {with_fix.returncode}")
            if with_fix.returncode != 0:
                self.flag("tests-fail", "-", 0, "the unit tests fail at the head of the pull request")
                return
            for path in self.code:
                if self.show(self.base, path):
                    run(["git", "checkout", self.base, "--", path], worktree)
                else:
                    (worktree / path).unlink()
            without_fix = run(["go", "test", "-count=1"] + packages, worktree, check=False)
            built = "[build failed]" not in without_fix.stdout + without_fix.stderr
            self.examined.append(f"prove: unit tests with the code of the base exit {without_fix.returncode}, build {'ok' if built else 'failed'}")
            if without_fix.returncode == 0:
                self.flag("green-without-fix", self.tests[0], 0, "the tests pass with the code of the base, they do not prove the change")
        finally:
            run(["git", "worktree", "remove", "--force", str(worktree)], self.root)


def main():
    if len(sys.argv) != 5 or sys.argv[1] not in ("check", "prove"):
        print(__doc__, file=sys.stderr)
        return 2
    mode, root, number, target = sys.argv[1], Path(sys.argv[2]), sys.argv[3], Path(sys.argv[4])
    try:
        intake = Intake(root, number)
        if mode == "check":
            intake.check_state()
            breaking = intake.check_title()
            intake.check_receipt()
            intake.check_overlap()
            intake.check_api(breaking)
            intake.check_tests()
            target.write_text(run(["git", "diff", intake.base, intake.head], root).stdout)
            intake.examined.append(f"diff: {target}")
        else:
            intake.prove(target)
    except (OSError, RuntimeError, ValueError, KeyError) as err:
        print(f"intake could not run: {err}", file=sys.stderr)
        return 2
    print(f"# findings: {len(intake.findings)}")
    for line in intake.findings:
        print(line)
    print("# examined")
    for line in intake.examined:
        print(f"# {line}")
    return 1 if intake.findings else 0


if __name__ == "__main__":
    sys.exit(main())
