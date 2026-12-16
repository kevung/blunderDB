<script>
    // Header strip above the board: the reviewed match in MATCH mode, otherwise
    // the position's provenance (GetPositionProvenance) — nothing when no match
    // references it, the first match plus a "+N" badge when several do (dedup).
    import { matchContextStore, positionStore } from '../stores/positionStore';
    import { transcriptionInfoStore } from '../stores/transcriptionStore.js';
    import { GetMatchByID, GetPositionProvenance } from '../../wailsjs/go/database/Database.js';
    import { boardColorsStore } from '../stores/boardColorsStore';
    import { t } from '../i18n';
    import { boardBannerKeyStore } from '../services/boardSituation.js';
    import { logger } from '../utils/logger.js';
    import { formatDate as formatDateI18n } from '../utils/format.js';
    import { SvelteSet } from 'svelte/reactivity';
    import { groupIdsStore } from '../stores/groupActivityStore.js';
    import PlayerStatsLink from './PlayerStatsLink.svelte';
    import { ArkID } from '../../wailsjs/go/gui/App.js';
    import { arkidDisplayStore, arkHighlightStore } from '../stores/arkidStore.js';
    import { splitArkID } from '../utils/arkBestiary.js';
    import { copyArkID } from '../services/clipboardService.js';
    import { openModal, MODAL } from '../stores/uiStore.js';
    import { openMatchAtPosition, openMatchListInPanel } from '../services/positionLoader.js';

    let match = $state(/** @type {import('../../wailsjs/go/models').domain.Match | null} */ (null));
    // Other matches this position also came from (provenance is one-to-many).
    /** @type {import('../../wailsjs/go/models').domain.Match[]} */
    let otherMatches = $state([]);
    // Cache key: 'm<id>' in match mode, 'p<id>' for a studied position's provenance.
    /** @type {string | null} */
    let loadedKey = $state(null);

    // Cached by key: navigating within a match or redrawing does not refetch.
    $effect(() => {
        const ctx = $matchContextStore;
        if (ctx.isMatchMode && ctx.matchID) {
            const key = 'm' + ctx.matchID;
            if (loadedKey === key) return;
            const wantID = ctx.matchID;
            GetMatchByID(wantID)
                .then((m) => {
                    if ($matchContextStore.matchID === wantID) {
                        match = m;
                        otherMatches = [];
                        loadedKey = key;
                    }
                })
                .catch((e) => {
                    logger.error('MatchInfoBar: failed to load match', e);
                    match = null;
                });
            return;
        }

        // Provenance of the studied position (only real, saved positions).
        const posID = $positionStore?.id;
        if (!posID || posID <= 0) {
            match = null;
            otherMatches = [];
            loadedKey = null;
            return;
        }
        const key = 'p' + posID;
        if (loadedKey === key) return;
        const wantID = posID;
        GetPositionProvenance(wantID)
            .then((matches) => {
                // Ignore a stale response if the user navigated on, or entered a match.
                if ($positionStore?.id !== wantID || $matchContextStore.isMatchMode) return;
                match = matches && matches.length > 0 ? matches[0] : null;
                otherMatches = matches && matches.length > 1 ? matches.slice(1) : [];
                loadedKey = key;
            })
            .catch((e) => {
                logger.error('MatchInfoBar: failed to load provenance', e);
                match = null;
                otherMatches = [];
            });
    });

    // Prefer the live names from the context store (always present) and fall
    // back to the fetched match.
    let player1Name = $derived($matchContextStore.player1Name || match?.player1_name || $transcriptionInfoStore?.player1 || '');
    let player2Name = $derived($matchContextStore.player2Name || match?.player2_name || $transcriptionInfoStore?.player2 || '');

    /** A name links to its statistics once a stored match carries it; a transcription's does not yet. */
    let namesStored = $derived(!!match);

    /** @param {string | null | undefined} value */
    function formatDate(value) {
        if (!value) return '';
        const d = new Date(value);
        // Guard against Go's zero time (year 0001) and invalid dates.
        if (isNaN(d.getTime()) || d.getFullYear() < 1900) return '';
        return formatDateI18n(d);
    }

    // Metadata in display order, empties omitted, tournament first; deduped
    // case-insensitively since tournament_name and event are often equal.
    let metaParts = $derived.by(() => {
        const raw = [
            match?.tournament_name,
            match?.event,
            match?.location,
            match?.round,
            formatDate(match?.match_date),
            match && match.match_length > 0 ? `${match.match_length}${$t('matchInfo.points')}` : ''
        ];
        const seen = new SvelteSet();
        const out = [];
        for (const v of raw) {
            const s = v == null ? '' : String(v).trim();
            if (!s) continue;
            const key = s.toLowerCase();
            if (seen.has(key)) continue;
            seen.add(key);
            out.push(s);
        }
        return out;
    });

    // Tooltip listing the other matches the (deduplicated) position came from.
    // Data only — player names — so it needs no translation.
    let otherMatchesTitle = $derived(otherMatches.map((m) => `${m.player1_name} ${$t('matchInfo.vs')} ${m.player2_name}`).join('\n'));

    // Outside MATCH mode the bar describes a stored position's provenance, and opens it; in MATCH
    // mode the match is already open.
    let provenance = $derived(!$matchContextStore.isMatchMode && match && $positionStore?.id > 0 ? { positionId: $positionStore.id, matchId: match.id } : null);

    // Troisième contexte : un brouillon en cours de frappe (ux.md §5, ADR-0048
    // décision 2). Le panneau pose ces faits ; rien n'est dérivé ici.
    let draftInfo = $derived($transcriptionInfoStore);

    let draftParts = $derived.by(() => {
        const info = draftInfo;
        if (!info) return [];
        const out = [$t(info.lengthKey, info.lengthParams)];
        if (info.score) out.push($t('transcription.score', { a: info.score[0], b: info.score[1] }));
        if (info.crawford) out.push($t('transcription.crawford'));
        out.push($t('transcription.gameNumber', { n: info.gameNumber }));
        out.push($t(info.cubeKey, info.cubeParams));
        return out;
    });

    // Visible in match mode, whenever a studied position resolves to a match, or
    // while a transcription draft is open.
    // Hidden while the board shows a scratch board (search, evaluation): the bar would describe
    // a position that is not on screen.
    let matchVisible = $derived(!$boardBannerKeyStore && (($matchContextStore.isMatchMode && !!$matchContextStore.matchID) || !!match || !!draftInfo));

    // The ArkID of the position on the board, when the settings ask for it: on a scratch board
    // too, whose position is the one on screen.
    let arkOn = $derived($arkidDisplayStore.bar === 'always');
    let arkExpanded = $derived($arkidDisplayStore.form === 'expanded');
    let arkid = $state('');
    $effect(() => {
        if (!arkOn) {
            arkid = '';
            return;
        }
        const pos = /** @type {any} */ ($positionStore);
        let stale = false;
        ArkID(pos, arkExpanded)
            .then((s) => {
                if (!stale) arkid = s;
            })
            .catch(() => {
                if (!stale) arkid = '';
            });
        return () => {
            stale = true;
        };
    });
    // Each character of the ArkID, with the letter it designates on the board: the squares of the
    // gates and the rest, the cube's x. A score's c (Crawford) designates nothing.
    let arkChars = $derived(
        splitArkID(arkid).flatMap((f) =>
            [...f.text].map((ch) => ({
                ch,
                field: f.field,
                letter: (f.field === 'gates' || f.field === 'rest') && /[a-zA-Z]/.test(ch) ? ch : f.field === 'cube' && /[xX]/.test(ch) ? 'X' : null
            }))
        )
    );
    $effect(() => () => arkHighlightStore.set(null));

    let visible = $derived(matchVisible || (arkOn && !!arkid));

    // With several libraries open the bar's place is kept even when it has nothing to say, so that
    // moving from one group to another never moves the board.
    let reserved = $derived($groupIdsStore.length > 1);

    // Board.svelte measures only on 'resize': dispatch one (after a rAF, once the
    // layout has reflowed) when the bar appears or goes.
    $effect(() => {
        visible; // tracked dep
        reserved;
        requestAnimationFrame(() => window.dispatchEvent(new Event('resize')));
    });
</script>

{#if visible}
    <div class="match-info-bar" data-testid="match-info-bar">
        {#if matchVisible}
            <span class="player">
                <span class="disc" style="background:{$boardColorsStore.checker1}; --disc-edge:{$boardColorsStore.outline};"></span>
                <span class="name">
                    {#if namesStored}<PlayerStatsLink name={player1Name} />{:else}{player1Name}{/if}
                </span>
            </span>
            <span class="vs">{$t('matchInfo.vs')}</span>
            <span class="player">
                <span class="disc" style="background:{$boardColorsStore.checker2}; --disc-edge:{$boardColorsStore.outline};"></span>
                <span class="name">
                    {#if namesStored}<PlayerStatsLink name={player2Name} />{:else}{player2Name}{/if}
                </span>
            </span>
            {#if metaParts.length > 0}
                <span class="sep">·</span>
                {#if provenance}
                    <button
                        type="button"
                        class="meta link"
                        data-testid="match-info-open"
                        title={$t('matchInfo.openMatch')}
                        onclick={() => openMatchAtPosition(provenance.positionId, provenance.matchId)}
                    >
                        {metaParts.join(' · ')}
                    </button>
                {:else}
                    <span class="meta">{metaParts.join(' · ')}</span>
                {/if}
            {/if}
            {#if otherMatches.length > 0}
                {#if provenance}
                    <button
                        type="button"
                        class="more link"
                        data-testid="match-info-more"
                        title={$t('matchInfo.openMatchList', { n: otherMatches.length + 1 }) + '\n' + otherMatchesTitle}
                        onclick={() => openMatchListInPanel([...(match ? [match.id] : []), ...otherMatches.map((m) => m.id)])}
                    >
                        +{otherMatches.length}
                    </button>
                {:else}
                    <span class="more" title={otherMatchesTitle}>+{otherMatches.length}</span>
                {/if}
            {/if}
            {#if draftInfo}
                <span class="sep">·</span>
                <span class="meta" data-testid="match-info-draft">{draftParts.join(' · ')}</span>
                <span class="on-roll">{draftInfo.onRoll}</span>
            {/if}
        {/if}
        {#if arkOn && arkid}
            <span class="arkid-pill" data-testid="arkid-pill">
                <button
                    type="button"
                    class="arkid-copy"
                    title={$t('actions.copyArkID')}
                    onclick={() => copyArkID(arkExpanded)}
                    onpointerover={(e) => arkHighlightStore.set(/** @type {HTMLElement} */ (e.target).dataset?.letter ?? null)}
                    onpointerleave={() => arkHighlightStore.set(null)}
                >
                    {#each arkChars as c, i (i)}<span class="f-{c.field}" class:hl={c.letter !== null && c.letter === $arkHighlightStore} data-letter={c.letter ?? undefined}>{c.ch}</span>{/each}
                </button>
                <button type="button" class="arkid-info" title={$t('arkid.sheetTitle')} aria-label={$t('arkid.sheetTitle')} onclick={() => openModal(MODAL.ARKID)}>ⓘ</button>
            </span>
        {/if}
    </div>
{:else if reserved}
    <div class="match-info-bar" data-testid="match-info-slot" aria-hidden="true"></div>
{/if}

<style>
    .match-info-bar {
        display: flex;
        align-items: center;
        gap: 6px;
        width: 100%;
        box-sizing: border-box;
        padding: 2px 10px;
        height: 22px;
        flex-shrink: 0;
        background: var(--color-surface-alt);
        border-bottom: 1px solid var(--color-border);
        font-size: var(--font-size-base);
        font-family: var(--font-family-ui);
        color: var(--color-text-muted);
        user-select: none;
        overflow: hidden;
        white-space: nowrap;
    }

    /* Le camp au trait est le seul fait de la barre qu'on relit à chaque tour :
       il porte le poids que les six autres n'ont pas. */
    .on-roll {
        flex-shrink: 0;
        color: var(--color-text);
        font-weight: 600;
    }

    .player {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        flex-shrink: 0;
    }

    .disc {
        width: 9px;
        height: 9px;
        border-radius: 50%;
        border: 1px solid var(--disc-edge);
        box-shadow: 0 0 0 1px var(--color-control-border);
        flex-shrink: 0;
    }

    .name {
        font-weight: 600;
        color: var(--color-text);
    }

    .vs {
        color: var(--color-text-muted);
        flex-shrink: 0;
    }

    .sep {
        color: var(--color-text-muted);
        flex-shrink: 0;
    }

    .meta {
        overflow: hidden;
        text-overflow: ellipsis;
    }

    /* A button that reads as text, like a player's name; no `font: inherit` (ADR-0008). */
    .link {
        background: none;
        border: none;
        padding: 0;
        color: inherit;
        cursor: pointer;
    }
    .meta.link:hover {
        color: var(--color-primary);
        text-decoration: underline dotted;
    }
    .more.link {
        padding: 0 5px;
        background: color-mix(in srgb, var(--color-text) 10%, var(--color-surface-alt));
    }
    .more.link:hover {
        color: var(--color-primary);
    }

    .arkid-pill {
        display: inline-flex;
        align-items: center;
        gap: 2px;
        margin-left: auto;
        flex-shrink: 0;
    }

    .arkid-copy,
    .arkid-info {
        border: none;
        background: none;
        padding: 0 3px;
        cursor: pointer;
        color: var(--color-text);
    }

    .arkid-copy {
        font-family: var(--font-family-mono);
        font-weight: 600;
        border-radius: 8px;
        background: color-mix(in srgb, var(--color-text) 8%, var(--color-surface-alt));
    }

    .arkid-copy:hover {
        background: color-mix(in srgb, var(--color-text) 14%, var(--color-surface-alt));
    }

    .arkid-info {
        color: var(--color-text-muted);
    }

    .arkid-copy .hl {
        background: var(--color-mark);
        color: var(--color-on-mark);
        border-radius: 2px;
    }

    .f-score {
        color: var(--color-primary);
    }
    .f-dice {
        color: var(--color-series-2);
    }
    .f-cube {
        color: var(--color-series-3);
    }
    .f-gates {
        color: var(--color-success);
    }
    .f-rest {
        color: var(--color-warning);
    }

    .more {
        flex-shrink: 0;
        padding: 0 5px;
        border-radius: 8px;
        background: color-mix(in srgb, var(--color-text) 10%, var(--color-surface-alt));
        color: var(--color-text);
        font-size: var(--font-size-small);
        font-weight: 600;
        cursor: default;
    }
</style>
