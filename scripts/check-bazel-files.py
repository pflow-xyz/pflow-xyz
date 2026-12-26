#!/usr/bin/env python3
"""Hold the BUILD.bazel files to the Go sources they build.

CI runs `make build` and `go test`, not Bazel, so a Go file added without
`make bazel-gazelle` breaks `bazel build //...` and nobody hears of it. This
needs no Bazel: it fails when

  * a directory has Go files and no BUILD.bazel,
  * a Go file is not named in its directory's BUILD.bazel, or
  * a BUILD.bazel names an external repository MODULE.bazel does not declare.

It does not check a test's `data`: only `make bazel-test` does.
"""
import os
import re
import sys

ROOT = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
SKIP = {"node_modules", "target", "bin"}


def read(path):
    with open(path, encoding="utf-8") as f:
        return f.read()


def uncommented(text):
    return re.sub(r"(?m)^\s*#.*$", "", text)


declared = set()
module = uncommented(read(os.path.join(ROOT, "MODULE.bazel")))
for args in re.findall(r"use_repo\(([^)]*)\)", module):
    declared.update(re.findall(r'"([^"]+)"', args))
for args in re.findall(r"bazel_dep\(([^)]*)\)", module):
    fields = dict(re.findall(r'(\w+)\s*=\s*"([^"]+)"', args))
    declared.add(fields.get("repo_name") or fields["name"])

problems = []
checked = 0
for folder, dirs, files in os.walk(ROOT):
    dirs[:] = sorted(d for d in dirs if d not in SKIP and not d.startswith((".", "bazel-")))
    here = os.path.relpath(folder, ROOT)
    go = sorted(f for f in files if f.endswith(".go"))
    if "BUILD.bazel" not in files:
        if go:
            problems.append(f"{here}: Go files but no BUILD.bazel")
        continue
    build = uncommented(read(os.path.join(folder, "BUILD.bazel")))
    for f in go:
        checked += 1
        if f'"{f}"' not in build:
            problems.append(f"{here}/{f}: not in {here}/BUILD.bazel")
    for repo in sorted(set(re.findall(r'"@([A-Za-z0-9_.\-]+)//', build)) - declared):
        problems.append(f"{here}/BUILD.bazel: @{repo} is not declared in MODULE.bazel (bazel mod tidy)")

if problems:
    print("BUILD.bazel is out of date (run `make bazel-gazelle` and `bazel mod tidy`):", file=sys.stderr)
    for p in problems:
        print("  " + p, file=sys.stderr)
    sys.exit(1)
print(f"BUILD.bazel names all {checked} Go files")
