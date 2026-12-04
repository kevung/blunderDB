// Labels of the measurable categories: each group is drawn as chips, one per criterion, so the
// criterion is read rather than explained.

/** Structures and pip bands in the backend's display order. */
export const STRUCTURES = ['opening', 'bar_self', 'bar_opp', 'h0s0', 'h0s1', 'h1s0', 'h1s1', 'h2s0', 'h2s1', 'race', 'bearoff'];
export const PIP_BANDS = ['ahead20', 'ahead6', 'even', 'behind6', 'behind20'];

/** @type {Record<string, string>} */
const CUBE_LABELS = {
    offer_missed: 'stats.cubeOfferMissed',
    offer_premature: 'stats.cubeOfferPremature',
    answer_wrong_pass: 'stats.cubeAnswerWrongPass',
    answer_wrong_take: 'stats.cubeAnswerWrongTake'
};

/**
 * The chips of a structure token.
 * @param {(key: string) => string} t
 * @param {string} st
 * @returns {{ axis: string, text: string }[]}
 */
export function structureChips(t, st) {
    const m = /^h(\d)s(\d)$/.exec(st);
    if (m) {
        return [
            { axis: 'anchor', text: t(`stats.catHeld_${m[1]}`) },
            { axis: 'anchor', text: t(`stats.catSuff_${m[2]}`) }
        ];
    }
    return [{ axis: st.startsWith('bar_') ? 'bar' : 'phase', text: t(`stats.catSt_${st}`) }];
}

/**
 * The name of a theme within its decision kind.
 * @param {(key: string) => string} t
 * @param {string} kind
 * @param {string} theme
 */
export function themeLabel(t, kind, theme) {
    const kindText = t(`stats.recurringKind_${kind}`);
    if (theme === 'none') return `${kindText} · ${t('stats.catNoTheme')}`;
    const key = kind === 'cube' && CUBE_LABELS[theme] ? CUBE_LABELS[theme] : `stats.recurringTheme_${theme}`;
    const s = t(key);
    return `${kindText} · ${s === key ? theme : s}`;
}

/**
 * The chips of a group, one per criterion it is defined by.
 * @param {(key: string) => string} t
 * @param {any} g
 * @returns {{ axis: string, text: string, theme?: boolean }[]}
 */
export function groupChips(t, g) {
    /** @type {{ axis: string, text: string, theme?: boolean }[]} */
    const chips = [];
    if (g.Structure) chips.push(...structureChips(t, g.Structure));
    if (g.Phase) chips.push({ axis: 'phase', text: t(`stats.catPhase_${g.Phase}`) });
    if (g.PipBand) chips.push({ axis: 'pip', text: t(`stats.catPip_${g.PipBand}`) });
    if (g.Kind) chips.push({ axis: 'theme', text: themeLabel(t, g.Kind, g.Theme), theme: true });
    return chips;
}

/** @param {number|null|undefined} x @param {number} [d] */
export function fmt(x, d = 2) {
    return x == null || !isFinite(x) ? '—' : x.toFixed(d);
}

/** @param {number|null|undefined} x @param {number} [d] */
export function signed(x, d = 3) {
    if (x == null || !isFinite(x)) return '—';
    return (x > 0 ? '+' : x < 0 ? '−' : '') + Math.abs(x).toFixed(d);
}
