<script>
    import { tick } from 'svelte';
    import { logger } from '../utils/logger.js';
    let { visible = false } = $props();

    import { currentPositionIndexStore } from '../stores/uiStore';
    import { positionStore } from '../stores/positionStore';
    import { GetCommentsByPosition, SearchComments, LoadAnalysis, LoadPosition, AddComment, UpdateCommentEntry, TrashCommentEntry, Tags, RecommendedTags } from '../../wailsjs/go/database/Database.js';
    import { GetCommentAuthor } from '../../wailsjs/go/main/Config.js';
    import { MODAL, openModal } from '../stores/uiStore';
    import { analysisStore, selectedMoveStore } from '../stores/analysisStore';
    import { t, tMsg } from '../i18n';
    import { writingOnScreen, readOfLibrary, isLibraryLeft } from '../stores/groupActivityStore.js';
    import { setStatusBarMessage } from '../services/databaseService.js';
    import { formatDateTime } from '../utils/format.js';
    import PanelHeader from './panels/PanelHeader.svelte';
    import EmptyState from './panels/EmptyState.svelte';

    /** @type {import('../../wailsjs/go/models').domain.CommentEntry[]} */
    let allComments = $state([]);
    let searchQuery = $state('');
    /** @type {import('../../wailsjs/go/models').domain.CommentEntry[]} */
    let displayedComments = $state([]);
    // « Votre nom »: the thread of a position lists the user's own comments first.
    let myName = $state('');
    /** @type {HTMLElement | undefined} */
    let feedEl;
    /** @type {HTMLTextAreaElement | undefined} */
    let promptEl;
    /** @type {number | null} */
    let editingCommentId = $state(null);
    let editingText = $state('');
    let promptText = $state('');

    // Autocomplétion des `#tags` : ceux de cette base d'abord (pour réécrire le
    // même), puis le vocabulaire recommandé.
    /** @type {string[]} */
    let tagVocabulary = $state([]);
    /** @type {string[]} */
    let tagSuggestions = $state([]);
    let tagSuggestionIndex = $state(0);
    let tagWordStart = -1;

    async function loadTagVocabulary() {
        try {
            const [used, recommended] = await Promise.all([Tags(), RecommendedTags()]);
            // Un objet, pas un Set (svelte/prefer-svelte-reactivity) : dédoublonnage local.
            /** @type {Record<string, boolean>} */
            const seen = {};
            const out = [];
            for (const entry of used || []) {
                if (!seen[entry.tag]) {
                    seen[entry.tag] = true;
                    out.push(entry.tag);
                }
            }
            for (const tag of recommended || []) {
                if (!seen[tag]) {
                    seen[tag] = true;
                    out.push(tag);
                }
            }
            tagVocabulary = out;
        } catch (error) {
            logger.error('could not read the tag vocabulary:', error);
            tagVocabulary = [];
        }
    }

    /**
     * Suggestions pour le mot en cours, délimité par des espaces comme la recherche par tag.
     */
    function refreshTagSuggestions() {
        const el = promptEl;
        if (!el) return;
        const caret = el.selectionStart ?? promptText.length;
        const before = promptText.slice(0, caret);
        const start = Math.max(before.lastIndexOf(' '), before.lastIndexOf('\n')) + 1;
        const word = before.slice(start);
        if (!word.startsWith('#') || word.length < 1) {
            tagSuggestions = [];
            return;
        }
        tagWordStart = start;
        const prefix = word.toLowerCase();
        tagSuggestions = tagVocabulary.filter((t) => t.startsWith(prefix) && t !== prefix).slice(0, 8);
        tagSuggestionIndex = 0;
    }

    /** @param {string} tag */
    function applyTagSuggestion(tag) {
        const el = promptEl;
        const caret = el?.selectionStart ?? promptText.length;
        promptText = promptText.slice(0, tagWordStart) + tag + ' ' + promptText.slice(caret);
        tagSuggestions = [];
        void tick().then(() => {
            if (!el) return;
            const pos = tagWordStart + tag.length + 1;
            el.focus();
            el.setSelectionRange(pos, pos);
        });
    }

    $effect(() => {
        if (visible) {
            loadComments();
            loadTagVocabulary();
            GetCommentAuthor()
                .then((n) => (myName = n || ''))
                .catch(() => (myName = ''));
            if (promptEl) promptEl.focus();
        }
    });
    // Reload comments when displayed position changes
    $effect(() => {
        if (visible && $positionStore && $positionStore.id) {
            loadComments();
        }
    });
    $effect(() => {
        if (searchQuery.trim()) {
            filterComments(searchQuery.trim());
        } else {
            displayedComments = ownFirst(allComments, myName);
        }
    });

    /**
     * Own comments first, each group keeping the server's order. Without a name
     * set, nothing is "mine" and the order is untouched.
     * @param {any[]} list
     * @param {string} me
     */
    function ownFirst(list, me) {
        if (!me) return list;
        return [...list.filter((c) => c.author === me), ...list.filter((c) => c.author !== me)];
    }

    // Provenance: 'user', 'xg'/'gnubg'/'bgf' or 'unknown'; the user's own notes get no badge.
    function originLabel(/** @type {string} */ origin) {
        switch (origin) {
            case 'xg':
                return $t('comment.originXG');
            case 'gnubg':
                return $t('comment.originGnuBG');
            case 'bgf':
                return $t('comment.originBGF');
            case 'unknown':
                return $t('comment.originUnknown');
            default:
                return '';
        }
    }

    function originTitle(/** @type {string} */ origin) {
        switch (origin) {
            case 'xg':
                return $t('comment.originTitleXG');
            case 'gnubg':
                return $t('comment.originTitleGnuBG');
            case 'bgf':
                return $t('comment.originTitleBGF');
            case 'unknown':
                return $t('comment.originTitleUnknown');
            default:
                return '';
        }
    }

    async function loadComments() {
        // Only allComments here: the search $effect owns displayedComments, and
        // reading what this (possibly synchronous) pass writes would loop.
        try {
            const pos = $positionStore;
            if (pos && pos.id) {
                allComments = (await readOfLibrary(() => GetCommentsByPosition(pos.id))) || [];
            } else {
                allComments = [];
            }
        } catch (error) {
            if (isLibraryLeft(error)) return;
            logger.error('Error loading comments:', error);
            allComments = [];
        }
    }

    async function filterComments(/** @type {string} */ q) {
        try {
            displayedComments = (await readOfLibrary(() => SearchComments(q))) || [];
        } catch (_error) {
            if (isLibraryLeft(_error)) return;
            displayedComments = [];
        }
    }

    async function navigateToComment(/** @type {import('../../wailsjs/go/models').domain.CommentEntry} */ comment) {
        try {
            const position = await LoadPosition(comment.positionId);
            if (position) {
                positionStore.set(position);
                currentPositionIndexStore.set(-1);
                try {
                    const analysis = await LoadAnalysis(comment.positionId);
                    if (analysis) {
                        analysisStore.set(/** @type {import('../stores/analysisStore.js').AnalysisRecord} */ (analysis));
                    }
                } catch (_e) {
                    /* ignored */
                }
                selectedMoveStore.set(null);
            }
        } catch (error) {
            logger.error('Error navigating to comment position:', error);
        }
    }

    /**
     * Sends a write naming rows of the library on screen by id, unless a switch of library is in
     * flight: the id would name a row of the library coming. Whether it was sent.
     * @param {() => Promise<unknown>} write
     */
    async function sendOnScreen(write) {
        const sent = await writingOnScreen(async () => {
            await write();
            return true;
        });
        if (!sent) setStatusBarMessage(tMsg('libraryGroups.switching'));
        return sent === true;
    }

    async function addNewComment() {
        const pos = $positionStore;
        if (!pos || !pos.id) return;
        const text = promptText.trim();
        if (!text) return;
        try {
            if (!(await sendOnScreen(() => AddComment(pos.id, text)))) return;
            promptText = '';
            await loadComments();
            // Scroll feed to top (newest first)
            if (feedEl) feedEl.scrollTop = 0;
        } catch (error) {
            logger.error('Error adding comment:', error);
        }
    }

    function handlePromptKeyDown(/** @type {KeyboardEvent} */ event) {
        // La liste ne capte que ses touches ; le reste va à la saisie.
        if (tagSuggestions.length > 0) {
            if (event.key === 'ArrowDown') {
                event.preventDefault();
                event.stopPropagation();
                tagSuggestionIndex = (tagSuggestionIndex + 1) % tagSuggestions.length;
                return;
            }
            if (event.key === 'ArrowUp') {
                event.preventDefault();
                event.stopPropagation();
                tagSuggestionIndex = (tagSuggestionIndex - 1 + tagSuggestions.length) % tagSuggestions.length;
                return;
            }
            if (event.key === 'Tab' || (event.key === 'Enter' && !event.shiftKey)) {
                event.preventDefault();
                event.stopPropagation();
                applyTagSuggestion(tagSuggestions[tagSuggestionIndex]);
                return;
            }
            if (event.key === 'Escape') {
                event.preventDefault();
                event.stopPropagation();
                tagSuggestions = [];
                return;
            }
        }
        if (event.key === 'Enter' && !event.shiftKey) {
            event.stopPropagation();
            event.preventDefault();
            addNewComment();
        } else if (event.key === 'Escape') {
            event.stopPropagation();
            /** @type {HTMLElement} */ (event.currentTarget).blur();
        }
    }

    async function startEditComment(/** @type {import('../../wailsjs/go/models').domain.CommentEntry} */ comment) {
        editingCommentId = comment.id;
        editingText = comment.text;
        // Move focus into the edit textarea so keystrokes go to the field and
        // don't leak to global keyboard shortcuts (board navigation, etc.).
        await tick();
        const el = /** @type {HTMLTextAreaElement | null} */ (document.querySelector('.msg-edit-input'));
        if (el) {
            el.focus();
            el.setSelectionRange(el.value.length, el.value.length);
        }
    }

    async function saveEditedComment(/** @type {import('../../wailsjs/go/models').domain.CommentEntry} */ comment) {
        editingCommentId = null;
        if (editingText !== comment.text) {
            try {
                const text = editingText;
                if (!(await sendOnScreen(() => UpdateCommentEntry(comment.id, text)))) return;
                await loadComments();
            } catch (error) {
                logger.error('Error saving edited comment:', error);
            }
        }
    }

    function handleEditKeyDown(/** @type {KeyboardEvent} */ event, /** @type {import('../../wailsjs/go/models').domain.CommentEntry} */ comment) {
        if (event.key === 'Enter' && !event.shiftKey) {
            event.stopPropagation();
            event.preventDefault();
            saveEditedComment(comment);
        } else if (event.key === 'Escape') {
            event.stopPropagation();
            editingCommentId = null;
        }
    }

    async function deleteComment(/** @type {import('../../wailsjs/go/models').domain.CommentEntry} */ comment, /** @type {Event} */ event) {
        event.stopPropagation();
        try {
            // Through the trash: restorable from the `trash` command.
            if (!(await sendOnScreen(() => TrashCommentEntry(comment.id)))) return;
            await loadComments();
        } catch (error) {
            logger.error('Error deleting comment:', error);
        }
    }

    // Reactive formatter: depends on $t so labels re-render on language change.
    let formatDate = $derived((/** @type {string} */ dateStr) => {
        if (!dateStr) return '';
        try {
            // SQLite CURRENT_TIMESTAMP returns "YYYY-MM-DD HH:MM:SS" which some
            // JS engines can't parse. Replace the space with 'T' and add 'Z' for UTC.
            const normalized = dateStr.includes('T') ? dateStr : dateStr.replace(' ', 'T') + 'Z';
            const d = new Date(normalized);
            const now = new Date();
            const diffMs = now.getTime() - d.getTime();
            const diffMin = Math.floor(diffMs / 60000);
            if (diffMin < 1) return $t('comment.justNow');
            if (diffMin < 60) return $t('comment.minutesAgo', { n: diffMin });
            const diffHr = Math.floor(diffMin / 60);
            if (diffHr < 24) return $t('comment.hoursAgo', { n: diffHr });
            return formatDateTime(d, { day: '2-digit', month: '2-digit', year: '2-digit', hour: '2-digit', minute: '2-digit' });
        } catch {
            return '';
        }
    });

    function handleSearchKeyDown(/** @type {KeyboardEvent} */ event) {
        if (event.key === 'Escape') {
            event.stopPropagation();
            /** @type {HTMLElement} */ (event.currentTarget).blur();
        }
    }
</script>

<div class="comment-panel">
    <PanelHeader>
        <span class="search-icon">⌕</span>
        <input type="text" bind:value={searchQuery} placeholder={$t('comment.searchPlaceholder')} onkeydown={handleSearchKeyDown} class="search-input" />
        {#if searchQuery}
            <button
                class="clear-btn"
                onclick={() => {
                    searchQuery = '';
                }}
            >
                ×
            </button>
        {/if}
        {#snippet actions()}
            <button type="button" class="tag-vocabulary-button" onclick={() => openModal(MODAL.TAGS)} title={$t('tags.title')}>#</button>
        {/snippet}
    </PanelHeader>

    <!-- Message feed -->
    <div class="feed" bind:this={feedEl}>
        {#if displayedComments.length === 0}
            <EmptyState text={searchQuery.trim() ? $t('comment.noMatches') : $t('comment.noComments')} actions={false} />
        {:else}
            {#each displayedComments as comment (comment.id)}
                {#if editingCommentId === comment.id}
                    <div class="msg editing">
                        <textarea class="msg-edit-input" bind:value={editingText} onkeydown={(e) => handleEditKeyDown(e, comment)} onblur={() => saveEditedComment(comment)} rows="2"></textarea>
                    </div>
                {:else}
                    <div class="msg" role="button" tabindex="-1" onclick={() => navigateToComment(comment)} onkeydown={() => {}}>
                        <div class="msg-header">
                            <span class="msg-date">
                                {comment.modifiedAt && comment.modifiedAt !== comment.createdAt ? formatDate(comment.modifiedAt) + ' ' + $t('comment.editedSuffix') : formatDate(comment.createdAt)}
                            </span>
                            {#if comment.author}
                                <span class="msg-author">{comment.author}{myName && comment.author === myName ? ' (' + $t('comment.you') + ')' : ''}</span>
                            {/if}
                            <!-- A producer's seal: whose note it is, and whether its words are still the signed ones. -->
                            {#if comment.signer && !comment.signer.fingerprint}
                                <span class="msg-signer unverified" title={$t('comment.signatureUnreadableTitle')}>⚠ {$t('comment.signatureUnreadable')}</span>
                            {:else if comment.signer}
                                <!-- The fingerprint, not the name, tells an issuer from a namesake. -->
                                <span
                                    class="msg-signer"
                                    class:unverified={!comment.signer.verified}
                                    title={$t(comment.signer.verified ? 'comment.signerVerifiedTitle' : 'comment.signerUnverifiedTitle', {
                                        name: comment.signer.name,
                                        fingerprint: comment.signer.fingerprint
                                    })}
                                >
                                    {comment.signer.verified ? '✓' : '⚠'}
                                    {$t('comment.signedBy', { name: comment.signer.name || comment.signer.fingerprint })}
                                    <span class="msg-fingerprint">{comment.signer.fingerprint}</span>{comment.signer.verified ? '' : ' — ' + $t('comment.signerUnverified')}
                                </span>
                            {/if}
                            <!-- Only for a note the user did not write. -->
                            {#if originLabel(comment.origin)}
                                <span class="msg-origin" title={originTitle(comment.origin)}>{originLabel(comment.origin)}</span>
                            {/if}
                        </div>
                        <div class="msg-text">{comment.text}</div>
                        <div class="msg-footer">
                            <button
                                class="msg-action msg-edit"
                                onclick={(e) => {
                                    e.stopPropagation();
                                    (() => startEditComment(comment))();
                                }}
                                title={$t('common.edit')}
                            >
                                ✎
                            </button>
                            <button
                                class="msg-action msg-delete"
                                onclick={(e) => {
                                    e.stopPropagation();
                                    ((e) => deleteComment(comment, e))(e);
                                }}
                                title={$t('common.delete')}
                            >
                                ×
                            </button>
                        </div>
                    </div>
                {/if}
            {/each}
        {/if}
    </div>

    <!-- Prompt -->
    <div class="prompt">
        {#if tagSuggestions.length > 0}
            <ul class="tag-suggestions" role="listbox" aria-label={$t('tags.suggestionsLabel')}>
                {#each tagSuggestions as tag, i (tag)}
                    <li>
                        <button type="button" class="tag-suggestion" class:selected={i === tagSuggestionIndex} onmousedown={(e) => e.preventDefault()} onclick={() => applyTagSuggestion(tag)}>
                            {tag}
                        </button>
                    </li>
                {/each}
            </ul>
        {/if}
        <textarea
            id="commentTextArea"
            bind:this={promptEl}
            bind:value={promptText}
            placeholder={$t('comment.promptPlaceholder')}
            onkeydown={handlePromptKeyDown}
            oninput={refreshTagSuggestions}
            onblur={() => (tagSuggestions = [])}
            rows="2"></textarea>
    </div>
</div>

<style>
    .tag-suggestions {
        position: absolute;
        bottom: 100%;
        left: 0;
        list-style: none;
        margin: 0 0 0.2em 0;
        padding: 0.2em;
        background: var(--color-surface);
        border: 1px solid var(--color-border);
        z-index: 10;
        max-height: 12em;
        overflow-y: auto;
    }

    .tag-suggestion {
        border: none;
        background: none;
        cursor: pointer;
        padding: 0.1em 0.4em;
        width: 100%;
        text-align: left;
    }

    .tag-suggestion.selected {
        background: var(--color-surface-alt);
        font-weight: 600;
    }

    .tag-vocabulary-button {
        cursor: pointer;
        padding: 0 var(--space-2);
    }

    .comment-panel {
        height: 100%;
        display: flex;
        flex-direction: column;
        overflow: hidden;
        background-color: var(--color-surface);
        font-size: var(--font-size-base);
    }

    /* Search, in the header strip */
    .search-icon {
        color: var(--color-text-muted);
        font-size: var(--font-size-base);
        flex-shrink: 0;
    }
    .search-input {
        flex: 1;
        border: none;
        outline: none;
        background: transparent;
        font-size: var(--font-size-small);
        color: var(--color-text);
        padding: 2px 0;
    }
    .clear-btn {
        border: none;
        background: none;
        color: var(--color-text-muted);
        cursor: pointer;
        font-size: var(--font-size-base);
        padding: 0 2px;
        line-height: 1;
    }
    .clear-btn:hover {
        color: var(--color-text);
    }

    /* Feed */
    .feed {
        flex: 1;
        overflow-y: auto;
        padding: 4px 8px;
    }

    .msg {
        padding: 6px 10px;
        margin-bottom: 4px;
        background: var(--color-surface-alt);
        border-radius: 10px 10px 10px 2px;
        cursor: pointer;
        transition: background 0.1s;
        position: relative;
    }
    .msg:hover {
        background: color-mix(in srgb, var(--color-primary) 8%, var(--color-surface-alt));
    }
    .msg.editing {
        background: color-mix(in srgb, var(--color-mark) 10%, var(--color-surface));
        cursor: default;
        border-radius: 6px;
    }

    .msg-text {
        font-size: var(--font-size-base);
        color: var(--color-text);
        white-space: pre-wrap;
        word-break: break-word;
        line-height: 1.35;
        text-align: left;
    }

    .msg-header {
        display: flex;
        align-items: baseline;
        gap: var(--space-1);
        margin-bottom: 2px;
    }
    .msg-date {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        font-style: italic;
    }
    .msg-author {
        font-size: var(--font-size-small);
        font-weight: 600;
        color: var(--color-text);
    }
    .msg-signer {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        margin-left: var(--space-1);
    }
    .msg-fingerprint {
        font-family: monospace;
        opacity: 0.8;
    }
    .msg-signer.unverified {
        color: var(--color-danger);
        font-weight: 600;
    }
    .msg-origin {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        padding: 0 var(--space-1);
        margin-left: var(--space-1);
        white-space: nowrap;
    }
    .msg-footer {
        display: flex;
        align-items: center;
        justify-content: flex-end;
        gap: 4px;
        margin-top: 3px;
    }
    .msg-action {
        border: none;
        background: none;
        color: var(--color-text-muted);
        cursor: pointer;
        font-size: var(--font-size-title);
        padding: 2px 6px;
        line-height: 1;
        border-radius: 4px;
        transition:
            background 0.1s,
            color 0.1s;
    }
    .msg-edit:hover {
        color: var(--color-primary);
        background: color-mix(in srgb, var(--color-primary) 12%, transparent);
    }
    .msg-delete:hover {
        color: var(--color-danger);
        background: color-mix(in srgb, var(--color-danger) 12%, transparent);
    }

    .msg-edit-input {
        width: 100%;
        box-sizing: border-box;
        padding: 4px 6px;
        border: 1px solid var(--color-border);
        border-radius: 4px;
        font-size: var(--font-size-base);
        font-family: inherit;
        line-height: 1.35;
        resize: none;
        outline: none;
    }
    .msg-edit-input:focus {
        border-color: var(--color-primary);
    }

    /* Prompt */
    .prompt {
        flex-shrink: 0;
        border-top: 1px solid var(--color-border);
        padding: 4px 8px;
        background: var(--color-surface-alt);
        /* La liste de suggestions se pose au-dessus de la saisie. */
        position: relative;
        display: flex;
        align-items: flex-start;
        gap: 0.3em;
    }
    .prompt textarea {
        width: 100%;
        box-sizing: border-box;
        padding: 6px 8px;
        border: 1px solid var(--color-border);
        border-radius: 6px;
        outline: none;
        resize: none;
        background: var(--color-surface);
        color: inherit;
        font-size: var(--font-size-base);
        line-height: 1.35;
        font-family: inherit;
    }
    .prompt textarea:focus {
        border-color: var(--color-primary);
    }
</style>
