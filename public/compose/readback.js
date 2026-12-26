// What a run did, in the server's plain words ("here is what your model says": the Go
// package internal/notation, POST /api/notation with a scenario). The wording has one
// implementation and it is that one: this module asks for it and shows it as it came.
//
// The read-back reads an ordinary net, so the composition is first written as one by
// pflow_bundle_net (POST /mcp), go-pflow's own flattening, which also says which step of
// the net each part's step became. Nothing here decides anything about the run: the
// registry in the page already ran it.

const NAME = 60;

/** A step or a count of the flat net in words: "fused:orders/dequeue+workers/acquire" -> "orders dequeue and workers acquire". */
export function plainName(id) {
  const parts = String(id).replace(/^(fused|wire)[:~]/, '').split('+').map((p) => p.replace(/[/~_:]+/g, ' ').trim());
  return parts.length < 2 ? parts[0] : `${parts.slice(0, -1).join(', ')} and ${parts[parts.length - 1]}`;
}

async function post(url, body, doFetch) {
  const r = await doFetch(url, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
  const answer = await r.json().catch(() => null);
  if (!r.ok || !answer) throw new Error(answer?.error || `HTTP ${r.status}`);
  return answer;
}

/** The net a composition flattens to, its steps and counts labelled with their parts' own names. */
async function netOf(bundle, doFetch) {
  const answer = await post('/mcp', { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'pflow_bundle_net', arguments: { bundle } } }, doFetch);
  const text = answer.result?.content?.[0]?.text;
  if (!text || answer.result.isError) throw new Error(text || answer.error?.message || 'no net came back');
  const { net, members } = JSON.parse(text);
  for (const kind of ['places', 'transitions']) {
    for (const [id, node] of Object.entries(net[kind])) {
      const name = plainName(id);
      if (name.length <= NAME) node.label ??= name;
    }
  }
  return { net, members };
}

/** A script's steps ("orders/dequeue") as the flat net's: each member is in exactly one of them. */
export function flatSteps(script, transitions) {
  const flat = new Map(Object.entries(transitions).flatMap(([id, members]) => members.map((m) => [m, id])));
  return script.map((member) => {
    if (!flat.has(member)) throw new Error(`no step of the net holds ${member}`);
    return flat.get(member);
  });
}

/**
 * The read-back of one run of a composition: {run, all, note}. `run` is its last block, the lines about this
 * run; `all` the whole text; `note` what the server says the words are and are not.
 */
export async function readBack(bundle, script, doFetch = fetch) {
  const { net, members } = await netOf(bundle, doFetch);
  const { read_back: back } = await post('/api/notation', { net, read_back: true, scenario: flatSteps(script, members.transitions) }, doFetch);
  if (!back?.text) throw new Error('no words came back');
  const blocks = back.text.trim().split(/\n\s*\n/);
  return { run: blocks[blocks.length - 1].split('\n'), all: back.text.trim(), note: back.note || '' };
}
