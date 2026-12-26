#!/usr/bin/env python3
"""Call every pflow.xyz MCP tool once with valid arguments and report each answer.

usage: scripts/mcp-tool-sweep.py [URL] [BEARER]
  URL     the /mcp endpoint (default http://localhost:8080/mcp; https://pflow.xyz/mcp works)
  BEARER  optional token, to reach pflow_save and the linked-page tools signed in

Run from the repository root (it reads fixtures from parity/). A tool that needs
sign-in answers unsigned with a refusal; that is expected, and the message is
printed so it can be read for whether it says what to do. Exit status 1 if a
listed tool was not called. Docs: docs/directory-submission.md.
"""
import json, sys, urllib.request, time
REPO = "."
URL = sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8080/mcp"
TOKEN = sys.argv[2] if len(sys.argv) > 2 else None
def rpc(method, params=None, token=None):
    body = json.dumps({"jsonrpc":"2.0","id":1,"method":method,"params":params or {}}).encode()
    h = {"content-type":"application/json","accept":"application/json, text/event-stream"}
    if token: h["authorization"]="Bearer "+token
    req = urllib.request.Request(URL, body, h)
    try:
        with urllib.request.urlopen(req, timeout=120) as r: return r.status, r.read()
    except urllib.error.HTTPError as e: return e.code, e.read()
def call(name, args, token=None):
    t=time.time(); st, raw = rpc("tools/call", {"name":name,"arguments":args}, token)
    return st, raw, time.time()-t
ring = json.loads('''{"@context":"https://pflow.xyz/schema","@type":"PetriNet","token":["https://pflow.xyz/tokens/black"],
 "places":{"p1":{"initial":[2],"capacity":[0],"x":0,"y":0},"p2":{"initial":[0],"capacity":[0],"x":100,"y":0}},
 "transitions":{"t1":{"x":0,"y":100},"t2":{"x":100,"y":100}},
 "arcs":[{"source":"p1","target":"t1","weight":[1]},{"source":"t1","target":"p2","weight":[1]},{"source":"p2","target":"t2","weight":[1]},{"source":"t2","target":"p1","weight":[1]}]}''')
sir = json.load(open(REPO+"/parity/native/fixtures/sir.jsonld"))
ttt = json.load(open(REPO+"/parity/native/fixtures/game-tic-tac-toe.jsonld"))
game = {"sides":{"x_":1,"o_":-1},"reward":{"win_x":1,"win_o":-1},"auto":["x_win_","o_win_"]}
results = {}
def res(name, args, token=None, label=None):
    st, raw, dt = call(name, args, token or TOKEN)
    try: j = json.loads(raw)
    except Exception: j = {"raw": raw[:300].decode(errors="replace")}
    r = j.get("result") or {}
    err = j.get("error")
    text = ""
    if r.get("content"): text = r["content"][0].get("text","")
    results[label or name] = dict(http=st, isError=bool(r.get("isError")) or bool(err), bytes=len(raw), secs=round(dt,2), msg=(err or {}).get("message") if err else (text[:240] if r.get("isError") else ""))
    return r.get("structuredContent") or {}
ex = res("pflow_bundle_example", {})
bundle = ex.get("bundle")
res("pflow_check", {"net": ring}); cid = res("pflow_cid", {"net": ring}).get("cid")
res("pflow_simulate", {"net": sir, "t_end": 10})
res("pflow_reachability", {"net": ring})
res("pflow_links", {"net": ring})
res("pflow_edit", {"ops":[{"op":"add_place","id":"a","initial":1},{"op":"add_transition","id":"go"},{"op":"add_arc","source":"a","target":"go"}]})
res("pflow_info", {"net": ring}); res("pflow_fire", {"net": ring, "sequence": ["t1"]})
res("pflow_validate", {"net": ring}); res("pflow_verify", {"net": ring, "properties":[{"kind":"deadlock-free"},{"kind":"conserves"}]})
res("pflow_invariants", {"net": ring}); res("pflow_incidence", {"net": ring}); res("pflow_ssa", {"net": sir, "t_end": 10})
sirT = list(sir["transitions"].keys())
res("pflow_rate_scan", {"net": sir, "transition": sirT[0], "from": 0.1, "to": 1})
res("pflow_export", {"net": ring, "format": "svg"})
res("pflow_sde", {"net": sir, "t_end": 10})
sirP = list(sir["places"].keys())
res("pflow_what_if", {"net": sir, "place": sirP[0]})
res("pflow_optimize", {"net": sir, "samples": 5, "parameters":[{"transition":sirT[0],"min":0.1,"max":0.3}],"objectives":[{"place":sirP[-1]}]})
res("pflow_game_value", dict(net=ttt, **game)); res("pflow_game_move", dict(net=ttt, **game))
res("pflow_bundle_validate", {"bundle": bundle}); res("pflow_bundle_flatten", {"bundle": bundle})
res("pflow_bundle_candidates", {"bundle": bundle, "from": "orders:dequeue", "only_ok": True})
res("pflow_bundle_add_link", {"bundle": dict(bundle, links=[]), "kind":"event", "from":"orders:dequeue", "to":"payment:do:reserve"})
res("pflow_bundle_run", {"bundle": bundle, "scenario": "commit"}); res("pflow_bundle_incidence", {"bundle": bundle})
res("pflow_bundle_net", {"bundle": bundle})
pr = res("pflow_bundle_prove", {"bundle": bundle})
res("pflow_bundle_check_proof", {"bundle": bundle, "proof": pr})
res("pflow_bundle_parts", {}); res("pflow_canvas", {}); res("pflow_skill", {})
lean = res("pflow_lean", {"net": ring, "properties":[{"kind":"conserves"}], "check": False})
res("pflow_lean_status", {"job": lean.get("job") or "nojob"})
res("pflow_rewrite", {"net": ring}); res("pflow_artifact", {"net": ring, "title": "Ring", "engine": "baked"})
# stored-model tools: save needs sign-in; use whatever is in the store
res("pflow_get", {"cid": cid}); res("pflow_lineage", {"cid": cid})
# pflow_save stores publicly and permanently: signed in, it runs only with
# SWEEP_SAVE=1, so a sweep of production cannot publish a test net by accident.
import os
if TOKEN is None or os.environ.get("SWEEP_SAVE") == "1":
    res("pflow_save", {"net": ring})
else:
    results["pflow_save"] = dict(skipped="signed in without SWEEP_SAVE=1: not saving a test net publicly")
res("pflow_tabs", {}); res("pflow_show", {"view":"canvas","net":ring}); res("pflow_tab_get", {}); res("pflow_tab_stop", {})
res("pflow_level", {"level":"model"}); res("pflow_highlight", {"targets":["node:p1"]}); res("pflow_annotate", {"text":"hi"})
res("pflow_focus", {"target":"node:p1"}); res("pflow_tour", {"tutorial":{"op":"predict","lesson":"tokens","prediction":"b"}}, label="pflow_tour (tutorial)"); res("pflow_tour", {"steps":[{"type":"level","level":"model","say":"The model level."}]})
st, raw = rpc("tools/list", token=TOKEN); names = [t["name"] for t in json.loads(raw)["result"]["tools"]]
missing = [n for n in names if n not in results]
print(json.dumps({"listed": len(names), "called": len(results), "missing": missing}, indent=0))
for n,v in results.items(): print(n, v)
sys.exit(1 if missing else 0)
