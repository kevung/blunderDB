// Shared table-header sort-toggle logic, factored out of the per-panel
// handleSort functions (MatchPanel, TournamentPanel, AnalysisPanel) which had
// each reimplemented the same click-to-cycle behaviour.

/**
 * Clicking the sorted column cycles asc → desc → (tristate) unsorted, else asc; another column
 * starts at `defaultDir`.
 *
 * @param {string|null} curColumn   currently sorted column (null = unsorted)
 * @param {'asc'|'desc'} curDirection current direction
 * @param {string} column           the clicked column
 * @param {{tristate?: boolean, defaultDir?: 'asc'|'desc'}} [opts]
 *   tristate  — a third click on the same column clears the sort (default false)
 *   defaultDir — direction when switching to a different column (default 'asc')
 * @returns {{column: string|null, direction: 'asc'|'desc'}}
 */
export function nextSort(curColumn, curDirection, column, opts = {}) {
    const { tristate = false, defaultDir = 'asc' } = opts;
    if (curColumn === column) {
        if (curDirection === 'asc') return { column, direction: 'desc' };
        if (tristate) return { column: null, direction: 'asc' };
        return { column, direction: 'asc' };
    }
    return { column, direction: defaultDir };
}

// Several criteria at once: a plain click sorts on one column, Shift+click adds the column as the
// next criterion (or reverses it when it is already one). The criteria are an ordered list of
// `{ column, direction }`; the first is the most significant.

/**
 * @param {{column: string, direction: 'asc'|'desc'}[]} keys current criteria
 * @param {string} column the clicked column
 * @param {{additive?: boolean, defaultDir?: 'asc'|'desc'}} [opts]
 *   additive   — Shift+click: append the column, or reverse it if already present
 *   defaultDir — direction a column starts with
 * @returns {{column: string, direction: 'asc'|'desc'}[]}
 */
export function nextSortKeys(keys, column, opts = {}) {
    const { additive = false, defaultDir = 'asc' } = opts;
    if (additive) {
        if (keys.some((k) => k.column === column)) {
            return keys.map((k) => (k.column === column ? { column, direction: k.direction === 'asc' ? 'desc' : 'asc' } : k));
        }
        return [...keys, { column, direction: defaultDir }];
    }
    if (keys.length === 1 && keys[0].column === column) {
        const next = nextSort(column, keys[0].direction, column, { defaultDir });
        return [{ column, direction: next.direction }];
    }
    return [{ column, direction: defaultDir }];
}

/**
 * The 1-based rank of a column among the criteria, shown in its header; 0 when it is not one or
 * when it is the only one (a rank means nothing without a second criterion).
 * @param {{column: string}[]} keys
 * @param {string} column
 */
export function sortRank(keys, column) {
    if (keys.length < 2) return 0;
    return keys.findIndex((k) => k.column === column) + 1;
}

/**
 * A comparator applying the criteria in order. `columns[column]` gives `{ key, type }` where type
 * is 'number' or 'string'; a criterion on an unknown column is skipped.
 * @param {{column: string, direction: 'asc'|'desc'}[]} keys
 * @param {Record<string, {key: string, type: string, rank?: (value: any) => number}>} columns
 * @returns {(a: any, b: any) => number}
 */
export function compareByKeys(keys, columns) {
    return (a, b) => {
        for (const { column, direction } of keys) {
            const col = columns[column];
            if (!col) continue;
            let cmp;
            if (col.rank) cmp = col.rank(a[col.key]) - col.rank(b[col.key]);
            else if (col.type === 'number') cmp = (a[col.key] || 0) - (b[col.key] || 0);
            else cmp = String(a[col.key] || '').localeCompare(String(b[col.key] || ''));
            if (cmp !== 0) return direction === 'asc' ? cmp : -cmp;
        }
        return 0;
    };
}
