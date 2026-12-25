<script>
    import { depthText } from '../utils/depthLabel.js';
    import { t } from '../i18n';
    import { checkerRows, formatEquity } from '../utils/analysisRows.js';
    import { candidateMarksHits } from '../utils/moveNotation.js';
    import { rolloutFor, rolloutPlayedBy } from '../utils/rolloutRows.js';

    // Lays out ranked checker-move candidates for AnalysisPanel and EvalPanel;
    // sorting, selection and highlighting stay with the caller, cells come from
    // utils/analysisRows.js.
    // showProvenance (ADR-0018 rule 4): EvalPanel hides depth/engine columns.
    // baseline (ADR-0018 rules 2, 3): the pre-roll vector as a pinned row in the
    // move rows' frame — not a candidate, no error figure (ADR-0010).
    // isMoney (ADR-0016 point 6): the equity header's referential; undefined keeps it plain.
    // projection (ADR-0048 decision 4): `judge` (nine columns) or `identify`
    // (move, equity, error), defined in utils/analysisRows.js.
    // showDepth: a depth column for a list whose rows come from several depths (EvalPanel after
    // a targeted re-run); a list at one depth names it once, above the table.
    // deltas (Map play → equity change): the Δ column after a re-run, empty for the plays it
    // did not touch; null, no column.
    // selectedMoves: the plays picked for a rollout (Ctrl/Shift+click), highlighted with selectedMove.
    // rollouts (utils/rolloutRows.js): a play that was rolled out carries its result in a last
    // column, which only exists when one has; the full detail is the cell's tooltip.
    let {
        moves = [],
        sortKeys = [{ column: 'equity', direction: 'desc' }],
        selectedMove = null,
        isPlayedMove = () => false,
        onSort = () => {},
        onRowClick = () => {},
        onRowContextMenu = undefined,
        selectedMoves = [],
        rollouts = null,
        // The position the moves are played from: a row finds its rollout by the board it leaves.
        position = null,
        // Double-clic : valider (ADR-0048 décision 11) ; le simple clic sélectionne.
        onRowDblClick = undefined,
        // Survol d'une ligne (le coup), puis null à la sortie : le plateau peut montrer ses flèches.
        onRowHover = undefined,
        showProvenance = true,
        baseline = null,
        isMoney = undefined,
        projection = 'judge',
        showDepth = false,
        deltas = null
    } = $props();

    let depthCol = $derived(showDepth && !(showProvenance && projection !== 'identify'));
    let deltaCol = $derived(!!deltas);
    /** @param {number | undefined} d */
    const deltaCell = (d) => (d === undefined ? '' : `${d >= 0 ? '+' : '−'}${Math.abs(d).toFixed(3)}`);

    let block = $derived(
        checkerRows(moves, {
            t: $t,
            isPlayedMove: /** @type {(move: any) => boolean} */ (isPlayedMove),
            showProvenance,
            baseline,
            isMoney,
            projection: /** @type {'judge' | 'identify'} */ (projection)
        })
    );

    // Each engine of the table writes its hits or never does: a row's play is replayed in its
    // engine's dialect.
    let engineMarks = $derived(candidateMarksHits(moves));
    /** @param {any} move */
    const rolloutOf = (move) => rolloutFor(rollouts, move?.move, engineMarks[move?.analysisEngine ?? ''] ?? false, position);
    let showRollout = $derived(!!rollouts && rollouts.size > 0 && block.rows.some((row) => rolloutOf(row.move)));
    let rolloutHeader = $derived(isMoney === true ? $t('rollout.columnMoney') : isMoney === false ? $t('rollout.columnMatch') : $t('rollout.column'));

    /** @param {number} v */
    const spread = (v) => (Number.isFinite(v) ? v.toFixed(3) : '');

    /** The cell: equity ± its 95 % half-width, in the scale of the equity column (ADR-0019). */
    /** @param {any} entry */
    function rolloutCell(entry) {
        if (!entry) return '';
        return `${formatEquity(entry.candidate.equity) ?? ''} ±${spread(entry.candidate.ci95)}`;
    }

    /** What the cell's tooltip says: the figures, then the Configuration they came from. */
    /** @param {any} entry */
    function rolloutTitle(entry) {
        if (!entry) return undefined;
        const c = entry.candidate;
        const r = entry.record;
        const lines = [
            entry.live ? $t('rollout.live') : [rolloutPlayedBy(r?.analysisEngine), r?.analysisDepth || $t('rollout.title')].filter(Boolean).join(' · '),
            `${$t('rollout.ci95')} ±${spread(c.ci95)} · ${$t('rollout.stdErr', { value: spread(c.stdErr) })}`,
            `${$t('rollout.games')} ${c.games}${c.jsd > 0 ? ` · ${$t('rollout.jsd')} ${c.jsd.toFixed(1)}` : ''}`
        ];
        if (r) {
            lines.push(r.stop === 'jsd' ? $t('rollout.stopJsd') : $t('rollout.stopMax', { games: r.games }));
            if (r.cubefulBias) lines.push($t('rollout.cubefulBias'));
            if (r.exactBearoff) lines.push($t('rollout.exactBearoff'));
            lines.push(`${$t('rollout.configuration')} — ${r.analysisEngine ?? ''}`, r.signature ?? '');
        }
        return lines.filter(Boolean).join('\n');
    }

    /**
     * Shift+click picks a range of rows; without this the browser also extends
     * the page's text selection up to the row.
     * @param {MouseEvent} e
     */
    function preventShiftExtend(e) {
        if (e.shiftKey) e.preventDefault();
    }

    /** @param {string} move */
    const isPicked = (move) => selectedMove === move || selectedMoves.includes(move);

    // The equity column never carried an indicator (it is the default sort,
    // and the arrow would sit on it at every opening); the others do.
    /** @param {string} column */
    // With several criteria every one carries its rank, the equity column included.
    function getSortIndicator(column) {
        const key = sortKeys.find((k) => k.column === column);
        if (!key || (column === 'equity' && sortKeys.length < 2)) return '';
        const rank = sortKeys.length > 1 ? sortKeys.indexOf(key) + 1 : '';
        return (key.direction === 'asc' ? ' ▲' : ' ▼') + rank;
    }
</script>

<div class="checker-scroll">
    <table class="checker-table" class:identify={projection === 'identify'}>
        <thead>
            <tr>
                {#each block.columns as column, i (column)}
                    <th
                        class="sortable"
                        onmousedown={preventShiftExtend}
                        title={block.headerTitles?.[i] || undefined}
                        class:active-sort={sortKeys.some((k) => k.column === column)}
                        onclick={(e) => {
                            e.stopPropagation();
                            onSort(column, e.shiftKey);
                        }}
                    >
                        {block.header[i]}{getSortIndicator(column)}
                    </th>
                {/each}
                {#if depthCol}
                    <th>{$t('analysis.depth')}</th>
                {/if}
                {#if deltaCol}
                    <th title={$t('analysis.hintEquityDelta')}>{$t('analysis.equityDelta')}</th>
                {/if}
                {#if showRollout}
                    <th class="rollout-col" title={$t('rollout.columnHint')}>{rolloutHeader}</th>
                {/if}
            </tr>
        </thead>
        {#if block.baseline}
            <tbody>
                <tr class="baseline-row" title={$t('eval.baselineTooltip')}>
                    <td class="baseline-label">{block.baseline.label}</td>
                    {#each block.baseline.cells as cell, i (i)}
                        <td>{cell}</td>
                    {/each}
                    {#if depthCol}<td></td>{/if}
                    {#if deltaCol}<td></td>{/if}
                </tr>
            </tbody>
        {/if}
        <tbody>
            {#each block.rows as row (row.key)}
                {@const rolled = showRollout ? rolloutOf(row.move) : undefined}
                <tr
                    class:selected={isPicked(row.move.move)}
                    class:played={row.highlight}
                    data-move={row.move.move}
                    onmousedown={preventShiftExtend}
                    onclick={(e) => onRowClick(row.move, e)}
                    ondblclick={() => onRowDblClick?.(row.move)}
                    oncontextmenu={onRowContextMenu ? (e) => onRowContextMenu(row.move, e) : undefined}
                    onmouseenter={onRowHover ? () => onRowHover(row.move) : undefined}
                    onmouseleave={onRowHover ? () => onRowHover(null) : undefined}
                >
                    <td>
                        {row.label}{#if row.shallow && !depthCol}<span class="shallow" data-testid="row-shallow">{row.shallow}</span>{/if}
                    </td>
                    {#each row.cells as cell, i (i)}
                        <td title={row.engineTitle && i === row.cells.length - 1 ? row.engineTitle : undefined}>{cell}</td>
                    {/each}
                    {#if depthCol}
                        <td data-testid="row-depth">{depthText(row.move.analysisDepth)}</td>
                    {/if}
                    {#if deltaCol}
                        <td data-testid="row-delta">{deltaCell(deltas?.get(row.move.move))}</td>
                    {/if}
                    {#if showRollout}
                        <td class="rollout-col" class:live={rolled?.live} title={rolloutTitle(rolled)} data-testid={rolled ? 'rollout-cell' : undefined}>{rolloutCell(rolled)}</td>
                    {/if}
                </tr>
            {/each}
        </tbody>
    </table>
</div>

<style>
    .checker-scroll {
        width: 100%;
    }

    /* Rows are picked with Ctrl/Shift+click and right-click: the cells must not
       be selected as text along the way. */
    /* Columns at their content from the start edge, the leftover width left over (ADR-0021,
       ADR-0085): spread over the panel, the numbers drifted away from their move. */
    .checker-table {
        font-size: var(--font-size-base);
        border-collapse: collapse;
        user-select: none;
    }

    /* The move reads from the start, the numbers line up on their units (ADR-0085, G4). */
    th,
    td {
        padding: 2px 10px;
        text-align: right;
        white-space: nowrap;
        font-variant-numeric: tabular-nums;
    }

    th {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        text-transform: uppercase;
        letter-spacing: 0.3px;
        font-weight: 600;
        height: 24px;
        box-sizing: border-box;
        vertical-align: middle;
        background: var(--color-surface);
        /* EvalPanel's own scroll region is this table's list — the header
           stays readable while the rows scroll under it (ADR-0017). */
        position: sticky;
        top: 0;
        z-index: 2;
    }

    th:nth-child(1) {
        width: 150px;
    }

    th:nth-child(1),
    td:nth-child(1) {
        text-align: left;
    }

    th:nth-child(n + 2) {
        width: 60px;
    }

    /* `identify` : la notation prend la place libre (un double se tronquait à 150 px). */
    .checker-table.identify th:nth-child(1) {
        width: auto;
    }

    .checker-table th:nth-child(3),
    .checker-table td:nth-child(3),
    .checker-table th:nth-child(6),
    .checker-table td:nth-child(6),
    .checker-table th:nth-child(9),
    .checker-table td:nth-child(9) {
        border-right: 2px solid var(--color-border);
    }

    tbody:last-of-type tr:not(:first-child) td {
        border-top: 1px solid var(--color-border);
    }

    tbody:last-of-type tr:nth-child(even) {
        background-color: var(--color-surface-alt);
    }

    .checker-table tr.selected {
        background-color: color-mix(in srgb, var(--color-primary) 30%, var(--color-surface)) !important;
        font-weight: bold;
    }

    .checker-table tr.played {
        background-color: var(--color-played) !important;
    }

    .checker-table tr.played.selected {
        background-color: color-mix(in srgb, var(--color-primary) 38%, var(--color-surface)) !important;
    }

    tbody:last-of-type tr:hover {
        background-color: color-mix(in srgb, var(--color-primary) 8%, var(--color-surface));
    }

    /* Baseline row (ADR-0018 rules 2/3): a muted reference, closed by a heavy
       rule, pinned under the sticky header at the header's height. */
    .baseline-row td {
        height: 24px;
        box-sizing: border-box;
        vertical-align: middle;
        background: var(--color-surface-alt);
        color: var(--color-text-muted);
        font-style: italic;
        border-bottom: 2px solid var(--color-border);
        position: sticky;
        top: 24px;
        z-index: 1;
    }

    .baseline-label {
        font-size: var(--font-size-small);
        font-weight: 600;
    }

    .shallow {
        margin-left: 6px;
        color: var(--color-text-muted);
        font-size: var(--font-size-small);
    }

    .rollout-col {
        border-left: 2px solid var(--color-border);
    }

    td.rollout-col.live {
        color: var(--color-text-muted);
        font-style: italic;
    }

    .sortable {
        cursor: pointer;
        user-select: none;
    }

    .sortable:hover {
        color: var(--color-primary);
    }

    .active-sort {
        color: var(--color-primary);
    }

    @container (max-width: 600px) {
        .checker-scroll {
            overflow-x: auto;
        }

        .checker-table:not(.identify) {
            min-width: 560px;
        }
    }
</style>
