// petri-seal-check.js — which sealing contract version a net's CID is known to be sealed under
// (docs/model-identity.md "Sealing contract versions"), for the footer under a result.
//
// A CID does not say its version, and a link that names one does not either. So nothing is claimed from the CID
// alone: the page seals the net it fetched again, under the version it seals with, and says the version only when that
// gives the very same CID. When it gives another one, or takes too long, the footer names the CID and says no more
// (two of the example nets were stored before the @id was left out of the seal, and do not come out the same).
//
// Sealing canonicalizes the net (URDNA2015), which takes milliseconds for most nets and many seconds for a very
// symmetric one (tic-tac-toe), so the page does it in a Worker: this module is also that worker.
import { SEAL_VERSION, computeCid } from './seal-cid.mjs';

const WORKER_NAME = 'pflow-seal-check';
export const SEAL_CHECK_MS = 10_000;

/**
 * The version `cid` is proved to be sealed under, or null.
 * @param {string} text  the net's document as fetched, before the editor touched it (JSON)
 * @param {string} cid
 * @returns {Promise<number|null>}
 */
export async function sealedVersion(text, cid) {
    const doc = JSON.parse(text);
    // The store adds `author` after sealing; computeCid leaves the @id out itself.
    const { author, ...sealed } = doc;
    if (await computeCid(sealed) === cid) return SEAL_VERSION;
    if (author !== undefined && await computeCid(doc) === cid) return SEAL_VERSION; // sealed with an author of its own
    return null;
}

/**
 * sealedVersion in a Worker, stopped after `ms`. Never rejects: no worker, no answer in time and a net that does not
 * seal are all null.
 * @param {string} text
 * @param {string} cid
 * @param {{ms?: number, makeWorker?: () => any}} [o]
 * @returns {Promise<number|null>}
 */
export function sealedInWorker(text, cid, { ms = SEAL_CHECK_MS, makeWorker = () => new Worker(import.meta.url, { type: 'module', name: WORKER_NAME }) } = {}) {
    return new Promise((resolve) => {
        let worker = null;
        const done = (version) => {
            clearTimeout(timer);
            try { worker?.terminate(); } catch { /* already gone */ }
            resolve(Number.isInteger(version) ? version : null);
        };
        const timer = setTimeout(() => done(null), ms);
        try {
            worker = makeWorker();
            worker.onmessage = (ev) => done(ev?.data?.version);
            worker.onerror = () => done(null);
            worker.postMessage({ text, cid });
        } catch { done(null); }
    });
}

const scope = /** @type {any} */ (globalThis);
if (typeof scope.WorkerGlobalScope !== 'undefined' && scope.name === WORKER_NAME) {
    scope.onmessage = async (ev) => {
        let version = null;
        try { version = await sealedVersion(ev.data.text, ev.data.cid); } catch { /* not a net that seals: nothing to claim */ }
        scope.postMessage({ version });
    };
}
