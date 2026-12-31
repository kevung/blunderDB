// Interpreting cube action strings ("Double", "Double/Take", "No Double", "Take", …) in one place,
// so the analysis panel and the board agree.

// normalizeCubeAction maps an action to the analysis-row parts it highlights ('nodouble' |
// 'double' | 'take' | 'pass'); a standalone Take/Pass maps onto the combined Double/… row.
// The separators are dropped like engine.CanonicalCubeAction does ("Double, Take" is how the
// BGF import writes it), and "too good to double" is a no-double: the position is played on.
/** @param {string | null | undefined} action */
function squash(action) {
    return (action || '').toLowerCase().replace(/[\s/,._-]+/g, '');
}

/** @param {string | null | undefined} action */
export function normalizeCubeAction(action) {
    const s = squash(action);
    if (s.includes('toogood')) return ['nodouble'];
    // "Double No" is XG's other spelling, and how older merges stored "No Double".
    if (s.startsWith('nodouble') || s.startsWith('noredouble') || s.startsWith('doubleno')) return ['nodouble'];
    if (s === 'doubletake') return ['double', 'take'];
    if (s === 'doublepass') return ['double', 'pass'];
    if (s === 'redouble') return ['double'];
    if (s === 'take') return ['double', 'take'];
    if (s === 'pass' || s === 'drop') return ['double', 'pass'];
    return [s]; // "double", etc.
}

// isResponseCubeAction: true for a pure take/pass response, false for any doubling decision
// (including "Double/Take", "No Double"). Mirrors Go engine.IsResponseCubeAction.
/** @param {string | null | undefined} action */
export function isResponseCubeAction(action) {
    const s = squash(action);
    if (s.includes('double') || s.includes('toogood')) return false; // double, double/take, double/pass, nodouble, redouble
    return s === 'dt' || s === 'dp' || s.includes('take') || s.includes('pass') || s.includes('drop');
}

/**
 * A cube action as a match recorded it, in the reader's language; as it stands when this build
 * does not know it. A lone take or drop is the answer, not the doubling decision.
 * @param {string | null | undefined} action
 * @param {(key: string) => string} t
 */
export function playedCubeActionText(action, t) {
    const double = () => t('transcript.double');
    switch (squash(action)) {
        case 'double':
        case 'redouble':
            return double();
        case 'take':
            return t('transcript.takes');
        case 'pass':
        case 'drop':
            return t('transcript.drops');
        case 'beaver':
            return t('cube.beaver');
        case 'doublebeaver':
            return `${double()}/${t('cube.beaver')}`;
        case 'doubletake':
            return t('analysis.doubleTake');
        case 'doublepass':
            return t('analysis.doublePass');
        case 'nodouble':
        case 'noredouble':
            return t('analysis.noDouble');
        default:
            return action ?? '';
    }
}
