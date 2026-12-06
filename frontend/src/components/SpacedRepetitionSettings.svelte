<script>
    import { onMount } from 'svelte';
    import { t } from '../i18n';
    import { logger } from '../utils/logger.js';
    import { loadDefaults, saveDefaults, DEFAULT_SETTINGS } from '../services/ankiService.js';

    // The library defaults of every deck (ADR-0123): a deck that does not own
    // a setting follows the value here, so a change applies to it at once.
    let settings = $state({ ...DEFAULT_SETTINGS });
    // Checkbox + number, as in a deck's settings: no cap (null) and 0 differ.
    let newLimited = $state(true);
    let newPerDay = $state(50);
    let sessionLimited = $state(false);
    let sessionLimit = $state(20);
    let error = $state('');

    onMount(async () => {
        settings = await loadDefaults();
        newLimited = settings.newPerDay !== null;
        if (newLimited) newPerDay = /** @type {number} */ (settings.newPerDay);
        sessionLimited = settings.sessionLimit !== null;
        if (sessionLimited) sessionLimit = /** @type {number} */ (settings.sessionLimit);
    });

    const count = (/** @type {number} */ v) => Math.max(0, Math.trunc(Number(v) || 0));

    async function save() {
        const next = {
            ...settings,
            newPerDay: newLimited ? count(newPerDay) : null,
            sessionLimit: sessionLimited ? count(sessionLimit) : null,
            dayStartHour: Math.min(23, count(settings.dayStartHour))
        };
        try {
            await saveDefaults(/** @type {any} */ (next));
            settings = next;
            error = '';
        } catch (e) {
            logger.error('SpacedRepetitionSettings: save failed', e);
            error = String(e);
        }
    }
</script>

<div class="srs-settings">
    <p class="setting-note">{$t('config.srsDefaultsHint')}</p>
    <div class="setting-row">
        <label>
            <input type="checkbox" data-testid="srs-new-limited" bind:checked={newLimited} onchange={save} />
            {$t('anki.limitNewPerDay')}
        </label>
        {#if newLimited}
            <input type="number" data-testid="srs-new-per-day" bind:value={newPerDay} min="0" max="9999" step="1" onchange={save} />
        {/if}
    </div>
    <div class="setting-row">
        <label>
            <input type="checkbox" data-testid="srs-session-limited" bind:checked={sessionLimited} onchange={save} />
            {$t('anki.limitSession')}
        </label>
        {#if sessionLimited}
            <input type="number" data-testid="srs-session-limit" bind:value={sessionLimit} min="0" max="9999" step="1" onchange={save} />
        {/if}
    </div>
    <div class="setting-row">
        <label for="srs-day-start">{$t('anki.dayStartHour')}</label>
        <input id="srs-day-start" type="number" bind:value={settings.dayStartHour} min="0" max="23" step="1" onchange={save} />
    </div>
    <div class="setting-row">
        <label for="srs-retention">{$t('anki.retentionTarget')}</label>
        <input id="srs-retention" type="number" bind:value={settings.requestRetention} min="0.7" max="0.99" step="0.01" onchange={save} />
        <span class="setting-note">{Math.round(settings.requestRetention * 100)}%</span>
    </div>
    <div class="setting-row">
        <label for="srs-max-interval">{$t('anki.maxInterval')}</label>
        <input id="srs-max-interval" type="number" bind:value={settings.maximumInterval} min="1" max="36500" step="1" onchange={save} />
    </div>
    <div class="setting-row">
        <label>
            <input type="checkbox" bind:checked={settings.enableFuzz} onchange={save} />
            {$t('anki.enableFuzz')}
        </label>
    </div>
    {#if error}
        <p class="setting-note error" role="alert">{error}</p>
    {/if}
</div>
