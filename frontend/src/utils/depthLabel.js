// How a depth is ordered and how it is shown. A stored label is a number of plies ("2-ply") or a
// level's name: Grebe's rank and read as the plies they search a play at in contact, the rule of
// domain.AnalysisDepthRank and domain.AnalysisDepthText. The stored label itself never changes.

/** @type {Record<string, number>} */
const NAMED_LEVELS = { Instant: 0, Quick: 1, Smart: 2 };

/**
 * The ply of a depth label ("2-ply"), or the rank of a named level; -1 when there is none.
 * @param {string | null | undefined} label
 */
export function plyOf(label) {
    if (label && label in NAMED_LEVELS) return NAMED_LEVELS[label];
    const m = /^(\d+)-ply$/.exec(label ?? '');
    return m ? Number(m[1]) : -1;
}

/**
 * The rank of any stored depth, an XG or gnuBG one included: the order of domain.AnalysisDepthRank.
 * @param {string | null | undefined} label
 */
export function depthRank(label) {
    const s = (label ?? '').trim();
    const ply = plyOf(s);
    if (ply >= 0) return ply;
    const named = { book: 99, 'xg roller': 100, 'xg roller+': 101, 'xg roller++': 102 }[s.toLowerCase()];
    if (named) return named;
    if (/rollout/i.test(s)) return 200;
    return /^\d+$/.test(s) ? Number(s) : -1;
}

/**
 * A stored depth as an analysis shows it, beside its engine's name: "2-ply" for "Smart".
 * @param {string | null | undefined} label
 */
export function depthText(label) {
    return label && label in NAMED_LEVELS ? `${NAMED_LEVELS[label]}-ply` : (label ?? '');
}

/**
 * A level as a menu offers it: "2-ply (Smart)", or its name when that is a depth already.
 * @param {string} name
 */
export function levelText(name) {
    return name in NAMED_LEVELS ? `${depthText(name)} (${name})` : name;
}
