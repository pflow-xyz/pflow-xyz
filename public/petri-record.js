// SPDX-License-Identifier: MIT
//
// petri-record.js — the model record in the browser (docs/lineage.md).
//
// A model record is a small JSON-LD object beside a net: where it came from
// (derivedFrom, each parent with the kind of edge: fork, cross, graft, refine),
// how it was made (madeWith), its licence and visibility, a curator's verdict,
// the marks a person pinned to places and transitions, and optionally a
// signature. It names the net by CID and is never sealed into it, so nothing
// here changes a net's CID.
//
// The same contract is implemented by internal/record (Go, this repo),
// go-pflow's lineage package and pflow-rs's pflow-lineage crate; all of them
// pass internal/record/testdata/record-vectors.json. No DOM here.

export const CONTEXT = 'https://pflow.xyz/schema';
export const TYPE = 'ModelRecord';

export const LICENSES = Object.freeze({
    'CC0-1.0': { name: 'CC0 1.0', url: 'https://creativecommons.org/publicdomain/zero/1.0/' },
    'CC-BY-4.0': { name: 'CC BY 4.0', url: 'https://creativecommons.org/licenses/by/4.0/' },
    'all-rights-reserved': { name: 'All rights reserved', url: '' },
});
export const DEFAULT_LICENSE = 'CC0-1.0';
export const VISIBILITIES = Object.freeze(['public', 'private']);
export const KINDS = Object.freeze(['fork', 'cross', 'graft', 'refine']);
export const KIND_ALIASES = Object.freeze({ merge: 'cross', compose: 'graft' });
export const VERDICTS = Object.freeze(['keep', 'drop', 'star']);
export const TARGET_KINDS = Object.freeze(['place', 'transition']);
export const DEFAULT_SIGNED_FIELDS = Object.freeze(['modelCID', 'derivedFrom', 'madeWith', 'license', 'visibility', 'author']);

const CID_RE = /^z[1-9A-HJ-NP-Za-km-z]{20,100}$/;
const MAX_MADE_WITH = 200;
const MAX_NOTE = 2000;

export const isCID = (s) => typeof s === 'string' && CID_RE.test(s);

/** A refusal: field names the field at fault. */
export class FieldError extends Error {
    constructor(field, message) {
        super(`${field}: ${message}`);
        this.field = field;
    }
}

const chars = (s) => [...s].length;
const isObj = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);

function str(rec, k, field = k) {
    if (!(k in rec)) return undefined;
    if (typeof rec[k] !== 'string') throw new FieldError(field, 'must be a string');
    return rec[k];
}

/**
 * Read a record: rewrite kind aliases, apply the defaults (CC0-1.0, public),
 * check it. Returns the normalised record (a new object); throws FieldError.
 * Unknown keys are kept.
 */
export function normalizeRecord(input) {
    if (!isObj(input)) throw new FieldError('record', 'a record is a JSON object');
    const out = { ...input, '@type': TYPE };
    if (!('@context' in input)) out['@context'] = CONTEXT;
    if ('@type' in input && input['@type'] !== TYPE) throw new FieldError('@type', `is ${JSON.stringify(input['@type'])}, not "${TYPE}"`);
    const cid = str(input, 'modelCID');
    if (!isCID(cid)) throw new FieldError('modelCID', "must be the model's CID (z…)");
    if ('model' in input && !isObj(input.model)) throw new FieldError('model', 'must be a net (a JSON object)');

    if ('derivedFrom' in input) {
        if (!Array.isArray(input.derivedFrom)) throw new FieldError('derivedFrom', 'must be a list of {cid, kind, note?}');
        let forks = 0;
        out.derivedFrom = input.derivedFrom.map((d) => {
            if (!isObj(d)) throw new FieldError('derivedFrom', 'must be a list of {cid, kind, note?}');
            if (!isCID(d.cid)) throw new FieldError('derivedFrom', `${JSON.stringify(d.cid)} is not a CID`);
            if (d.cid === cid) throw new FieldError('derivedFrom', 'a model cannot grow from itself');
            let kind = d.kind;
            if (typeof kind === 'string' && KIND_ALIASES[kind]) kind = KIND_ALIASES[kind];
            if (!KINDS.includes(kind)) throw new FieldError('kind', `is ${JSON.stringify(d.kind)}: fork, cross, graft or refine`);
            if (kind === 'fork') forks++;
            const e = { ...d, cid: d.cid, kind };
            if ('note' in d) {
                if (typeof d.note !== 'string') throw new FieldError('derivedFrom', 'note must be a string');
                if (d.note === '') delete e.note;
            }
            return e;
        });
        if (forks > 1) throw new FieldError('derivedFrom', `a model is a fork of one model, not ${forks}`);
        if (out.derivedFrom.length === 0) delete out.derivedFrom;
    }
    const madeWith = str(input, 'madeWith');
    if (madeWith !== undefined && chars(madeWith) > MAX_MADE_WITH) throw new FieldError('madeWith', `at most ${MAX_MADE_WITH} characters`);
    if (madeWith === '') delete out.madeWith;

    const license = str(input, 'license');
    if (license === undefined) out.license = DEFAULT_LICENSE;
    else if (!(license in LICENSES)) throw new FieldError('license', `is ${JSON.stringify(license)}: CC0-1.0, CC-BY-4.0 or all-rights-reserved, spelled exactly`);
    const visibility = str(input, 'visibility');
    if (visibility === undefined) out.visibility = 'public';
    else if (!VISIBILITIES.includes(visibility)) throw new FieldError('visibility', `is ${JSON.stringify(visibility)}: public or private`);

    for (const k of ['author', 'judgedBy']) if (str(input, k) === '') delete out[k];
    const verdict = str(input, 'verdict');
    if (verdict !== undefined && !VERDICTS.includes(verdict)) throw new FieldError('verdict', `is ${JSON.stringify(verdict)}: keep, drop or star`);

    if ('marks' in input) {
        if (!Array.isArray(input.marks)) throw new FieldError('marks', 'must be a list of {target, targetKind, note}');
        out.marks = input.marks.map((m) => {
            if (!isObj(m) || !TARGET_KINDS.includes(m.targetKind)) throw new FieldError('targetKind', `is ${JSON.stringify(m?.targetKind)}: place or transition`);
            if (typeof m.target !== 'string' || m.target === '') throw new FieldError('target', 'must name a place or transition');
            if (typeof m.note !== 'string' || m.note === '') throw new FieldError('note', 'a mark says something');
            if (chars(m.note) > MAX_NOTE) throw new FieldError('note', `at most ${MAX_NOTE} characters`);
            return { ...m };
        });
        if (out.marks.length === 0) delete out.marks;
    }
    if ('signature' in input) {
        const s = input.signature;
        if (!isObj(s)) throw new FieldError('signature', 'must be a Signature object');
        if ('signedFields' in s && !(Array.isArray(s.signedFields) && s.signedFields.every((f) => typeof f === 'string'))) {
            throw new FieldError('signature', 'signedFields must be a list of field names');
        }
        if (Array.isArray(s.signedFields) && s.signedFields.length === 0) {
            throw new FieldError('signature', 'signedFields names no field: a signature over nothing proves nothing');
        }
    }
    return out;
}

/** RFC 8785 (JCS) canonical JSON. */
export function jcs(v) {
    if (v === null || typeof v === 'boolean' || typeof v === 'number') return JSON.stringify(v);
    if (typeof v === 'string') return JSON.stringify(v);
    if (Array.isArray(v)) return '[' + v.map(jcs).join(',') + ']';
    // JS sorts strings by UTF-16 code units, which is what RFC 8785 asks.
    const keys = Object.keys(v).filter((k) => v[k] !== undefined).sort();
    return '{' + keys.map((k) => JSON.stringify(k) + ':' + jcs(v[k])).join(',') + '}';
}

/** The exact text a signature on the record covers. */
export function signingPayload(rec) {
    const r = normalizeRecord(rec);
    const fields = r.signature?.signedFields ?? DEFAULT_SIGNED_FIELDS;
    const sub = {};
    for (const f of fields) if (f in r) sub[f] = r[f];
    return jcs(sub);
}

/**
 * The record a save of `net` carries when it was opened from `sourceCid`:
 * one fork edge from the model it was opened from, madeWith, and the
 * licence (default CC0-1.0). The server drops the edge if the net comes out
 * with the same CID (saved with no change).
 *
 * @param {object} net
 * @param {{sourceCid?: string|null, license?: string, madeWith?: string}} [opts]
 * @returns {Record<string, any>}
 */
export function saveBody(net, { sourceCid = null, license = DEFAULT_LICENSE, madeWith = 'hand' } = {}) {
    /** @type {Record<string, any>} */
    const body = { '@context': CONTEXT, '@type': TYPE, model: net, license, madeWith };
    if (isCID(sourceCid)) body.derivedFrom = [{ cid: sourceCid, kind: 'fork' }];
    return body;
}

/** What a person forking a model with this licence should know. */
export function forkWarnings(license) {
    if (license === 'all-rights-reserved') return ['its author has not granted reuse, so this fork may not be shared or published without their permission'];
    if (license === 'CC-BY-4.0') return ['a fork of a CC BY 4.0 model must credit its author'];
    return [];
}

export const licenseName = (id) => LICENSES[id]?.name ?? 'no licence recorded';
export const licenseURL = (id) => LICENSES[id]?.url ?? '';
