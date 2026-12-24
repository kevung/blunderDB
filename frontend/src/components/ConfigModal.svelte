<script>
    import AssistantSettings from './AssistantSettings.svelte';
    import CorpusSettings from './CorpusSettings.svelte';
    import SpacedRepetitionSettings from './SpacedRepetitionSettings.svelte';
    import SyncSettings from './SyncSettings.svelte';
    import METSettings from './METSettings.svelte';
    import RolloutSettings from './RolloutSettings.svelte';
    import MaintenanceSettings from './MaintenanceSettings.svelte';
    import { get } from 'svelte/store';
    import { configInitialTabStore, statusBarTextStore, pageStepStore, PAGE_STEPS, openModal, MODAL } from '../stores/uiStore';
    import { setPageStep } from '../services/pageStepSetting.js';
    import Modal from './Modal.svelte';
    import { t, language, setLanguage, LOCALES, LANGUAGE_LABELS } from '../i18n';
    import { boardColorsStore, setBoardColor, resetBoardColors } from '../stores/boardColorsStore';
    import { uiScaleStore, setUIScale, previewUIScale, MIN_UI_SCALE, MAX_UI_SCALE, UI_SCALE_STEP } from '../stores/uiScaleStore';
    import { panelPositionStore, setPanelPosition, PANEL_BOTTOM, PANEL_SIDE, PANEL_AUTO } from '../stores/panelLayoutStore';
    import { confirmAction } from '../services/confirmService.js';
    import { databasePathStore } from '../stores/databaseStore.js';
    import { refreshLibraryCounts } from '../stores/libraryCountsStore.js';
    import { loadLibrarySettings, saveLibrarySettings, mpToEquity, equityToMP, THRESHOLD_PRESETS, DEFAULT_SETTINGS } from '../services/librarySettingsService.js';
    import {
        GetIssuerIdentity,
        SetIssuerName,
        ExportIssuerIdentity,
        PickIdentityFile,
        ImportIssuerIdentity,
        RegenerateIssuerIdentity,
        BearoffStatus,
        BearoffPlan,
        GenerateBearoffTable,
        PauseBearoffGeneration,
        CancelBearoffGeneration,
        DiscardBearoffCheckpoint,
        DeleteBearoffTable,
        OpenBearoffFileDialog,
        OpenLogsFolder,
        OpenPositionFolderDialog,
        SuggestWatchFolder
    } from '../../wailsjs/go/gui/App.js';
    import { GetBearoffTSPath, SaveBearoffTSPath, GetBearoffRate, SaveBearoffRate, GetBearoffCores, SaveBearoffCores } from '../../wailsjs/go/main/Config.js';
    import { bearoffProgressStore, bearoffErrorStore, remainingSeconds } from '../stores/bearoffStore.js';
    import {
        GetDisplaySettings,
        SaveDisplayEngine,
        GetMapMatchLength,
        SaveMapMatchLength,
        GetAnalysisSettings,
        SaveAnalysisEngine,
        GetGammonNetDisplayPly,
        SaveGammonNetDisplayPly,
        GetGammonNetTranscriptionPly,
        SaveGammonNetTranscriptionPly,
        GetGammonNetPruneK,
        SaveGammonNetPruneK,
        GetGammonNetCandidates,
        SaveGammonNetCandidates,
        GetGammonNetAutoAnalyze,
        GetWatchFolder,
        SaveGammonNetAutoAnalyze,
        GetCheckForUpdates,
        SaveCheckForUpdates,
        GetLikeLimit,
        GetCommentAuthor,
        SaveCommentAuthor,
        SaveLikeLimit,
        GetLikeMaxDistance,
        GetLikeMaxOrder,
        SaveLikeMaxDistance
    } from '../../wailsjs/go/main/Config.js';
    import { GAMMONNET, NO_CHOICE, loadEngines } from '../services/analysisEngines.js';
    import EngineLevelSelect from './EngineLevelSelect.svelte';
    import { watchStatusStore } from '../stores/watchStore.js';
    import { themeStore, setTheme } from '../stores/themeStore.js';
    import { duelAnimationStore, duelClickValidateStore } from '../stores/duelStore.js';
    import { setDuelAnimation, setDuelClickValidate } from '../services/duelBoardSettings.js';
    import { ANIMATION_SPEEDS, hopSeconds } from '../services/duelFlight.js';
    import { THEME_NAMES } from '../utils/themes.js';
    import { IMAGE_EXPORT_MODES } from '../utils/exportPalette.js';
    import { imageExportStore, setImageExport } from '../services/imageExportSetting.js';
    import { pasteOrientationStore, setPasteOrientation, PASTE_ORIENTATIONS } from '../services/pasteOrientationSetting.js';
    import { saveWatchSetting, refreshWatchStatus } from '../services/watchService.js';
    import { EventsOn } from '../../wailsjs/runtime/runtime.js';
    import { onDestroy } from 'svelte';
    import { logger } from '../utils/logger.js';
    import { arkidDisplayStore, ARKID_BARS, ARKID_FORMS, BOARD_LABELS } from '../stores/arkidStore.js';
    import { VISION_AVAILABLE } from '../vision/available.js';
    import { transcriptionPriorStore, setPriorOn } from '../stores/transcriptionStore.js';
    import { setArkIDDisplay } from '../services/arkidSettings.js';

    let { visible = false, onClose } = $props();

    // Created on the first watermarked export, never by opening settings (ADR-0007).
    let identity = $state(/** @type {import('../../wailsjs/go/models').domain.IssuerIdentityInfo | null} */ (null));
    let identityPassphrase = $state('');
    let identityMessage = $state('');
    let identityError = $state('');
    // Two-step: the first click explains what regenerating does and does not do.
    let confirmingRegenerate = $state(false);

    // One tab per concern, each with its own action area and one primary button in place.
    const TABS = [
        { id: 'interface', labelKey: 'config.interface' },
        { id: 'colors', labelKey: 'config.colors' },
        { id: 'duel', labelKey: 'config.duelTitle' },
        { id: 'library', labelKey: 'config.libraryTitle' },
        { id: 'maintenance', labelKey: 'maintenance.title' },
        { id: 'corpus', labelKey: 'config.corpusTitle' },
        { id: 'srs', labelKey: 'config.srsTitle' },
        { id: 'bearoff', labelKey: 'config.bearoffTitle' },
        { id: 'gammonnet', labelKey: 'config.gammonnetTitle' },
        { id: 'watch', labelKey: 'config.watchTitle' },
        { id: 'assistant', labelKey: 'config.assistantTitle' },
        { id: 'sync', labelKey: 'config.syncTitle' },
        { id: 'identity', labelKey: 'config.identityTitle' },
        { id: 'arkid', labelKey: 'config.arkidTitle' }
    ];
    let activeTab = $state('interface');
    const ANIMATION_LABELS = { off: 'duel.animationOff', fast: 'duel.animationFast', normal: 'duel.animationNormal', slow: 'duel.animationSlow' };
    // The one scrolling box is shared by every tab; each tab's offset is kept aside so a tab
    // reopens where it was left, and a tab never seen starts at the top.
    let tabBody = $state(/** @type {HTMLDivElement | null} */ (null));
    let shownTab = 'interface';
    /** @type {Record<string, number>} */
    let tabScroll = {};

    $effect.pre(() => {
        const next = activeTab;
        if (next === shownTab) return;
        if (tabBody) tabScroll[shownTab] = tabBody.scrollTop;
        shownTab = next;
    });

    $effect(() => {
        const next = activeTab;
        if (tabBody) tabBody.scrollTop = tabScroll[next] ?? 0;
    });

    $effect(() => {
        if (!visible) tabScroll = {};
    });

    $effect(() => {
        if (visible) {
            // A caller may request a specific tab (Eval panel → Bearoff).
            const requested = get(configInitialTabStore);
            if (requested) {
                activeTab = requested;
                configInitialTabStore.set(null);
            }
            identityMessage = '';
            identityError = '';
            confirmingRegenerate = false;
            GetIssuerIdentity()
                .then((info) => (identity = info))
                .catch((error) => logger.error('Error loading issuer identity:', error));
        }
    });

    async function renameIdentity(/** @type {Event & { currentTarget: HTMLInputElement }} */ event) {
        const name = event.currentTarget.value.trim();
        if (!name || name === identity?.name) return;
        try {
            identity = await SetIssuerName(name);
            identityMessage = '';
            identityError = '';
        } catch (error) {
            identityError = String(error);
        }
    }

    async function exportIdentity() {
        identityMessage = '';
        identityError = '';
        try {
            const path = await ExportIssuerIdentity(identityPassphrase);
            if (!path) return; // dialog cancelled
            identity = await GetIssuerIdentity();
            identityPassphrase = '';
            identityMessage = $t('config.identityExported', { path });
        } catch (error) {
            identityError = String(error);
        }
    }

    async function regenerateIdentity() {
        identityMessage = '';
        identityError = '';
        try {
            identity = await RegenerateIssuerIdentity(identity?.name ?? '');
            confirmingRegenerate = false;
            identityMessage = $t('config.identityRegenerated', { fingerprint: identity.fingerprint });
        } catch (error) {
            identityError = String(error);
        }
    }

    async function importIdentity() {
        identityMessage = '';
        identityError = '';
        try {
            const pick = await PickIdentityFile();
            if (pick.cancelled) return;
            if (pick.needsPassphrase && !identityPassphrase) {
                identityError = $t('config.identityPassphraseNeeded');
                return;
            }
            identity = await ImportIssuerIdentity(pick.path, identityPassphrase);
            identityPassphrase = '';
            identityMessage = $t('config.identityImported', { name: identity.name });
        } catch (error) {
            identityError = String(error);
        }
    }

    // Réglages de `like` (ADR-0112). Le plafond se compte en jets ; zéro vaut
    // la valeur par défaut, et au-delà de l'ordre que Go sert la recherche
    // refuse : le maximum se lit là, pas recopié ici.
    const MAX_LIKE_LIMIT = 500;
    let maxLikeOrder = $state(0);
    let commentAuthor = $state('');

    async function onCommentAuthorChange(/** @type {Event & { currentTarget: HTMLInputElement }} */ event) {
        commentAuthor = event.currentTarget.value;
        await SaveCommentAuthor(commentAuthor);
        commentAuthor = await GetCommentAuthor();
    }

    let likeLimit = $state(30);
    let likeMaxDistance = $state(0);

    async function onLikeLimitChange(/** @type {Event & { currentTarget: HTMLInputElement }} */ event) {
        const field = event.currentTarget;
        const n = parseInt(field.value, 10);
        if (Number.isFinite(n)) likeLimit = Math.min(Math.max(n, 1), MAX_LIKE_LIMIT);
        // An unchanged state does not repaint the field: it would keep showing the refused text.
        field.value = String(likeLimit);
        if (Number.isFinite(n)) await SaveLikeLimit(likeLimit);
    }

    async function onLikeMaxDistanceChange(/** @type {Event & { currentTarget: HTMLInputElement }} */ event) {
        const field = event.currentTarget;
        // Before the order is known, the clamp would save 0 whatever was typed.
        if (maxLikeOrder === 0) return;
        const n = parseInt(field.value, 10);
        if (Number.isFinite(n)) likeMaxDistance = Math.min(Math.max(n, 0), maxLikeOrder);
        field.value = String(likeMaxDistance);
        if (Number.isFinite(n)) await SaveLikeMaxDistance(likeMaxDistance);
    }

    // Board colour settings, in display order. Each maps a store key to a label.
    const COLOR_SETTINGS = [
        { key: 'background', labelKey: 'config.colorBackground' },
        { key: 'border', labelKey: 'config.colorBorder' },
        { key: 'point1', labelKey: 'config.colorPoint1' },
        { key: 'point2', labelKey: 'config.colorPoint2' },
        { key: 'checker1', labelKey: 'config.colorChecker1' },
        { key: 'checker2', labelKey: 'config.colorChecker2' },
        { key: 'dice', labelKey: 'config.colorDice' },
        { key: 'diceDot', labelKey: 'config.colorDiceDot' },
        { key: 'cube', labelKey: 'config.colorCube' },
        { key: 'bar', labelKey: 'config.colorBar' },
        { key: 'outline', labelKey: 'config.colorOutline' }
    ];

    function onLanguageChange(/** @type {Event & { currentTarget: HTMLSelectElement }} */ event) {
        setLanguage(event.currentTarget.value);
    }

    function onColorChange(/** @type {string} */ key, /** @type {Event & { currentTarget: HTMLInputElement }} */ event) {
        setBoardColor(key, event.currentTarget.value);
    }

    // CSS-zoom preview while dragging...
    function onUIScaleInput(/** @type {Event & { currentTarget: HTMLInputElement }} */ event) {
        previewUIScale(Number(event.currentTarget.value));
    }

    // ...and the expensive board re-fit + persistence only once, on release.
    function onUIScaleChange(/** @type {Event & { currentTarget: HTMLInputElement }} */ event) {
        setUIScale(Number(event.currentTarget.value));
    }

    const PANEL_POSITION_OPTIONS = [
        { value: PANEL_BOTTOM, labelKey: 'config.panelPositionBottom' },
        { value: PANEL_SIDE, labelKey: 'config.panelPositionSide' },
        { value: PANEL_AUTO, labelKey: 'config.panelPositionAuto' }
    ];

    function onPanelPositionChange(/** @type {Event & { currentTarget: HTMLSelectElement }} */ event) {
        setPanelPosition(event.currentTarget.value);
    }

    // Bearoff tab (ADR-0027): tables are generated here, their cost shown first.
    /** @type {any} */
    let bearoff = $state(null);
    /** @type {any} */
    let bearoffPlan = $state(null);
    let bearoffExternal = $state('');
    // Domain label ("TS-06-11", "OS-08"): one picker for both kinds.
    let bearoffDomain = $state('TS-06-11');
    let bearoffCores = $state(0);
    let bearoffRate = $state(0);
    // A run outlives this modal, so its progress lives in a store.
    const bearoffProgress = bearoffProgressStore;
    const bearoffErrorStoreRef = bearoffErrorStore;

    async function refreshBearoff() {
        try {
            bearoff = await BearoffStatus();
            bearoffExternal = await GetBearoffTSPath();
            bearoffRate = await GetBearoffRate();
            const cores = await GetBearoffCores();
            if (bearoffCores === 0 && cores > 0) bearoffCores = cores;
            bearoffPlan = await BearoffPlan(bearoffRate, bearoffCores);
        } catch (error) {
            logger.error('Error loading bearoff status:', error);
        }
    }

    $effect(() => {
        if (visible) {
            bearoffErrorStore.set('');
            refreshBearoff();
        }
    });

    let bearoffSelected = $derived(bearoffPlan?.candidates?.find((/** @type {any} */ c) => c.domain === bearoffDomain) ?? null);

    // Any paused run, whatever the domain.
    let bearoffInterrupted = $derived(bearoffPlan?.candidates?.filter((/** @type {any} */ c) => c.interrupted) ?? []);

    // Remaining time on a ticking clock, so it counts down between reports.
    let bearoffNow = $state(Date.now());
    $effect(() => {
        if (!$bearoffProgress) return;
        const id = setInterval(() => (bearoffNow = Date.now()), 1000);
        return () => clearInterval(id);
    });
    let bearoffRemaining = $derived(remainingSeconds($bearoffProgress, bearoffNow));

    /** @param {number} n */
    function bearoffBytes(n) {
        if (!n) return '—';
        if (n >= 1e9) return `${(n / 1e9).toFixed(1)} ${get(t)('config.bearoffGB')}`;
        return `${Math.round(n / 1e6)} ${get(t)('config.bearoffMB')}`;
    }

    /** @param {number|null} seconds */
    function bearoffDuration(seconds) {
        if (!seconds || seconds < 0) return '—';
        if (seconds < 90) return get(t)('config.bearoffSeconds', { n: Math.max(1, Math.round(seconds)) });
        if (seconds < 5400) return get(t)('config.bearoffMinutes', { n: Math.round(seconds / 60) });
        return get(t)('config.bearoffHours', { n: (seconds / 3600).toFixed(1) });
    }

    /** @param {any} candidate */
    async function startBearoffGeneration(candidate = bearoffSelected) {
        if (!candidate) return;
        bearoffErrorStore.set('');
        bearoffProgressStore.set({ domain: '', done: 0, total: 0, startedAt: Date.now(), firstDone: 0 });
        try {
            await SaveBearoffCores(bearoffCores);
            await GenerateBearoffTable(candidate.kind, candidate.points, candidate.checkers, bearoffCores);
        } catch (error) {
            bearoffErrorStore.set(String(error));
            bearoffProgressStore.set(null);
        }
    }

    // Pause keeps the checkpoint, Cancel does not: separate handlers.
    async function pauseBearoffGeneration() {
        try {
            await PauseBearoffGeneration();
        } finally {
            bearoffProgressStore.set(null);
            await refreshBearoff();
        }
    }

    async function cancelBearoffGeneration() {
        try {
            await CancelBearoffGeneration();
        } finally {
            bearoffProgressStore.set(null);
            await refreshBearoff();
        }
    }

    /** @param {number} checkers */
    async function discardBearoffCheckpoint(checkers) {
        try {
            await DiscardBearoffCheckpoint(6, checkers);
        } finally {
            await refreshBearoff();
        }
    }

    /** @param {string} name */
    async function deleteBearoffTable(name) {
        if (!(await confirmAction(get(t)('config.confirmDeleteBearoff', { name }), { confirmLabel: get(t)('common.delete') }))) return;
        bearoffErrorStore.set('');
        try {
            await DeleteBearoffTable(name);
            await refreshBearoff();
        } catch (error) {
            bearoffErrorStore.set(String(error));
        }
    }

    // Opt-in update check, off by default.
    let checkForUpdates = $state(false);

    async function refreshCheckForUpdates() {
        try {
            checkForUpdates = await GetCheckForUpdates();
        } catch (error) {
            logger.error('Error loading check-for-updates setting:', error);
        }
    }

    async function refreshLikeSettings() {
        try {
            commentAuthor = await GetCommentAuthor();
            likeLimit = await GetLikeLimit();
            likeMaxDistance = await GetLikeMaxDistance();
            maxLikeOrder = await GetLikeMaxOrder();
        } catch (error) {
            logger.error('Error loading the neighbour-ranking settings:', error);
        }
    }

    $effect(() => {
        if (visible) {
            refreshCheckForUpdates();
            refreshLikeSettings();
        }
    });

    function onCheckForUpdatesChange(/** @type {Event & { currentTarget: HTMLInputElement }} */ event) {
        checkForUpdates = event.currentTarget.checked;
        SaveCheckForUpdates(checkForUpdates).catch((error) => logger.error('Error saving check-for-updates setting:', error));
    }

    const unsubBearoff = [
        EventsOn('bearoff:progress', (p) => {
            bearoffProgressStore.update((cur) => {
                // Time from the first report, excluding the successor-list set-up.
                if (!cur || cur.domain !== p.domain) {
                    return { ...p, startedAt: Date.now(), firstDone: p.done };
                }
                return { ...cur, ...p };
            });
        }),
        EventsOn('bearoff:done', (d) => {
            bearoffProgressStore.set(null);
            bearoffErrorStore.set('');
            // Keep this machine's measured rate for the next estimate.
            if (d?.rate > 0) {
                SaveBearoffRate(d.rate).catch((error) => logger.error('Error saving the bearoff rate:', error));
            }
            refreshBearoff();
        }),
        EventsOn('bearoff:error', (e) => {
            bearoffProgressStore.set(null);
            bearoffErrorStore.set(e?.message ?? String(e));
            refreshBearoff();
        })
    ];
    onDestroy(() => unsubBearoff.forEach((off) => off && off()));

    // Seuils de la bibliothèque (ADR-0046) : saisis en équité, stockés en
    // millipoints (conversion dans le service). Validés à la sortie du champ ;
    // le stockage refuse une paire incohérente et fournit le message.
    let librarySettings = $state({ ...DEFAULT_SETTINGS });
    let libraryError = $state('');

    $effect(() => {
        if (!visible) return;
        void $databasePathStore;
        if (!$databasePathStore) {
            librarySettings = { ...DEFAULT_SETTINGS };
            return;
        }
        loadLibrarySettings().then((s) => (librarySettings = s));
    });

    /**
     * @param {'errorThresholdMP'|'blunderThresholdMP'} key
     * @param {Event} event
     */
    async function onThresholdChange(key, event) {
        const target = /** @type {HTMLInputElement} */ (event.currentTarget);
        const mp = equityToMP(target.value);
        await applyLibrarySettings({ ...librarySettings, [key]: mp });
        // A refused pair restores the previous settings object, which does not repaint the field.
        target.value = mpToEquity(librarySettings[key]).toFixed(3);
    }

    /** @param {{errorThresholdMP: number, blunderThresholdMP: number}} next */
    async function applyLibrarySettings(next) {
        const previous = librarySettings;
        try {
            librarySettings = await saveLibrarySettings(next);
            libraryError = '';
            // Le compteur de blunders de la barre d'état doit relire le seuil.
            await refreshLibraryCounts();
        } catch (error) {
            librarySettings = previous;
            libraryError = String(error);
        }
    }

    // Opens the GUI log folder ($XDG_STATE_HOME/blunderDB, internal/applog):
    // stderr is invisible when launched without a terminal.
    async function openLogsFolder() {
        try {
            await OpenLogsFolder();
        } catch (error) {
            statusBarTextStore.set(String(error));
        }
    }

    async function pickBearoffExternal() {
        bearoffErrorStore.set('');
        try {
            const path = await OpenBearoffFileDialog();
            if (!path) return;
            await SaveBearoffTSPath(path);
            await refreshBearoff();
        } catch (error) {
            bearoffErrorStore.set(String(error));
        }
    }

    async function clearBearoffExternal() {
        bearoffErrorStore.set('');
        try {
            await SaveBearoffTSPath('');
            await refreshBearoff();
        } catch (error) {
            bearoffErrorStore.set(String(error));
        }
    }

    // The engines (ADR-0128): one for the live panel, one for what the batch
    // writes; the rest is gammonNet's own (ADR-0011). Loaded when the tab becomes visible.
    let engines = $state(/** @type {import('../services/analysisEngines.js').AnalysisEngine[]} */ ([]));
    let displayEngine = $state(NO_CHOICE);
    let mapMatchLength = $state(9);
    const MAP_MATCH_LENGTHS = [3, 5, 7, 9, 11, 13, 15];
    let analysisEngine = $state(NO_CHOICE);
    // Depth of the plays ranked while typing a match: 0 to 2, 0 by default.
    let gnTranscriptionPly = $state(0);
    const TRANSCRIPTION_PLY_OPTIONS = [0, 1, 2];
    // The maps run gammonNet at its display depth, their own setting once another engine displays.
    let gnMapPly = $state(2);
    const MAX_MAP_PLY = 2;
    let gnPruneK = $state(12);
    let gnCandidates = $state(10);
    let gnAutoAnalyze = $state(false);

    // Dossier surveillé : rien n'est deviné ; « proposer » n'offre qu'un chemin existant.
    let watchOn = $state(false);
    let watchFolder = $state('');
    let watchInterval = $state(0);
    let watchError = $state('');

    async function refreshWatch() {
        try {
            const { on, path: folder, intervalSeconds } = await GetWatchFolder();
            watchOn = on;
            watchFolder = folder;
            watchInterval = intervalSeconds;
        } catch (error) {
            logger.error('Error loading the watched-folder setting:', error);
        }
        await refreshWatchStatus();
    }

    async function applyWatch(/** @type {boolean} */ on, /** @type {string} */ folder, /** @type {number} */ seconds) {
        watchError = '';
        try {
            await saveWatchSetting(on, folder, seconds);
            watchOn = on && !!folder;
            watchFolder = folder;
            watchInterval = seconds;
        } catch (error) {
            // Dossier disparu : la case revient à « non ».
            watchError = String(error).replace(/^Error:\s*/, '');
            watchOn = false;
        }
    }

    async function chooseWatchFolder() {
        try {
            const dir = await OpenPositionFolderDialog();
            if (dir) await applyWatch(true, dir, watchInterval);
        } catch (error) {
            logger.error('Error choosing the watched folder:', error);
        }
    }

    async function suggestWatchFolder() {
        try {
            const dir = await SuggestWatchFolder();
            if (dir) {
                await applyWatch(true, dir, watchInterval);
            } else {
                watchError = $t('config.watchNoSuggestion');
            }
        } catch (error) {
            logger.error('Error suggesting a watched folder:', error);
        }
    }

    async function refreshGammonNet() {
        try {
            [engines, displayEngine, analysisEngine, gnMapPly, gnTranscriptionPly, gnPruneK, gnCandidates, gnAutoAnalyze] = await Promise.all([
                loadEngines(),
                GetDisplaySettings(),
                GetAnalysisSettings(),
                GetGammonNetDisplayPly(),
                GetGammonNetTranscriptionPly(),
                GetGammonNetPruneK(),
                GetGammonNetCandidates(),
                GetGammonNetAutoAnalyze()
            ]);
            mapMatchLength = await GetMapMatchLength();
        } catch (error) {
            logger.error('Error loading gammonNet settings:', error);
        }
    }

    function onMapMatchLengthChange(/** @type {Event & { currentTarget: HTMLSelectElement }} */ event) {
        mapMatchLength = Number(event.currentTarget.value);
        SaveMapMatchLength(mapMatchLength).catch((error) => logger.error('Error saving score map match length:', error));
    }

    $effect(() => {
        if (visible) {
            refreshGammonNet();
            refreshWatch();
        }
    });

    /** @param {import('../services/analysisEngines.js').EngineChoice} choice */
    function onDisplayEngineChange(choice) {
        displayEngine = choice;
        SaveDisplayEngine(choice.engine, choice.level).catch((error) => logger.error('Error saving the display engine:', error));
    }

    /** @param {import('../services/analysisEngines.js').EngineChoice} choice */
    function onAnalysisEngineChange(choice) {
        analysisEngine = choice;
        SaveAnalysisEngine(choice.engine, choice.level).catch((error) => logger.error('Error saving the analysis engine:', error));
    }

    function onGnMapPlyChange(/** @type {Event & { currentTarget: HTMLSelectElement }} */ event) {
        gnMapPly = Number(event.currentTarget.value);
        SaveGammonNetDisplayPly(gnMapPly).catch((error) => logger.error('Error saving the depth of the maps:', error));
    }

    function onGnTranscriptionPlyChange(/** @type {Event & { currentTarget: HTMLSelectElement }} */ event) {
        gnTranscriptionPly = Number(event.currentTarget.value);
        SaveGammonNetTranscriptionPly(gnTranscriptionPly).catch((error) => logger.error('Error saving gammonNet transcription ply:', error));
    }

    function onGnPruneKChange(/** @type {Event & { currentTarget: HTMLInputElement }} */ event) {
        const k = Number(event.currentTarget.value);
        if (!Number.isFinite(k) || k < 1) {
            event.currentTarget.value = String(gnPruneK);
            return;
        }
        gnPruneK = k;
        SaveGammonNetPruneK(gnPruneK).catch((error) => logger.error('Error saving gammonNet prune k:', error));
    }

    function onGnCandidatesChange(/** @type {Event & { currentTarget: HTMLInputElement }} */ event) {
        const n = Number(event.currentTarget.value);
        if (!Number.isFinite(n) || n < 1) {
            event.currentTarget.value = String(gnCandidates);
            return;
        }
        gnCandidates = n;
        SaveGammonNetCandidates(gnCandidates).catch((error) => logger.error('Error saving gammonNet candidate count:', error));
    }

    async function onWatchToggle(/** @type {Event & { currentTarget: HTMLInputElement }} */ event) {
        const box = event.currentTarget;
        await applyWatch(box.checked, watchFolder, watchInterval);
        // A refusal leaves watchOn at false, unchanged: the box would stay ticked.
        box.checked = watchOn;
    }

    function onWatchIntervalChange(/** @type {Event & { currentTarget: HTMLInputElement }} */ event) {
        const seconds = parseInt(event.currentTarget.value, 10);
        void applyWatch(watchOn, watchFolder, Number.isFinite(seconds) ? seconds : 0);
    }

    function onGnAutoAnalyzeChange(/** @type {Event & { currentTarget: HTMLInputElement }} */ event) {
        gnAutoAnalyze = event.currentTarget.checked;
        SaveGammonNetAutoAnalyze(gnAutoAnalyze).catch((error) => logger.error('Error saving gammonNet auto-analyze:', error));
    }
</script>

<Modal open={visible} onclose={onClose} size="wide" align="center" compactTitle closeOnOverlay>
    {#snippet title()}{$t('config.title')}{/snippet}

    <div class="config-layout">
        <div class="tabs" role="tablist" aria-orientation="vertical">
            {#each TABS as tab (tab.id)}
                <button type="button" class="tab" class:active={activeTab === tab.id} role="tab" aria-selected={activeTab === tab.id} onclick={() => (activeTab = tab.id)}>
                    {$t(tab.labelKey)}
                </button>
            {/each}
        </div>

        <div class="tab-body" bind:this={tabBody}>
            {#if activeTab === 'interface'}
                <!-- `system` par défaut : le bureau a déjà choisi clair ou sombre. -->
                <div class="setting-row">
                    <label for="config-theme">{$t('config.theme')}</label>
                    <select id="config-theme" class="setting-select" value={$themeStore} onchange={(e) => setTheme(e.currentTarget.value)}>
                        {#each THEME_NAMES as name (name)}
                            <option value={name}>{$t(`config.theme_${name}`)}</option>
                        {/each}
                    </select>
                </div>
                <p class="setting-note">{$t('config.themeNote')}</p>
                <div class="setting-row">
                    <label for="config-image-export">{$t('config.imageExport')}</label>
                    <select id="config-image-export" class="setting-select" value={$imageExportStore} onchange={(e) => setImageExport(e.currentTarget.value)}>
                        {#each IMAGE_EXPORT_MODES as mode (mode)}
                            <option value={mode}>{$t(`config.imageExport_${mode}`)}</option>
                        {/each}
                    </select>
                </div>
                <div class="setting-row">
                    <label for="config-paste-orientation">{$t('config.pasteOrientation')}</label>
                    <select id="config-paste-orientation" class="setting-select" value={$pasteOrientationStore} onchange={(e) => setPasteOrientation(e.currentTarget.value)}>
                        {#each PASTE_ORIENTATIONS as mode (mode)}
                            <option value={mode}>{$t(`config.pasteOrientation_${mode}`)}</option>
                        {/each}
                    </select>
                </div>
                <div class="setting-row">
                    <label for="config-language">{$t('config.language')}</label>
                    <select id="config-language" class="setting-select" value={$language} onchange={onLanguageChange}>
                        {#each LOCALES as code (code)}
                            <option value={code}>{LANGUAGE_LABELS[/** @type {keyof typeof LANGUAGE_LABELS} */ (code)]}</option>
                        {/each}
                    </select>
                </div>
                <div class="setting-row">
                    <label for="config-ui-scale">{$t('config.uiScale')}</label>
                    <div class="scale-control">
                        <input
                            id="config-ui-scale"
                            type="range"
                            class="setting-range"
                            min={MIN_UI_SCALE}
                            max={MAX_UI_SCALE}
                            step={UI_SCALE_STEP}
                            value={$uiScaleStore}
                            oninput={onUIScaleInput}
                            onchange={onUIScaleChange}
                        />
                        <span class="scale-value">{$uiScaleStore}%</span>
                    </div>
                </div>
                <div class="setting-row">
                    <label for="config-panel-position">{$t('config.panelPosition')}</label>
                    <select id="config-panel-position" class="setting-select" value={$panelPositionStore} onchange={onPanelPositionChange}>
                        {#each PANEL_POSITION_OPTIONS as opt (opt.value)}
                            <option value={opt.value}>{$t(opt.labelKey)}</option>
                        {/each}
                    </select>
                </div>
                <div class="setting-row">
                    <label for="config-page-step">{$t('config.pageStep')}</label>
                    <select id="config-page-step" class="setting-select" value={String($pageStepStore)} onchange={(e) => setPageStep(e.currentTarget.value)}>
                        {#each PAGE_STEPS as step (step)}
                            <option value={step}>{step.endsWith('%') ? $t('config.pageStepPercent', { n: parseInt(step, 10) }) : $t('config.pageStepCount', { n: step })}</option>
                        {/each}
                    </select>
                </div>
                <p class="setting-note">{$t('config.logsIntro')}</p>
                <div class="tab-actions">
                    <button class="secondary-button" onclick={openLogsFolder}>{$t('config.logsButton')}</button>
                </div>
                <div class="setting-row">
                    <label for="config-check-for-updates">{$t('config.checkForUpdates')}</label>
                    <input id="config-check-for-updates" type="checkbox" checked={checkForUpdates} onchange={onCheckForUpdatesChange} />
                </div>
                <p class="setting-note">{$t('config.checkForUpdatesNote')}</p>
                <div class="setting-row">
                    <label for="config-comment-author">{$t('config.commentAuthor')}</label>
                    <input id="config-comment-author" type="text" maxlength="120" value={commentAuthor} onchange={onCommentAuthorChange} />
                </div>
                <p class="setting-note">{$t('config.commentAuthorNote')}</p>
                <div class="setting-row">
                    <label for="config-like-limit">{$t('config.likeLimit')}</label>
                    <input id="config-like-limit" type="number" class="setting-number" min="1" max={MAX_LIKE_LIMIT} value={likeLimit} onchange={onLikeLimitChange} />
                </div>
                <div class="setting-row">
                    <label for="config-like-max-distance">{$t('config.likeMaxDistance')}</label>
                    <input
                        id="config-like-max-distance"
                        type="number"
                        class="setting-number"
                        min="0"
                        max={maxLikeOrder}
                        value={likeMaxDistance}
                        disabled={maxLikeOrder === 0}
                        onchange={onLikeMaxDistanceChange}
                    />
                </div>
                <p class="setting-note">{$t('config.likeNote')}</p>
            {:else if activeTab === 'arkid'}
                <div class="setting-row">
                    <label for="config-arkid-bar">{$t('config.arkidBar')}</label>
                    <select id="config-arkid-bar" class="setting-select" value={$arkidDisplayStore.bar} onchange={(e) => setArkIDDisplay({ bar: e.currentTarget.value })}>
                        {#each ARKID_BARS as v (v)}
                            <option value={v}>{$t(`config.arkidBar_${v}`)}</option>
                        {/each}
                    </select>
                </div>
                <div class="setting-row">
                    <label for="config-arkid-form">{$t('config.arkidForm')}</label>
                    <select id="config-arkid-form" class="setting-select" value={$arkidDisplayStore.form} onchange={(e) => setArkIDDisplay({ form: e.currentTarget.value })}>
                        {#each ARKID_FORMS as v (v)}
                            <option value={v}>{$t(`config.arkidForm_${v}`)}</option>
                        {/each}
                    </select>
                </div>
                <div class="setting-row">
                    <label for="config-board-labels">{$t('config.boardLabels')}</label>
                    <select id="config-board-labels" class="setting-select" value={$arkidDisplayStore.labels} onchange={(e) => setArkIDDisplay({ labels: e.currentTarget.value })}>
                        {#each BOARD_LABELS as v (v)}
                            <option value={v}>{$t(`config.boardLabels_${v}`)}</option>
                        {/each}
                    </select>
                </div>
                <div class="tab-actions">
                    <button class="secondary-button" data-testid="config-arkid-sheet" onclick={() => openModal(MODAL.ARKID)}>{$t('config.arkidOpenSheet')}</button>
                </div>
            {:else if activeTab === 'colors'}
                {#each COLOR_SETTINGS as setting (setting.key)}
                    <div class="setting-row">
                        <label for={`config-color-${setting.key}`}>{$t(setting.labelKey)}</label>
                        <input
                            id={`config-color-${setting.key}`}
                            type="color"
                            class="setting-color"
                            value={$boardColorsStore[/** @type {keyof typeof $boardColorsStore} */ (setting.key)]}
                            oninput={(e) => onColorChange(setting.key, e)}
                        />
                    </div>
                {/each}
                <div class="tab-actions">
                    <button class="secondary-button" onclick={resetBoardColors}>{$t('config.resetColors')}</button>
                </div>
            {:else if activeTab === 'duel'}
                <!-- How a Duel's board behaves: preferences of this machine, not of the match played. -->
                <div class="setting-row">
                    <label for="config-duel-animation" title={$t('duel.animationTitle')}>{$t('duel.animation')}</label>
                    <select id="config-duel-animation" class="setting-select" value={$duelAnimationStore} onchange={(e) => setDuelAnimation(e.currentTarget.value)} data-testid="config-duel-animation">
                        {#each ANIMATION_SPEEDS as speed (speed)}
                            <option value={speed} title={speed === 'off' ? undefined : $t('duel.animationHop', { s: hopSeconds(speed) })}>{$t(ANIMATION_LABELS[speed])}</option>
                        {/each}
                    </select>
                </div>
                <div class="setting-row">
                    <label for="config-duel-click-validate" title={$t('config.duelClickValidateTitle')}>{$t('config.duelClickValidate')}</label>
                    <input
                        id="config-duel-click-validate"
                        type="checkbox"
                        checked={$duelClickValidateStore}
                        onchange={(e) => setDuelClickValidate(e.currentTarget.checked)}
                        data-testid="config-duel-click-validate"
                    />
                </div>
            {:else if activeTab === 'library'}
                <!-- Onglet Bibliothèque (ADR-0046) : ce qui suit le fichier, non la machine. -->
                {#if !$databasePathStore}
                    <p class="setting-note">{$t('config.libraryNoDatabase')}</p>
                {:else}
                    <p class="setting-note">{$t('config.thresholdsIntro')}</p>
                    <div class="setting-row">
                        <label for="config-error-threshold">{$t('config.errorThreshold')}</label>
                        <input
                            id="config-error-threshold"
                            type="number"
                            class="setting-input"
                            min="0.001"
                            max="10"
                            step="0.001"
                            value={mpToEquity(librarySettings.errorThresholdMP).toFixed(3)}
                            onchange={(e) => onThresholdChange('errorThresholdMP', e)}
                        />
                    </div>
                    <div class="setting-row">
                        <label for="config-blunder-threshold">{$t('config.blunderThreshold')}</label>
                        <input
                            id="config-blunder-threshold"
                            type="number"
                            class="setting-input"
                            min="0.001"
                            max="10"
                            step="0.001"
                            value={mpToEquity(librarySettings.blunderThresholdMP).toFixed(3)}
                            onchange={(e) => onThresholdChange('blunderThresholdMP', e)}
                        />
                    </div>
                    {#if libraryError}
                        <p class="setting-note warn">{libraryError}</p>
                    {/if}
                    <p class="setting-note">{$t('config.thresholdPresetsIntro')}</p>
                    <div class="tab-actions">
                        {#each THRESHOLD_PRESETS as preset (preset.key)}
                            <button class="secondary-button" onclick={() => applyLibrarySettings({ errorThresholdMP: preset.errorThresholdMP, blunderThresholdMP: preset.blunderThresholdMP })}>
                                {$t(`config.thresholdPreset_${preset.key}`)}
                            </button>
                        {/each}
                    </div>
                {/if}
            {:else if activeTab === 'maintenance'}
                <MaintenanceSettings settings={{ ...analysisEngine, pruneK: gnPruneK, candidates: gnCandidates }} onLeave={onClose} />
            {:else if activeTab === 'bearoff'}
                <p class="setting-note">{$t('config.bearoffIntro')}</p>
                {#if bearoff}
                    <div class="setting-row">
                        <span class="setting-label">{$t('config.bearoffActive')}</span>
                        <code class="identity-fingerprint">
                            {bearoff.active_domain > 0 ? `TS-06-${String(bearoff.active_domain).padStart(2, '0')} — ${bearoff.active_origin}` : $t('config.bearoffNone')}
                        </code>
                    </div>
                    <div class="setting-row">
                        <span class="setting-label">{$t('config.bearoffEpc')}</span>
                        <span class="setting-value">{bearoff.one_sided_ready ? $t('config.bearoffEpcReady') : $t('config.bearoffEpcMissing')}</span>
                    </div>
                    {#if bearoffPlan}
                        <div class="setting-row">
                            <span class="setting-label">{$t('config.bearoffDataDir')}</span>
                            <code class="identity-fingerprint">{bearoffPlan.data_dir}</code>
                        </div>
                    {/if}

                    <!-- What is on disk, with a Delete on each: the only place a
                     user can see the space these take and get it back. -->
                    {#if bearoffPlan?.files?.length}
                        <p class="setting-note">{$t('config.bearoffFilesTitle')}</p>
                        <ul class="bearoff-files">
                            {#each bearoffPlan.files as file (file.name)}
                                <li>
                                    <code class="identity-fingerprint">{file.name}</code>
                                    <span class="setting-value">{bearoffBytes(file.size)} · {$t(`config.bearoffVerdict_${file.verdict}`)}</span>
                                    <button class="danger-button" onclick={() => deleteBearoffTable(file.name)}>{$t('common.delete')}</button>
                                </li>
                            {/each}
                        </ul>
                    {/if}

                    <!-- A paused run is never restarted on its own. -->
                    {#each bearoffInterrupted as paused (paused.domain)}
                        <div class="setting-row">
                            <span class="setting-label">{$t('config.bearoffInterrupted', { domain: paused.domain, percent: paused.percent.toFixed(0) })}</span>
                            <span class="tab-actions">
                                <button class="secondary-button" onclick={() => startBearoffGeneration(paused)}>{$t('config.bearoffResume')}</button>
                                <button class="danger-button" onclick={() => discardBearoffCheckpoint(paused.checkers)}>{$t('common.delete')}</button>
                            </span>
                        </div>
                    {/each}

                    {#if $bearoffProgress || bearoff.generating}
                        <div class="setting-row">
                            <span class="setting-label">{$t('config.bearoffGenerating', { domain: $bearoffProgress?.domain || bearoff.generating })}</span>
                            <progress class="bearoff-progress" max={$bearoffProgress?.total ?? 0} value={$bearoffProgress?.done ?? 0}></progress>
                        </div>
                        <p class="setting-note">
                            {#if bearoffRemaining !== null}
                                {$t('config.bearoffRemaining', { time: bearoffDuration(bearoffRemaining) })}
                            {:else}
                                {$t('config.bearoffStarting')}
                            {/if}
                        </p>
                        <div class="tab-actions">
                            <button class="secondary-button" onclick={pauseBearoffGeneration}>{$t('config.bearoffPause')}</button>
                            <button class="secondary-button" onclick={cancelBearoffGeneration}>{$t('common.cancel')}</button>
                        </div>
                    {:else if bearoffPlan}
                        <p class="setting-note">{$t('config.bearoffWiderNote')}</p>
                        <div class="setting-row">
                            <label for="config-bearoff-checkers">{$t('config.bearoffCheckers')}</label>
                            <select id="config-bearoff-checkers" class="setting-select" bind:value={bearoffDomain}>
                                <optgroup label={$t('config.bearoffTwoSided')}>
                                    {#each bearoffPlan.candidates.filter((/** @type {any} */ c) => c.kind === 'two-sided') as candidate (candidate.domain)}
                                        <option value={candidate.domain} disabled={!candidate.fits}>{candidate.domain}</option>
                                    {/each}
                                </optgroup>
                                <optgroup label={$t('config.bearoffOneSided')}>
                                    {#each bearoffPlan.candidates.filter((/** @type {any} */ c) => c.kind === 'one-sided') as candidate (candidate.domain)}
                                        <option value={candidate.domain} disabled={!candidate.fits}>{candidate.domain}</option>
                                    {/each}
                                </optgroup>
                            </select>
                        </div>
                        <div class="setting-row">
                            <label for="config-bearoff-cores">{$t('config.bearoffCores')}</label>
                            <!-- The one-sided sweep reads only positions below the one it
                             is on, so cores buy it nothing and the picker says so. -->
                            <select id="config-bearoff-cores" class="setting-select" disabled={bearoffSelected?.kind === 'one-sided'} bind:value={bearoffCores} onchange={refreshBearoff}>
                                <option value={0}>{$t('config.bearoffCoresDefault', { n: bearoffPlan.default_cores })}</option>
                                {#each Array.from({ length: bearoffPlan.default_cores + 1 }, (/** @type {unknown} */ _, /** @type {number} */ i) => i + 1) as n (n)}
                                    <option value={n}>{n}</option>
                                {/each}
                            </select>
                        </div>
                        {#if bearoffSelected}
                            <p class="setting-note">
                                {#if bearoffSelected.fits}
                                    {$t(bearoffSelected.kind === 'one-sided' ? 'config.bearoffCostSequential' : 'config.bearoffCost', {
                                        size: bearoffBytes(bearoffSelected.size),
                                        ram: bearoffBytes(bearoffSelected.ram_needed),
                                        time: bearoffDuration(bearoffSelected.seconds),
                                        cores: bearoffPlan.cores
                                    })}
                                    <span class="setting-value"> {$t(bearoffSelected.kind === 'one-sided' ? 'config.bearoffPurposeOneSided' : 'config.bearoffPurposeTwoSided')}</span>
                                    {#if !bearoffPlan.rate_measured}<span class="setting-value"> {$t('config.bearoffEstimateUnmeasured')}</span>{/if}
                                {:else}
                                    {$t('config.bearoffTooBig', {
                                        ram: bearoffBytes(bearoffSelected.ram_needed),
                                        available: bearoffBytes(bearoffPlan.ram_available)
                                    })}
                                {/if}
                            </p>
                        {/if}
                        <div class="tab-actions">
                            <button class="secondary-button" disabled={!bearoffSelected?.fits || bearoffSelected?.present} onclick={() => startBearoffGeneration()}>
                                {bearoffSelected?.present ? $t('config.bearoffAlreadyThere') : $t('config.bearoffGenerate')}
                            </button>
                        </div>
                    {/if}

                    <div class="setting-row">
                        <span class="setting-label">{$t('config.bearoffExternal')}</span>
                        <code class="identity-fingerprint">{bearoffExternal || $t('config.bearoffExternalNone')}</code>
                    </div>
                    <div class="tab-actions">
                        <button class="secondary-button" onclick={pickBearoffExternal}>{$t('config.bearoffExternalPick')}</button>
                        {#if bearoffExternal}
                            <button class="secondary-button" onclick={clearBearoffExternal}>{$t('config.bearoffExternalClear')}</button>
                        {/if}
                    </div>

                    {#if $bearoffErrorStoreRef}<p class="setting-note warn">{$bearoffErrorStoreRef}</p>{/if}
                {/if}
            {:else if activeTab === 'gammonnet'}
                <div class="setting-row">
                    <label for="config-gn-display-ply" title={$t('config.gammonnetDisplayPlyNote')}>{$t('config.gammonnetDisplayPly')}</label>
                    <EngineLevelSelect
                        id="config-gn-display-ply"
                        class="setting-select"
                        title={$t('config.gammonnetDisplayPlyNote')}
                        named
                        {engines}
                        engine={displayEngine.engine}
                        level={displayEngine.level}
                        onchange={onDisplayEngineChange}
                    />
                </div>
                {#if displayEngine.engine && displayEngine.engine !== GAMMONNET}
                    <div class="setting-row">
                        <label for="config-gn-map-ply">{$t('config.gammonnetMapPly')}</label>
                        <select id="config-gn-map-ply" class="setting-select" value={Math.min(MAX_MAP_PLY, gnMapPly)} onchange={onGnMapPlyChange}>
                            {#each { length: MAX_MAP_PLY + 1 }, ply (ply)}
                                <option value={ply}>gammonNet {$t('config.gammonnetPly', { n: ply })}</option>
                            {/each}
                        </select>
                    </div>
                {/if}
                <div class="setting-row">
                    <label for="config-map-match-length">{$t('maps.config.defaultMatch')}</label>
                    <select id="config-map-match-length" class="setting-select" value={mapMatchLength} onchange={onMapMatchLengthChange}>
                        {#each MAP_MATCH_LENGTHS as n (n)}
                            <option value={n}>{n}</option>
                        {/each}
                    </select>
                </div>
                <div class="setting-row">
                    <label for="config-gn-analysis-ply" title={$t('config.gammonnetAnalysisPlyNote')}>{$t('config.gammonnetAnalysisPly')}</label>
                    <EngineLevelSelect
                        id="config-gn-analysis-ply"
                        class="setting-select"
                        title={$t('config.gammonnetAnalysisPlyNote')}
                        named
                        batch
                        {engines}
                        engine={analysisEngine.engine}
                        level={analysisEngine.level}
                        onchange={onAnalysisEngineChange}
                    />
                </div>
                <div class="setting-row">
                    <label for="config-gn-transcription-ply">{$t('config.gammonnetTranscriptionPly')}</label>
                    <select id="config-gn-transcription-ply" class="setting-select" value={gnTranscriptionPly} onchange={onGnTranscriptionPlyChange}>
                        {#each TRANSCRIPTION_PLY_OPTIONS as ply (ply)}
                            <option value={ply}>gammonNet {$t('config.gammonnetPly', { n: ply })}</option>
                        {/each}
                    </select>
                </div>
                {#if VISION_AVAILABLE}
                    <div class="setting-row">
                        <label for="config-engine-prior" title={$t('config.enginePriorTitle')}>{$t('config.enginePrior')}</label>
                        <input
                            id="config-engine-prior"
                            type="checkbox"
                            title={$t('config.enginePriorTitle')}
                            checked={$transcriptionPriorStore}
                            onchange={(e) => setPriorOn(e.currentTarget.checked)}
                            data-testid="config-engine-prior"
                        />
                    </div>
                {/if}
                <div class="setting-row">
                    <label for="config-gn-prune-k">{$t('config.gammonnetPruneK')}</label>
                    <input id="config-gn-prune-k" type="number" class="setting-input" min="1" max="64" value={gnPruneK} onchange={onGnPruneKChange} />
                </div>
                <div class="setting-row">
                    <label for="config-gn-candidates">{$t('config.gammonnetCandidates')}</label>
                    <input id="config-gn-candidates" type="number" class="setting-input" min="1" max="50" value={gnCandidates} onchange={onGnCandidatesChange} />
                </div>
                <div class="setting-row">
                    <label for="config-gn-auto-analyze">{$t('config.gammonnetAutoAnalyze')}</label>
                    <input id="config-gn-auto-analyze" type="checkbox" checked={gnAutoAnalyze} onchange={onGnAutoAnalyzeChange} />
                </div>
                <p class="setting-note">{$t('config.gammonnetAutoAnalyzeNote')}</p>
                <METSettings />
                <RolloutSettings />
            {:else if activeTab === 'watch'}
                <p class="setting-note">{$t('config.watchIntro')}</p>
                <div class="setting-row">
                    <span class="setting-label">{watchFolder || $t('config.watchNoFolder')}</span>
                    <button class="secondary-button" onclick={chooseWatchFolder}>{$t('config.watchChoose')}</button>
                </div>
                <div class="setting-row">
                    <span class="setting-label">{$t('config.watchSuggestLabel')}</span>
                    <button class="secondary-button" onclick={suggestWatchFolder}>{$t('config.watchSuggest')}</button>
                </div>
                <div class="setting-row">
                    <label for="config-watch-on">{$t('config.watchEnabled')}</label>
                    <input id="config-watch-on" type="checkbox" checked={watchOn} disabled={!watchFolder} onchange={onWatchToggle} />
                </div>
                <div class="setting-row">
                    <label for="config-watch-interval">{$t('config.watchInterval')}</label>
                    <input id="config-watch-interval" type="number" class="setting-input" min="0" max="3600" value={watchInterval} onchange={onWatchIntervalChange} />
                </div>
                <p class="setting-note">{$t('config.watchIntervalNote')}</p>
                <p class="setting-note">{$t('config.watchOnlyNewNote')}</p>
                {#if watchError}
                    <p class="setting-note warn">{watchError}</p>
                {/if}
                <div class="setting-row">
                    <span class="setting-label">
                        {$watchStatusStore.running ? $t('config.watchRunning', { folder: $watchStatusStore.folder }) : $t('config.watchStopped')}
                    </span>
                </div>
            {:else if activeTab === 'corpus'}
                <CorpusSettings />
            {:else if activeTab === 'srs'}
                <SpacedRepetitionSettings />
            {:else if activeTab === 'assistant'}
                <AssistantSettings />
            {:else if activeTab === 'sync'}
                <SyncSettings />
            {:else if activeTab === 'identity'}
                <p class="setting-note">{$t('config.identityIntro')}</p>
                {#if identity?.present}
                    <div class="setting-row">
                        <label for="config-identity-name">{$t('config.identityName')}</label>
                        <input id="config-identity-name" type="text" class="setting-input" value={identity.name} onblur={renameIdentity} />
                    </div>
                    <div class="setting-row">
                        <span class="setting-label">{$t('config.identityFingerprint')}</span>
                        <code class="identity-fingerprint">{identity.fingerprint}</code>
                    </div>
                {:else}
                    <p class="setting-note">{$t('config.identityNone')}</p>
                {/if}
                <div class="setting-row">
                    <label for="config-identity-passphrase">{$t('config.identityPassphrase')}</label>
                    <input id="config-identity-passphrase" type="password" class="setting-input" bind:value={identityPassphrase} />
                </div>
                <p class="setting-note warn">{$t('config.identityWarning')}</p>

                {#if confirmingRegenerate}
                    <div class="regenerate-confirm">
                        <p class="setting-note warn">{$t('config.identityRegenerateWarning')}</p>
                        <p class="setting-note">{$t('config.identityRegenerateKeep', { fingerprint: identity?.fingerprint ?? '' })}</p>
                        <div class="tab-actions">
                            <button class="secondary-button" onclick={exportIdentity}>{$t('config.identitySaveFirst')}</button>
                            <button class="secondary-button" onclick={() => (confirmingRegenerate = false)}>{$t('common.cancel')}</button>
                            <button class="danger-button" onclick={regenerateIdentity}>{$t('config.identityRegenerateConfirm')}</button>
                        </div>
                    </div>
                {:else}
                    <div class="tab-actions">
                        <button class="secondary-button" onclick={exportIdentity}>{$t('config.identityExport')}</button>
                        <button class="secondary-button" onclick={importIdentity}>{$t('config.identityImport')}</button>
                        {#if identity?.present}
                            <button class="secondary-button" onclick={() => (confirmingRegenerate = true)}>
                                {$t('config.identityRegenerate')}
                            </button>
                        {/if}
                    </div>
                {/if}

                {#if identityMessage}<p class="setting-note ok">{identityMessage}</p>{/if}
                {#if identityError}<p class="setting-note warn">{identityError}</p>{/if}
            {/if}
        </div>
    </div>

    {#snippet footer()}
        <button class="primary" onclick={onClose}>{$t('common.close')}</button>
    {/snippet}
</Modal>

<style>
    .bearoff-files {
        list-style: none;
        margin: 0 0 0.5rem;
        padding: 0;
    }

    .bearoff-files li {
        display: flex;
        align-items: center;
        gap: 0.5rem;
        padding: 0.15rem 0;
    }

    .bearoff-files li .setting-value {
        margin-left: auto;
    }

    .bearoff-progress {
        flex: 1;
        min-width: 120px;
    }

    .setting-row {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 16px;
        margin: 8px 0;
        text-align: left;
    }

    .setting-row label {
        font-weight: 500;
    }

    .setting-row :global(.setting-select) {
        flex: 0 0 auto;
        min-width: 160px;
        padding: 8px;
        border: 1px solid var(--color-border);
        border-radius: 4px;
        box-sizing: border-box;
        background-color: var(--color-surface);
        color: var(--color-text);
    }

    .setting-row :global(.setting-select:focus-visible) {
        outline: 2px solid var(--color-focus);
        outline-offset: 1px;
    }

    .scale-control {
        display: flex;
        align-items: center;
        gap: 10px;
        flex: 0 0 auto;
    }

    .setting-range {
        width: 130px;
        cursor: pointer;
        accent-color: var(--color-primary);
    }

    .scale-value {
        min-width: 42px;
        text-align: right;
        font-variant-numeric: tabular-nums;
        font-weight: 500;
    }

    .regenerate-confirm {
        border-left: 3px solid var(--color-danger);
        padding-left: 8px;
        margin: 4px 0;
    }

    /* The only destructive action in the dialog, and the only red button. */
    .danger-button {
        padding: 4px 10px;
        border: 1px solid var(--color-danger);
        border-radius: 4px;
        background: color-mix(in srgb, var(--color-danger) 12%, var(--color-surface));
        color: var(--color-danger);
        font-weight: 600;
        cursor: pointer;
    }

    :global(:root[data-scheme='dark']) .danger-button {
        background: color-mix(in srgb, var(--color-danger) 24%, var(--color-surface));
        color: color-mix(in srgb, var(--color-danger) 50%, var(--color-text));
    }

    .danger-button:hover:not(:disabled),
    .danger-button:active:not(:disabled) {
        background: color-mix(in srgb, var(--color-danger) 20%, var(--color-surface));
    }

    :global(:root[data-scheme='dark']) .danger-button:hover:not(:disabled),
    :global(:root[data-scheme='dark']) .danger-button:active:not(:disabled) {
        background: color-mix(in srgb, var(--color-danger) 32%, var(--color-surface));
    }

    .danger-button:active:not(:disabled) {
        box-shadow: inset 0 0 0 1px var(--color-danger);
    }

    /* Black and white on paper: outline, bold, underlined, as in Modal. */
    :global(:root[data-theme='print']) .danger-button,
    :global(:root[data-theme='print']) .danger-button:hover:not(:disabled),
    :global(:root[data-theme='print']) .danger-button:active:not(:disabled) {
        background: var(--color-surface);
        color: var(--color-danger);
        box-shadow: none;
        border-width: 2px;
        font-weight: 700;
        text-decoration: underline;
    }

    .setting-note {
        color: var(--color-text-muted);
        margin: 2px 0 6px;
        line-height: 1.35;
    }

    .setting-note.warn {
        color: var(--color-danger);
    }

    .setting-note.ok {
        color: var(--color-success);
    }

    .setting-input {
        flex: 1;
        min-width: 0;
        max-width: 220px;
    }

    .setting-label {
    }

    /* Monospace looks a size larger than a proportional face at the same nominal size, so
       it takes the small token to sit level with the base-size text beside it (ADR-0008
       rule 4). */
    .identity-fingerprint {
        font-family: var(--font-family-mono);
        font-size: var(--font-size-small);
    }

    /* Seven tabs do not fit side by side in a modal: the tab names run long in some languages, so
       they stack in a column and each name keeps its own line. */
    .config-layout {
        display: flex;
        gap: 12px;
        align-items: flex-start;
    }

    .tabs {
        display: flex;
        flex-direction: column;
        flex: 0 0 180px;
        gap: 2px;
        border-right: 1px solid var(--color-border);
        padding-right: 8px;
    }

    .tab {
        padding: 6px 8px;
        border: none;
        border-right: 2px solid transparent;
        background: none;
        color: var(--color-text-muted);
        cursor: pointer;
        text-align: left;
    }

    .tab:hover {
        color: var(--color-text);
    }

    .tab.active {
        color: var(--color-primary);
        border-right-color: var(--color-primary);
        font-weight: 600;
    }

    /* A fixed height, not a floor: a centred box resizing per tab moved under the
       pointer. Content scrolls inside; `min()` fits a short window. */
    .tab-body {
        flex: 1;
        min-width: 0;
        height: min(300px, calc(46vh / var(--ui-scale, 1)));
        overflow-y: auto;
        text-align: left;
    }

    /* One action area per tab, aligned the same way. */
    .tab-actions {
        display: flex;
        flex-wrap: wrap;
        justify-content: flex-end;
        gap: 6px;
        margin-top: 10px;
    }

    .tab-actions button {
        padding: 4px 10px;
    }

    .setting-color {
        flex: 0 0 auto;
        width: 48px;
        height: 28px;
        padding: 0;
        border: 1px solid var(--color-border);
        border-radius: 4px;
        background: none;
        cursor: pointer;
    }

    .secondary-button {
        padding: 4px 10px;
        border: 1px solid var(--color-border);
        border-radius: 4px;
        background-color: var(--color-surface-alt);
        color: var(--color-text);
        cursor: pointer;
    }

    .secondary-button:hover {
        background-color: color-mix(in srgb, var(--color-border) 40%, var(--color-surface-alt));
    }
</style>
