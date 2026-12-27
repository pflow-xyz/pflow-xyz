#!/usr/bin/env python3
"""ontology-sync.py: keep the copy of the pflow ontology this repo carries honest.

ontology.pflow.xyz is where a catalog part's everyday names, law and book chapter are written, and the lessons of the
tutorial. The connector joins them to go-pflow's parts, so it carries its own copy: internal/ontology/catalog.nt, the
triples about the parts, lessons, paths, levels and their nets, the programs that lower to one of those nets with the two
terms that say so, and the names of the glossary's concepts, cut from one release, sorted, and never edited here.
Same contract as scripts/docs-sync.sh and the shared browser JS: a lock with a sha256.

    ontology-sync.py check    the copy matches ontology.lock. Offline. (internal/ontology's tests check it too.)
    ontology-sync.py sync     cut the copy again from a release and rewrite the lock. ONTOLOGY= is a checkout of the
                              ontology's repository (default ../ontology-pflow-xyz), whose release/ is read.
    ontology-sync.py status   say whether that checkout's release would change the copy. Writes nothing.

The lock names the release and the sha256 of its ns.nt, which https://ontology.pflow.xyz/release/manifest.json also
states once that version is served, so anyone can cut the same copy from the public file.
"""
import hashlib
import json
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
COPY = "internal/ontology/catalog.nt"
LOCK = os.path.join(ROOT, "ontology.lock")
BASE = "https://ontology.pflow.xyz/"
TAUGHT = "<https://schema.org/teaches>"
# What is kept whole, by subject. Of a glossary concept only its name is kept, and its meaning when a lesson teaches it.
WHOLE = tuple("<" + p for p in (BASE + "part/", BASE + "lesson/", BASE + "path/", BASE + "level/", "https://pflow.xyz/o/", "https://pflow.xyz/catalog/programs/"))
# The two terms of a language that lowers to nets, and what is said of such a language beside its name.
LOWERING = ("<" + BASE + "ns#L2Language>", "<" + BASE + "ns#lowersTo>")
TYPE = "<http://www.w3.org/1999/02/22-rdf-syntax-ns#type>"
TERM = "<" + BASE + "term/"
NAME = "<http://www.w3.org/2004/02/skos/core#prefLabel>"
SAME = "<http://www.w3.org/2004/02/skos/core#closeMatch>"
MEANING = "<http://www.w3.org/2004/02/skos/core#definition>"


def sha(b):
    return hashlib.sha256(b).hexdigest()


def cut(nt):
    rows = [m.groups() + (line,) for line in nt.decode("utf-8").splitlines() if (m := re.match(r"^(\S+) (\S+) (.*) \.$", line))]
    taught = {o for s, p, o, _ in rows if p == TAUGHT and s.startswith(WHOLE)}
    languages = {s for s, p, o, _ in rows if p == TYPE and o == LOWERING[0]}
    keep = {line for s, p, o, line in rows if s.startswith(WHOLE) or s in LOWERING or s in languages and p in (TYPE, SAME)
            or s.startswith(TERM) and (p == NAME or s in taught and p == MEANING)}
    if not taught or not any(line.startswith(WHOLE[0]) for line in keep):
        sys.exit("ontology-sync.py: this release has no catalog parts or no lessons; it needs 0.7.0 or later")
    return ("\n".join(sorted(keep)) + "\n").encode("utf-8")


def release():
    repo = os.environ.get("ONTOLOGY", os.path.join(ROOT, "..", "ontology-pflow-xyz"))
    manifest = json.load(open(os.path.join(repo, "release", "manifest.json"), encoding="utf-8"))
    nt = open(os.path.join(repo, "release", "ns.nt"), "rb").read()
    if sha(nt) != manifest["files"]["ns.nt"]:
        sys.exit("ontology-sync.py: release/ns.nt is not the file release/manifest.json names")
    return manifest["version"], sha(nt), cut(nt)


def locked():
    rows = dict(line.split(None, 1) for line in open(LOCK, encoding="utf-8").read().splitlines() if line and not line.startswith("#"))
    return {k: v.strip() for k, v in rows.items()}


def main(cmd):
    path = os.path.join(ROOT, COPY)
    if cmd == "check":
        want, got = locked()["copy_sha256"], sha(open(path, "rb").read())
        if want != got:
            sys.exit(f"STALE {COPY}: locked at {want}, the file is {got}. Do not edit it: change the ontology and sync")
        print(f"ontology-sync: {COPY} matches ontology.lock (release {locked()['release']})")
        return
    version, nt, copy = release()
    if cmd == "status":
        same = os.path.exists(LOCK) and locked()["copy_sha256"] == sha(copy)
        print(f"release {version}: " + ("in sync" if same else f"STALE, locked at release {locked()['release'] if os.path.exists(LOCK) else 'none'}"))
        return
    open(path, "wb").write(copy)
    with open(LOCK, "w", encoding="utf-8") as f:
        f.write(f"""# ontology.lock: the part of the pflow ontology's release that {COPY} carries.
#
# DO NOT EDIT THE COPY. Change the ontology, release it, and run scripts/ontology-sync.py sync.
# release_ns_nt_sha256 is the release's ns.nt, as https://ontology.pflow.xyz/release/manifest.json states it.
release {version}
release_ns_nt_sha256 {nt}
copy_sha256 {sha(copy)}
""")
    print(f"ontology-sync: {copy.count(chr(10).encode())} triples from release {version}")


if __name__ == "__main__":
    if len(sys.argv) != 2 or sys.argv[1] not in ("check", "sync", "status"):
        sys.exit(__doc__)
    main(sys.argv[1])
