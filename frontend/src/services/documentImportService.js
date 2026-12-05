import { get } from 'svelte/store';
import {
    CancelImport,
    GetAllCollections,
    AnalyzeDocument,
    AnalyzeDocumentCalibrated,
    SummarizeDocumentReleve,
    ReviewDocumentReleve,
    ConfirmDocumentReleve,
    ImportDocumentReleve,
    DocumentSheet,
    LoadDocumentReleve,
    SaveDocumentReleve,
    VerifyDocumentEntry,
    SetDocumentVerdicts,
    SetDocumentContext,
    ProposeDocumentReplay,
    ApplyDocumentReplay,
    DocumentDiagramImage,
    AddDocumentDiagram,
    ParsePositionText
} from '../../wailsjs/go/database/Database.js';
import { OpenDocumentDialog, ReadFileContent } from '../../wailsjs/go/gui/App.js';
import { EventsOn } from '../../wailsjs/runtime/runtime.js';
import { followLive, carryLive } from './documentLiveService.js';
import { rememberDocument, forgetDocument, refreshDocumentResume } from './documentResume.js';
import { documentImportStore, initialDocumentImport, shownEntries, toTreat, verdictOf, SHEET_GROUPS } from '../stores/documentImportStore.js';
import { openModal, closeModal, MODAL } from '../stores/uiStore.js';
import { setStatusBarMessage } from './databaseService.js';
import { readOfLibrary, importForegroundStore } from '../stores/groupActivityStore.js';
import { collectionsStore } from '../stores/collectionStore.js';
import { logger } from '../utils/logger.js';
import { tMsg } from '../i18n';

// L'import de document dans l'interface : les mêmes AnalyzeDocument,
// ImportDocumentReleve et règles de certitude que `document analyze|check|
// import` ; l'assistant ne décide rien que le Relevé ne dise déjà.

// Pendant la lecture et l'import, aucun changement de groupe : l'import écrit dans la
// bibliothèque à l'écran, la lecture n'y touche pas mais le résultat y retourne.
/** @param {unknown} err */
function messageOf(err) {
    return err instanceof Error ? err.message : String(err);
}

/** @param {string} phase */
function setBusy(phase) {
    importForegroundStore.set(phase === 'reading' || phase === 'importing');
}

// La planche ouverte est retenue avec l'entrée regardée : fermée, elle se reprend de la barre d'état.
documentImportStore.subscribe((s) => {
    if (s.phase === 'review' && s.releve) rememberDocument(s.path, s.summary?.title ?? '', s.rank);
});

/** @param {Partial<import('../stores/documentImportStore.js').DocumentImportState>} p */
function patch(p) {
    documentImportStore.update((s) => ({ ...s, ...p }));
    if (p.phase) setBusy(p.phase);
}

// Ce que l'import refuse, et ce que le repli offrirait, vient de Go
// (document.Refused) : l'assistant n'en refait pas le calcul.
// Jeton de la dernière demande de revue : une réponse arrivée après un choix plus récent
// (cases cochées, Relevé reconfirmé) ne correspond plus à l'écran et est ignorée.
let reviewToken = 0;

/**
 * @param {string} releve
 * @param {boolean} acceptComplete
 * @param {boolean} fallback
 * @returns {Promise<any|null>} null quand une demande plus récente a pris le relais
 */
async function requestReview(releve, acceptComplete, fallback) {
    const token = ++reviewToken;
    const review = await ReviewDocumentReleve(releve, acceptComplete, fallback);
    return token === reviewToken ? review : null;
}

/** @typedef {import('../stores/documentImportStore.js').SheetEntry} SheetEntry */
/** @typedef {import('../stores/documentImportStore.js').SheetFilter} SheetFilter */
/** @typedef {import('../stores/documentImportStore.js').EntryVerdict} EntryVerdict */
/** @typedef {import('../stores/documentImportStore.js').ReplayChange} ReplayChange */
/** @typedef {import('../stores/documentImportStore.js').ReplayRule} ReplayRule */
/** @typedef {import('../stores/documentImportStore.js').SheetReplay} SheetReplay */

/**
 * @param {string} releve
 * @param {any} [choices]
 * @param {number} [advanceFrom] le rang qui vient d'être jugé : la planche passe à la suivante à traiter
 */
async function load(releve, choices = get(documentImportStore), advanceFrom = 0) {
    const [summary, review, sheet] = await Promise.all([SummarizeDocumentReleve(releve), requestReview(releve, !!choices.acceptComplete, !!choices.fallback), DocumentSheet(releve)]);
    if (!review) return;
    const entries = /** @type {SheetEntry[]} */ (sheet || []);
    const prev = get(documentImportStore);
    // Au premier chargement, la planche s'ouvre sur ce qui reste à traiter.
    const filters = prev.sheet.length > 0 ? prev.filters : firstFilters(entries);
    const shown = shownEntries(entries, filters, prev.causes);
    let rank = keepRank(shown, prev.rank);
    if (advanceFrom && prev.advance) rank = nextToTreat(shown, advanceFrom)?.rank ?? rank;
    const live = new Set(entries.map((e) => e.rank));
    patch({ releve, summary, review, sheet: entries, filters, rank, selection: prev.selection.filter((r) => live.has(r)), phase: 'review', error: '' });
}

/** @param {SheetEntry[]} entries */
function firstFilters(entries) {
    return entries.some(toTreat) ? [...SHEET_GROUPS['to-verify']] : [];
}

/**
 * L'entrée montrée reste la même tant qu'elle est sous les filtres ; sortie (on vient de la
 * juger), c'est celle qui prend sa place dans la liste, donc la suivante.
 * @param {SheetEntry[]} shown
 * @param {number} rank
 */
function keepRank(shown, rank) {
    if (shown.length === 0) return 0;
    if (shown.some((e) => e.rank === rank)) return rank;
    return (shown.find((e) => e.rank > rank) ?? shown[shown.length - 1]).rank;
}

/**
 * La prochaine entrée à traiter après le rang donné, en recommençant au début ; undefined
 * quand il n'en reste aucune.
 * @param {SheetEntry[]} shown
 * @param {number} rank
 */
function nextToTreat(shown, rank) {
    return shown.find((e) => e.rank > rank && toTreat(e)) ?? shown.find((e) => e.rank !== rank && toTreat(e));
}

/**
 * Garde le Relevé à côté du document : la vérification d'un livre se fait en plusieurs séances.
 * Un dossier en lecture seule n'empêche pas de vérifier ; le verdict vit jusqu'à l'import.
 * @param {string} path
 * @param {string} releve
 */
async function keep(path, releve) {
    try {
        await SaveDocumentReleve(path, releve);
    } catch (err) {
        logger.warn('the relevé could not be kept beside the document:', err);
    }
}

/**
 * Vrai pour un Relevé dont la lecture s'est arrêtée avant la dernière page.
 * @param {string} releve
 */
function isPartial(releve) {
    try {
        return !!JSON.parse(releve)?.document?.partial;
    } catch {
        return false;
    }
}

// Annulation demandée par la personne : l'erreur qui revient du moteur n'en est pas une.
let cancelRequested = false;

/** @param {unknown} err */
function isCancellation(err) {
    return cancelRequested || /context canceled/i.test(messageOf(err));
}

/**
 * Un document rédigé (DOCX, ODT, EPUB, page HTML) se lit image par image, dans l'ordre du texte.
 * @param {string} path
 */
export function isWrittenDocument(path) {
    return /\.(docx|odt|epub|html?|xhtml|doc)$/i.test(path || '');
}

/**
 * Suit la progression d'une lecture jusqu'à l'appel de la fonction rendue. Le temps restant se
 * compte depuis le début de l'étape en cours : l'examen des pages précède leur lecture et ne
 * dure pas autant par page.
 */
function followProgress() {
    let stage = '';
    let startedAt = Date.now();
    return EventsOn('document-analyze:progress', (/** @type {{stage?: string, page: number, pages: number, diagrams: number}} */ p) => {
        const next = p.stage ?? '';
        if (next !== stage) {
            stage = next;
            startedAt = Date.now();
        }
        patch({ progress: { stage, page: p.page, pages: p.pages, diagrams: p.diagrams, startedAt } });
    });
}

/**
 * Lit un document (PDF, document rédigé, image, dossier d'images ou Relevé .json) et ouvre l'assistant.
 * Sans chemin, la personne le choisit dans la boîte de fichiers.
 * @param {string} [given]
 * @param {number} [resumeRank] l'entrée où la planche était restée, montrée si elle l'est encore
 */
export async function startDocumentImport(given, resumeRank = 0) {
    let path = '';
    let off = () => {};
    try {
        path = given || (await OpenDocumentDialog()) || '';
        if (!path) return;
        // The window opens at once, naming its stage: sniffing the file and decoding the first
        // pages take seconds in which nothing else would answer the choice of the file.
        cancelRequested = false;
        setStatusBarMessage('');
        documentImportStore.set({ ...initialDocumentImport(), phase: 'reading', path, rank: resumeRank });
        setBusy('reading');
        openModal(MODAL.DOCUMENT_IMPORT);
        // A sheet or an archive blunderDB printed imports by its codes, not its diagrams.
        const archive = await import('./paperArchiveService.js');
        const isArchive = await archive.isBlunderDBArchive(path);
        // Annuler pendant le tri n'atteint aucune tâche Go : ni l'import ni la lecture ne doivent partir.
        if (cancelRequested) throw new Error('context canceled');
        if (isArchive) {
            closeDocumentImport();
            await archive.importPaperArchive([path]);
            return;
        }
        if (/\.json$/i.test(path)) {
            const file = await ReadFileContent(path);
            await load(file?.content ?? '');
        } else {
            const kept = await LoadDocumentReleve(path);
            if (cancelRequested) throw new Error('context canceled');
            if (kept) {
                await load(kept);
                // Annuler pendant le chargement du relevé gardé ferme l'assistant.
                if (cancelRequested) throw new Error('context canceled');
                return;
            }
            const offProgress = followProgress();
            const offLive = followLive();
            off = () => {
                offProgress();
                offLive();
            };
            const releve = await carryLive(await AnalyzeDocument(path, '', ''));
            // A reading stopped part way is not kept: reopening the document reads it whole,
            // unless a verdict on one of its entries kept it.
            if (!isPartial(releve)) await keep(path, releve);
            await load(releve);
        }
    } catch (err) {
        if (path && isCancellation(err)) {
            cancelRequested = false;
            closeDocumentImport();
            setStatusBarMessage(tMsg('documentImport.cancelled'));
            return;
        }
        logger.error('could not read the document:', err);
        if (path) {
            patch({ phase: 'review', error: messageOf(err) });
        } else {
            setStatusBarMessage(tMsg('documentImport.failed', { err }));
        }
    } finally {
        off();
        patch({ progress: null });
    }
}

/** Annule la lecture ou l'import en cours ; hors de là, ferme l'assistant. */
export function cancelDocumentImport() {
    const phase = get(documentImportStore).phase;
    if (phase !== 'reading' && phase !== 'importing') {
        closeDocumentImport();
        return;
    }
    cancelRequested = true;
    CancelImport().catch((err) => logger.error('Error calling CancelImport:', err));
}

/** Confirme d'un geste les défauts du document et son sens de jeu, puis relit le Relevé. */
export async function confirmDocument() {
    try {
        const s = get(documentImportStore);
        const releve = await ConfirmDocumentReleve(s.releve);
        if (!/\.json$/i.test(s.path)) await keep(s.path, releve);
        await load(releve);
    } catch (err) {
        patch({ error: messageOf(err) });
    }
}

/** Un choix d'import (entrées complètes, repli) : la liste des refus est relue côté Go. */
/**
 * @param {'acceptComplete'|'fallback'|'collection'} name
 * @param {boolean|string} value
 */
export async function setChoice(name, value) {
    const s = get(documentImportStore);
    patch({ [name]: value });
    if (name === 'collection') return;
    try {
        const review = await requestReview(s.releve, name === 'acceptComplete' ? value === true : s.acceptComplete, name === 'fallback' ? value === true : s.fallback);
        if (review) patch({ review });
    } catch (err) {
        patch({ error: messageOf(err) });
    }
}

/** Importe le Relevé dans la collection nommée (vide : le titre du document). */
export async function runDocumentImport() {
    const s = get(documentImportStore);
    patch({ phase: 'importing', error: '' });
    cancelRequested = false;
    try {
        const result = await ImportDocumentReleve(s.releve, s.collection, s.acceptComplete, s.fallback, false, true);
        setStatusBarMessage(tMsg('documentImport.imported', { collection: result?.collection ?? '', added: result?.added ?? 0, repeated: result?.repeated ?? 0 }));
        try {
            collectionsStore.set((await readOfLibrary(() => GetAllCollections())) || []);
        } catch (err) {
            logger.warn('collections not refreshed after the document import:', err);
        }
        // La barre d'état compte les positions de la base : l'import vient d'en ajouter.
        void import('../stores/libraryCountsStore.js').then((m) => m.refreshLibraryCounts()).catch((err) => logger.warn('counts not refreshed after the document import:', err));
        // Importé, le document n'est plus une vérification à reprendre ; son relevé reste.
        forgetDocument();
        patch({ phase: 'done', result });
    } catch (err) {
        if (isCancellation(err)) {
            setStatusBarMessage(tMsg('documentImport.importCancelled'));
            patch({ phase: 'review', error: '' });
            return;
        }
        logger.error('could not import the document:', err);
        patch({ phase: 'review', error: messageOf(err) });
    }
}

/**
 * Ferme l'assistant et ouvre la collection que l'import vient de remplir, dans son panneau.
 */
export async function openImportedCollection() {
    const result = get(documentImportStore).result;
    if (!result) return;
    closeDocumentImport();
    try {
        const [{ activeTabStore }, { handleOpenCollection }, { collectionSource }] = await Promise.all([
            import('../stores/uiStore.js'),
            import('./modeMachine.js'),
            import('../stores/positionStore.js')
        ]);
        const found = (get(collectionsStore) || []).find((c) => c.id === result.collectionId);
        const collection = found ?? /** @type {import('../stores/collectionStore.js').Collection} */ ({ id: result.collectionId, name: result.collection });
        activeTabStore.set('collections');
        const { activeCollectionStore, selectedCollectionStore } = await import('../stores/collectionStore.js');
        selectedCollectionStore.set(collection);
        activeCollectionStore.set(collection);
        await handleOpenCollection(collection, collectionSource(collection.id));
    } catch (err) {
        logger.error('could not open the imported collection:', err);
    }
}

export function closeDocumentImport() {
    thumbnails.clear();
    setBusy('idle');
    closeModal();
    documentImportStore.set(initialDocumentImport());
    void refreshDocumentResume();
}

/** Les entrées sous les filtres de la planche, dans l'ordre du document. */
export function shownSheet() {
    const s = get(documentImportStore);
    return shownEntries(s.sheet, s.filters, s.causes);
}

/**
 * Le verdict d'une personne sur une entrée : vérifiée ou non, avec la position corrigée quand
 * elle en donne une. Go l'écrit dans le Relevé, et le Relevé à côté du document ; la planche
 * passe ensuite à la suivante à traiter quand l'entrée vient d'être validée.
 * @param {number} rank
 * @param {boolean} verified
 * @param {string} [position] XGID de la correction
 * @returns {Promise<boolean>} faux quand Go refuse (position illégale)
 */
export async function verifyEntry(rank, verified, position = '') {
    const s = get(documentImportStore);
    try {
        const releve = await VerifyDocumentEntry(s.path, s.releve, rank, verified, position);
        // Une écriture isolée change le Relevé : l'instantané d'une action de masse ne le rétablirait plus tel qu'il est.
        patch({ undo: null });
        await load(releve, s, verified ? rank : 0);
        return true;
    } catch (err) {
        patch({ error: messageOf(err) });
        return false;
    }
}

/**
 * Un lot de verdicts, écrit par Go en une fois. Une action de masse garde les verdicts d'avant,
 * que Ctrl+Z rétablit (undoSheet) ; une action sur l'entrée montrée passe à la suivante à traiter.
 * @param {EntryVerdict[]} verdicts
 * @param {{mass?: boolean, advanceFrom?: number}} [how]
 * @returns {Promise<boolean>}
 */
export async function setVerdicts(verdicts, how = {}) {
    if (verdicts.length === 0) return true;
    const s = get(documentImportStore);
    const byRank = new Map(s.sheet.map((e) => [e.rank, e]));
    /** @type {EntryVerdict[]} */
    const before = [];
    for (const v of verdicts) {
        const e = byRank.get(v.rank);
        if (e) before.push({ rank: v.rank, verdict: verdictOf(e) });
    }
    try {
        const releve = await SetDocumentVerdicts(s.path, s.releve, /** @type {any} */ (verdicts));
        patch(how.mass ? { undo: { label: '', verdicts: before }, selection: [] } : { undo: null });
        await load(releve, s, how.advanceFrom ?? 0);
        return true;
    } catch (err) {
        patch({ error: messageOf(err) });
        return false;
    }
}

/**
 * Une correction écrite, et la règle qu'elle devient quand Go en identifie la cause (même doute, même
 * forme) : la proposition est demandée avant l'écriture, qui remplace ce qui avait été lu.
 * @param {number} rank
 * @param {string} position
 * @returns {Promise<boolean>}
 */
export async function correctEntry(rank, position) {
    const s = get(documentImportStore);
    /** @type {SheetReplay|null} */
    let replay = null;
    try {
        const rp = await ProposeDocumentReplay(s.releve, rank, position);
        // Une règle sans personne à changer se montre aussi : elle dit qu'elle est née, et pourquoi elle ne sert pas.
        if (rp?.rules?.length) {
            replay = {
                rank,
                family: rp.family ?? 0,
                judged: rp.judged ?? 0,
                unread: rp.unread ?? 0,
                rules: /** @type {ReplayRule[]} */ (rp.rules),
                changes: /** @type {ReplayChange[]} */ (rp.changes ?? [])
            };
        }
    } catch (err) {
        // Une correction tient sans sa règle ; seule l'écriture dit si la position est légale.
        logger.warn('replay not proposed', err);
    }
    if (!(await verifyEntry(rank, true, position))) return false;
    patch({ replay });
    return true;
}

/**
 * Les changements qui défont ceux d'un rejeu : chaque entrée revient de `to` à `from`, et la marque
 * laissée par le rejeu s'en va.
 * @param {ReplayChange[]} changes
 * @returns {ReplayChange[]}
 */
export function invertChanges(changes) {
    return changes.map((c) => ({ ...c, from: c.to, to: c.from, undo: !c.undo }));
}

/**
 * Rejoue la dernière correction sur sa famille, en un geste que Ctrl+Z défait ; les entrées changées
 * restent à vérifier, marquées « rejouées », et la planche montre la première.
 * @returns {Promise<boolean>}
 */
export async function replayFamily() {
    const s = get(documentImportStore);
    if (!s.replay || s.replay.changes.length === 0) return false;
    const replay = s.replay;
    const changes = replay.changes;
    try {
        const releve = await ApplyDocumentReplay(s.path, s.releve, /** @type {any} */ (changes));
        patch({ replay: null, undo: { label: '', verdicts: [], changes: invertChanges(changes), replay }, selection: changes.map((c) => c.rank) });
        await load(releve, s);
        showSheetEntry(changes[0].rank);
        return true;
    } catch (err) {
        patch({ replay: null, error: messageOf(err) });
        return false;
    }
}

/**
 * Ctrl+Z : rétablit les verdicts d'avant la dernière action de masse, ou défait le dernier rejeu, dont la
 * proposition revient pour le refaire.
 */
export async function undoSheet() {
    const s = get(documentImportStore);
    if (!s.undo) return false;
    const verdicts = s.undo.verdicts;
    const replayed = !!s.undo.changes?.length;
    const before = s.undo.releve;
    try {
        if (before !== undefined) {
            // Une écriture de contexte ne se défait pas par des verdicts : le Relevé d'avant est remis tel quel.
            await keep(s.path, before);
            patch({ undo: null });
            await load(before, s);
            return true;
        }
        const releve = replayed ? await ApplyDocumentReplay(s.path, s.releve, /** @type {any} */ (s.undo.changes)) : await SetDocumentVerdicts(s.path, s.releve, /** @type {any} */ (verdicts));
        patch({
            undo: null,
            replay: replayed ? (s.undo.replay ?? null) : s.replay,
            selection: replayed ? (s.undo.changes ?? []).map((c) => c.rank) : verdicts.map((v) => v.rank)
        });
        await load(releve, s);
        return true;
    } catch (err) {
        patch({ error: messageOf(err) });
        return false;
    }
}

/**
 * Coche ou décoche un compteur ; les compteurs cochés se cumulent.
 * @param {SheetFilter} filter
 * @param {boolean} [only] ce compteur seul
 */
export function toggleSheetFilter(filter, only = false) {
    const s = get(documentImportStore);
    const filters = only ? [filter] : s.filters.includes(filter) ? s.filters.filter((f) => f !== filter) : [...s.filters, filter];
    refilter({ filters });
}

/** @param {SheetFilter[]} filters */
export function setSheetFilters(filters) {
    refilter({ filters });
}

/** @param {string} cause un champ de doute (dice, cube, score…) */
export function toggleSheetCause(cause) {
    const s = get(documentImportStore);
    refilter({ causes: s.causes.includes(cause) ? s.causes.filter((c) => c !== cause) : [...s.causes, cause] });
}

/** @param {{filters?: SheetFilter[], causes?: string[]}} p */
function refilter(p) {
    const s = { ...get(documentImportStore), ...p };
    const shown = shownEntries(s.sheet, s.filters, s.causes);
    const keep = new Set(shown.map((e) => e.rank));
    patch({ ...p, rank: keepRank(shown, s.rank), selection: s.selection.filter((r) => keep.has(r)) });
}

/** @param {number} delta +1 l'entrée suivante sous les filtres, -1 la précédente */
export function moveSheet(delta) {
    const s = get(documentImportStore);
    const shown = shownSheet();
    if (shown.length === 0) return;
    const at = shown.findIndex((e) => e.rank === s.rank);
    const next = Math.min(shown.length - 1, Math.max(0, (at < 0 ? 0 : at) + delta));
    patch({ rank: shown[next].rank });
}

/** @param {'first'|'last'} edge */
export function moveSheetEdge(edge) {
    const shown = shownSheet();
    if (shown.length > 0) patch({ rank: (edge === 'first' ? shown[0] : shown[shown.length - 1]).rank });
}

/** @param {number} rank */
export function showSheetEntry(rank) {
    patch({ rank });
}

/** N : la prochaine entrée à traiter sous les filtres ; faux quand il n'en reste aucune. */
export function moveToTreat() {
    const next = nextToTreat(shownSheet(), get(documentImportStore).rank);
    if (next) patch({ rank: next.rank });
    return !!next;
}

/**
 * La première entrée de la page donnée ou d'une page suivante, sous les filtres.
 * @param {number} page
 */
export function jumpToPage(page) {
    const shown = shownSheet();
    const e = shown.find((x) => x.page >= page) ?? shown[shown.length - 1];
    if (e) patch({ rank: e.rank });
}

/**
 * L'étape montrée : la vérification ou l'import. Revenir à la vérification peut nommer le
 * filtre et la sélection qui montrent les entrées d'un compte de l'étape Import.
 * @param {'verify'|'import'} step
 * @param {{filters?: SheetFilter[], selection?: number[]}} [show]
 */
export function setStep(step, show = {}) {
    patch({ step });
    if (show.filters) refilter({ filters: show.filters });
    if (show.selection) {
        patch({ selection: show.selection });
        if (show.selection.length > 0) patch({ rank: show.selection[0] });
    }
}

/**
 * Pose des champs de contexte (document.ContextPatch) sur des entrées, par Go en une écriture :
 * nommées par leurs rangs, ou par les pages de leurs diagrammes quand aucun rang n'est donné.
 * Validées, elles deviennent vérifiées avec leur position corrigée ; sinon les entrées jugées
 * restent telles quelles et les autres à vérifier.
 * @param {{ranks?: number[], pages?: [number, number], patch: {dice?: string, cube?: string, turn?: string, score?: string}, verified: boolean, mass?: boolean}} how
 * @returns {Promise<boolean>}
 */
export async function setContext(how) {
    const s = get(documentImportStore);
    const [first, last] = how.pages ?? [0, 0];
    try {
        const releve = await SetDocumentContext(s.path, s.releve, how.ranks ?? [], first, last, /** @type {any} */ (how.patch), how.verified);
        const mass = how.mass ?? ((how.ranks?.length ?? 0) > 1 || !!how.pages);
        if (mass) {
            const n = how.pages ? s.sheet.filter((e) => e.page >= first && e.page <= last && e.position && !e.verified && !e.sampled && !e.rejected).length : (how.ranks?.length ?? 0);
            patch({ undo: { label: '', verdicts: [], releve: s.releve, count: n }, ...(how.verified ? { selection: [] } : {}) });
        } else patch({ undo: null });
        await load(releve, s);
        return true;
    } catch (err) {
        patch({ error: messageOf(err) });
        return false;
    }
}

/** @param {number[]} ranks */
export function setSheetSelection(ranks) {
    patch({ selection: ranks });
}

/** @param {boolean} on */
export function setSheetAdvance(on) {
    patch({ advance: on });
}

/**
 * Tire k entrées au hasard dans une famille, dans l'ordre du document.
 * @param {SheetEntry[]} family
 * @param {number} k
 * @param {() => number} [random]
 */
export function drawSample(family, k, random = Math.random) {
    const pool = [...family];
    for (let i = pool.length - 1; i > 0; i--) {
        const j = Math.floor(random() * (i + 1));
        [pool[i], pool[j]] = [pool[j], pool[i]];
    }
    const picked = new Set(pool.slice(0, k).map((e) => e.rank));
    return family.filter((e) => picked.has(e.rank));
}

// Vignettes recadrées par Go depuis le fichier d'origine : gardées le temps de l'assistant
// seulement, jamais écrites nulle part.
/** @type {Map<string, Promise<string>>} */
const thumbnails = new Map();

/**
 * La vignette du diagramme d'origine (data URL PNG), '' quand la page n'a pas d'image
 * (plateau dessiné par une police : lecture exacte) ou que le document n'est plus là.
 * @param {import('../stores/documentImportStore.js').SheetEntry} e
 * @param {boolean} [urgent] le diagramme montré, servi avant les vignettes de la liste
 */
export function diagramImage(e, urgent = false) {
    const path = get(documentImportStore).path;
    if (!e.rect || !path) return Promise.resolve('');
    const key = `${path}|${e.page}|${e.rect.x}|${e.rect.y}|${e.rect.w}|${e.rect.h}`;
    let p = thumbnails.get(key);
    if (!p) {
        const rect = e.rect;
        p = queued(() => DocumentDiagramImage(path, e.page, rect.x, rect.y, rect.w, rect.h), urgent).catch((err) => {
            logger.warn('no thumbnail for the diagram:', err);
            return '';
        });
        thumbnails.set(key, p);
    }
    return p;
}

// Go décode une page à la fois (document.pageCache) : les vignettes d'une longue liste passent
// deux par deux, dans l'ordre demandé, et le diagramme montré avant elles.
const THUMBNAIL_WORKERS = 2;
/** @type {(() => void)[]} */
const waiting = [];
let running = 0;

/**
 * @template T
 * @param {() => Promise<T>} job
 * @param {boolean} urgent
 * @returns {Promise<T>}
 */
function queued(job, urgent) {
    return new Promise((resolve, reject) => {
        const run = () => {
            running++;
            job()
                .then(resolve, reject)
                .finally(() => {
                    running--;
                    waiting.shift()?.();
                });
        };
        if (running < THUMBNAIL_WORKERS) run();
        else if (urgent) waiting.unshift(run);
        else waiting.push(run);
    });
}

/**
 * La position d'un XGID au format du store, pour la redessiner ; null quand Go ne la lit pas.
 * @param {string} xgid
 */
export async function positionOfXGID(xgid) {
    if (!xgid) return null;
    try {
        const r = await ParsePositionText(xgid.startsWith('XGID=') ? xgid : `XGID=${xgid}`);
        return r?.position ?? null;
    } catch {
        return null;
    }
}

// Le repli assisté : une étape temporaire de l'assistant, sur une page entière. Les gestes
// sont tous facultatifs ; « relire » relance la lecture du document sous ce profil, que le
// Relevé garde dans son en-tête (document.Calibration), comme `document analyze --calibration`.

/**
 * Ouvre l'étape sur une page (de 1) : celle de l'entrée montrée, par défaut.
 * @param {number} [page]
 */
export async function startCalibration(page) {
    const s = get(documentImportStore);
    const at = page || s.sheet.find((e) => e.rank === s.rank)?.page || s.sheet[0]?.page || 1;
    try {
        const image = await DocumentDiagramImage(s.path, at, 0, 0, 1, 1);
        const marks = s.calibration?.page === at ? s.calibration.marks : {};
        patch({ calibration: { page: at, image, gesture: 'field', marks }, error: '' });
    } catch (err) {
        patch({ error: messageOf(err) });
    }
}

/** Quitte l'étape sans rien relire ; la modale reste ouverte. */
export function cancelCalibration() {
    patch({ calibration: null });
}

/** @param {import('../stores/documentImportStore.js').CalibrationGesture} gesture */
export function setCalibrationGesture(gesture) {
    const c = get(documentImportStore).calibration;
    if (c) patch({ calibration: { ...c, gesture } });
}

/**
 * Pose ou retire (undefined) une marque.
 * @param {Partial<import('../stores/documentImportStore.js').CalibrationMarks>} marks
 */
export function setCalibrationMarks(marks) {
    const c = get(documentImportStore).calibration;
    if (!c) return;
    const next = { ...c.marks, ...marks };
    for (const k of Object.keys(next)) if (next[/** @type {keyof typeof next} */ (k)] === undefined) delete next[/** @type {keyof typeof next} */ (k)];
    patch({ calibration: { ...c, marks: next } });
}

/**
 * Le profil tel que Go le lit (document.Calibration), ou null quand aucun geste n'en fait un :
 * le sens de jeu demande un pion de chaque camp, la pile et les pips demandent le plateau.
 * @param {import('../stores/documentImportStore.js').Calibrating} c
 */
export function calibrationOf(c) {
    const m = c.marks;
    /** @type {any} */
    const out = { page: c.page };
    if (m.field) out.field = m.field;
    if (m.bottom && m.top) {
        out.bottom = m.bottom;
        out.top = m.top;
        if (m.home) out.home = m.home;
    }
    if (m.field && m.stackBase && m.stackTop && (m.stackCount ?? 0) >= 2) out.stack = { base: m.stackBase, top: m.stackTop, count: m.stackCount };
    if (m.field && m.pips) out.pips = m.pips;
    return Object.keys(out).length > 1 ? out : null;
}

/** Relit le document sous le profil montré ; le Relevé neuf remplace l'ancien. */
export async function applyCalibration() {
    const s = get(documentImportStore);
    const c = s.calibration && calibrationOf(s.calibration);
    if (!c) return;
    cancelRequested = false;
    const off = followProgress();
    patch({ phase: 'reading', calibration: null, error: '' });
    try {
        const releve = await AnalyzeDocumentCalibrated(s.path, '', '', JSON.stringify(c));
        // Stopped part way, the new reading would replace a whole one with its first pages.
        if (isPartial(releve)) {
            patch({ phase: 'review' });
            return;
        }
        await keep(s.path, releve);
        patch({ sheet: [], filters: [], causes: [], rank: 0, selection: [], undo: null, replay: null });
        await load(releve);
    } catch (err) {
        if (isCancellation(err)) {
            patch({ phase: 'review' });
            return;
        }
        logger.error('could not read the document under its calibration:', err);
        patch({ phase: 'review', error: messageOf(err), calibration: s.calibration });
    } finally {
        off();
        patch({ progress: null });
    }
}

// Un diagramme manqué : une étape temporaire de l'assistant, sur une page entière ; la zone tracée
// coin à coin est relue par Go avec le même lecteur et l'entrée prend sa place dans le Relevé.

/**
 * Ouvre l'étape sur une page (de 1).
 * @param {number} page
 */
export async function startAdding(page) {
    const s = get(documentImportStore);
    if (!s.path || page < 1) return;
    try {
        const image = await DocumentDiagramImage(s.path, page, 0, 0, 1, 1);
        patch({ adding: { page, image, zone: null }, error: '' });
    } catch (err) {
        patch({ error: messageOf(err) });
    }
}

/** La planche a ouvert le plateau éditable de l'entrée ajoutée. */
export function clearEditRank() {
    patch({ editRank: 0 });
}

/** Quitte l'étape sans rien ajouter. */
export function cancelAdding() {
    patch({ adding: null });
}

/** @param {{x: number, y: number, w: number, h: number}|null} zone */
export function setAddingZone(zone) {
    const a = get(documentImportStore).adding;
    if (a) patch({ adding: { ...a, zone } });
}

/**
 * Relit la zone ; l'entrée ajoutée devient l'entrée montrée. Les rangs qui suivent avancent d'un :
 * la sélection et l'annulation, qui les nomment, sont vidées.
 * @returns {Promise<boolean>}
 */
export async function applyAdding() {
    const s = get(documentImportStore);
    const a = s.adding;
    if (!a?.zone) return false;
    const z = a.zone;
    try {
        const releve = await AddDocumentDiagram(s.path, s.releve, a.page, z.x, z.y, z.w, z.h);
        patch({ adding: null, selection: [], undo: null, replay: null, filters: [], causes: [] });
        await load(releve);
        const added = get(documentImportStore).sheet.find((e) => e.page === a.page && e.rect && overlapping(e.rect, z));
        // Une zone que le lecteur n'a pas lue arrive sans position : le plateau éditable s'ouvre
        // aussitôt, c'est le seul geste qui reste à faire.
        if (added) patch({ rank: added.rank, editRank: added.position ? 0 : added.rank });
        return true;
    } catch (err) {
        patch({ error: messageOf(err) });
        return false;
    }
}

/**
 * Deux rectangles d'une page qui se recouvrent.
 * @param {{x: number, y: number, w: number, h: number}} a
 * @param {{x: number, y: number, w: number, h: number}} b
 */
function overlapping(a, b) {
    return Math.min(a.x + a.w, b.x + b.w) > Math.max(a.x, b.x) && Math.min(a.y + a.h, b.y + b.h) > Math.max(a.y, b.y);
}
