// How deep the page shows itself: the editor shell's three levels of detail
// (petri-shell.js LEVELS, docs/roadmap-rubric.md items 1.5 and 2.4). Each view's registry
// entry names the shallowest level it is offered at; this module says which level the page
// opens at and which view that means. No DOM; the few reads of the browser are passed in.
//
// The rules are the shell's, restated here because petri-shell.js is far too heavy to load
// for them. levels_test.ts holds the two together: the level names, the storage key, what a
// remembered layout says, and that `?cid=` and a named view are not a first visit.
//
// In order: the depth a link's #place= names, then what the person last chose on this page,
// then the level they left the editor at, then `outcome` for a first visit (`model` when the
// link names a stored model). Whatever comes of that, a link that names a view is deep
// enough to show it: a stored link opens what it always opened.

import { VIEWS, VIEW_META, INDEX_VIEW } from './views-meta.js';

export const LEVELS = ['outcome', 'model', 'math'];
/** Where this page keeps the level the person chose here. */
export const LEVEL_KEY = 'pflow_compose_level';
/** Where the editor shell keeps its layout, its level among it (petri-shell.js LAYOUT_KEY). */
export const SHELL_KEY = 'pflow_shell_layout';

const isLevel = (l) => LEVELS.includes(l);
/** The deeper of two levels. */
export const deeper = (a, b) => (LEVELS.indexOf(a) >= LEVELS.indexOf(b) ? a : b);
export const isDeepEnough = (level, needed) => deeper(level, needed) === level;

/**
 * The level a stored shell layout holds; null when there is no layout. A layout that names no level is at `model`, as the shell reads it.
 * @param {string | null} stored
 */
export function shellLevel(stored) {
  let layout;
  try { layout = JSON.parse(stored ?? ''); } catch { return null; }
  if (!layout || typeof layout !== 'object' || layout.v !== 1) return null;
  return isLevel(layout.level) ? layout.level : 'model';
}

/**
 * The level the page opens at, before the view its link names is looked at.
 * @param {{placed?: string | null, chosen?: string | null, shell?: string | null, search?: string}} [from]
 */
export function openingLevel({ placed = null, chosen = null, shell = null, search = '' } = {}) {
  const base = [placed, chosen, shellLevel(shell)].find(isLevel) ?? 'outcome';
  return new URLSearchParams(search).has('cid') ? deeper(base, 'model') : base;
}

/** The level it takes to show a view on an example. The search plan has no parts to join, so it is at the math level. */
export function neededLevel(view, example = 'orders') {
  if (example !== 'orders') return 'math';
  return view === INDEX_VIEW.id ? 'math' : VIEW_META[view]?.level ?? 'math';
}

/** The views offered at a level. */
export const viewsAt = (level, views = VIEWS) => views.filter((v) => isDeepEnough(level, v.level));

/** The view a page at this level opens on: the first one that belongs to it, else the first it may show. */
export function openingView(level, views = VIEWS) {
  const offered = viewsAt(level, views);
  return (offered.find((v) => v.level === level) ?? offered[0]).id;
}

/** The level a link's #place= names (petri-place.js, public/placement.json); null, and nothing loaded, when it names none. */
export async function placedLevelOf(hash) {
  if (!/[#&]place=[^&]*depth:/.test(hash)) return null;
  try {
    const [{ placedLevel }, table] = await Promise.all([
      import('../petri-place.js'),
      fetch(new URL('../placement.json', import.meta.url)).then((r) => r.json()),
    ]);
    return placedLevel(hash, table);
  } catch { return null; } // a depth that cannot be read is a depth that was not given
}

/** A #place= value without its depth: the person has chosen another one here. */
export const withoutDepth = (place) => place.split(',').filter((p) => !p.startsWith('depth:')).join(',');
