<!--
  TranscriptionPanel — the library's transcription drafts and the draft open.

  A Transcription is a draft of a match being typed in, distinct from the Match
  it produces (ADR-0045). The panel is a CLIENT of the Go engine (ADR-0045
  rule 9): every gesture goes to ApplyTranscriptionGesture and comes back as a
  whole annotated document; it derives no score, Crawford or side on roll.

  Creation asks only the length (0 = money, fonctionnel.md §1.1). The candidate
  list is the library's 0-ply ranking of every play (TranscriptionCandidates),
  shown and never stored (ADR-0045 rule 8). Mouse triggers (dice triangle, cube
  row, board cube, Transcript context menu) go through the key machine and
  `applyResult`, like a keystroke. Corrections are marked by the Replay, never
  refused (ADR-0044); the undo stack lives in Go's transcript.Editor and a
  crash may lose it (ADR-0045 rule 1). Save/export/close logic lives in
  services/transcriptionSave.js.
-->
<script>
    import { onMount, onDestroy, untrack, tick } from 'svelte';
    import NewButton from './panels/NewButton.svelte';
    import PanelHeader from './panels/PanelHeader.svelte';
    import PanelTable from './panels/PanelTable.svelte';
    import { t, tMsg } from '../i18n';
    import { setStatusBarMessage } from '../services/databaseService.js';
    import { logger } from '../utils/logger.js';
    import { databaseLoadedStore, libraryChangedStore } from '../stores/databaseStore.js';
    import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
    import { positionStore } from '../stores/positionStore.js';
    import { selectedMoveStore } from '../stores/analysisStore.js';
    import { panelKeyGuard, isBoardNavigationKey } from '../services/keyboardService.js';
    import { registerKeys } from '../services/keyDispatch.js';
    import { isBareLetter } from '../utils/keys.js';
    import { isMoneyPosition } from '../utils/cubeDecision.js';
    import { flawText } from '../utils/transcriptFlaws.js';
    import {
        PHASE,
        COMMAND,
        MODE,
        transcriptionMode,
        pressKey,
        applyCandidates,
        selectCandidate,
        cursorCommands,
        cursorStop,
        currentStop,
        insertingBefore,
        initialKeyState,
        enterDicePair,
        enterSingleDie,
        cubeGesture,
        selectionDelta,
        beginResign,
        resignWithLevel,
        cancelResign,
        menuCommands,
        dieOf,
        onBar,
        DANCE_ROLLS,
        DICE_KINDS
    } from '../services/transcriptionKeys.js';
    import { createKeyOrder } from '../services/keyOrder.js';
    import CandidateMovesTable from './CandidateMovesTable.svelte';
    import DiceTriangle from './DiceTriangle.svelte';
    import CubeActionRow from './CubeActionRow.svelte';
    import RepereNudge from './RepereNudge.svelte';
    import ReviewStop from './ReviewStop.svelte';
    import { reviewProgress, reviewAt, pendingFrom, reviewStretch, acceptRestGesture, acceptRestCount, isPending, REVIEW_MARK, REVIEW_REASON_KEY } from '../services/transcriptionReview.js';
    import ResignLevelModal from './ResignLevelModal.svelte';
    import ContextMenu from './ContextMenu.svelte';
    import TranscriptView, { cursorRowNumber } from './TranscriptView.svelte';
    import TranscriptionModeBadge from './TranscriptionModeBadge.svelte';
    import { closeOnEscape } from '../services/escapeService.js';
    import TranscriptionMetadata from './TranscriptionMetadata.svelte';
    import VideoDock from './VideoDock.svelte';
    import { rateKeyDirection } from '../utils/videoRate.js';
    import {
        theatreAvailableStore,
        theatreStore,
        theatreTargetStore,
        theatreHolds,
        theatreRotateStore,
        theatreEndStore,
        theatreCubeStore,
        theatreRepereStore,
        theatreReviewStore,
        REPERE_STEP_MS,
        enterTheatre
    } from '../services/transcriptionTheatre.js';
    import { fmtClock, fmtClockTenths } from '../utils/decisionTime.js';
    import {
        transcriptionListStore,
        transcriptionStore,
        transcriptionKeyStore,
        transcriptionHistoryStore,
        transcriptionHistoryActionStore,
        transcriptionCubeRequestStore,
        transcriptionWheelStore,
        transcriptionInfoStore,
        transcriptionPromptStore,
        transcriptionBoardSwapStore,
        transcriptionArrowsStore,
        transcriptionModeStore,
        setTranscription,
        clearTranscription,
        transcriptionLibrary,
        resetTranscriptionKeys,
        noticeTranscription,
        clearTranscriptionNotice,
        assistAvailableStore,
        transcriptionAssistStore,
        setAssistOn,
        transcriptionPriorStore,
        transcriptionDecodingStore,
        transcriptionAssistProgressStore,
        transcriptionAssistPauseStore,
        transcriptionAssistRestStore,
        transcriptionSuiteStore
    } from '../stores/transcriptionStore.js';
    import {
        assistCounts,
        proposalAt,
        doubtfulFrom,
        acceptUpToPlan,
        firstUnsure,
        withdrawAllGesture,
        withdrawOneGesture,
        fictiveProposeGesture,
        ASSIST_MARK,
        REASON_PRIOR
    } from '../services/transcriptionAssist.js';
    import { databasePathStore } from '../stores/databaseStore.js';
    import { anchorSlot, decodeDraft, NO_REPERE, repereOf } from '../services/assistDecoding.js';
    import { changeOf, follow, requestFrom } from '../services/assistRecalc.js';
    import { afterUserActions, bareAction, isWhollyProposed, retypedAfter } from '../services/transcriptionAssist.js';
    import { gameEndAt, nextCubeValue } from '../services/transcriptionCube.js';
    import { assistReadingStore, startReading, stopReading as stopVideoReading } from '../services/assistReading.js';
    import Modal from './Modal.svelte';
    import { writeTextToClipboard } from '../services/clipboardService.js';
    import { quizPlayStore, armBoardMove } from '../stores/quizPlayStore.js';
    import { transcriptionArrows } from '../services/transcribedArrows.js';
    import { newBoardPlay, undoBoardStep, stepsFromNotation, boardAfterSteps, parseDiceMove } from '../services/transcriptionPlay.js';
    import { alivePlays, completedPlay } from '../services/quizPlay.js';
    import {
        ListTranscriptions,
        CreateTranscription,
        ImportTranscription,
        OpenTranscription,
        ApplyTranscriptionGesture,
        TranscriptionMAT,
        TranscriptionCandidates,
        ReadTranscribedPlay
    } from '../../wailsjs/go/database/Database.js';
    import { GetGammonNetTranscriptionPly } from '../../wailsjs/go/main/Config.js';
    import { LegalMoves, PickTranscriptionFile, ReadFileContent, PickTranscriptionVideo, YouTubeWatchURL, PlayableVideoSource } from '../../wailsjs/go/gui/App.js';
    import { boundsOf, clampToBounds, formatVideoTime } from '../utils/videoBounds.js';
    import { finishDraft, exportDraftMat, abandonDraft, draftState } from '../services/transcriptionSave.js';
    import { get } from 'svelte/store';
    import { createCursorFollower, createTypingPoint, isTyping, typedRoll } from '../services/videoFollow.js';
    import { lastRepere, saveVideoResume, videoResumeMs } from '../services/videoResume.js';
    import { loadVideoRotation, nextRotation, saveVideoRotation } from '../services/videoRotation.js';
    import { visionEventsStore, pushVisionEvent, resetVisionEvents } from '../stores/visionEventsStore.js';
    import VisionBenchExport from './VisionBenchExport.svelte';
    import { createVisionSession } from '../services/visionSession.js';
    import AssistStatus from './AssistStatus.svelte';
    import AssistProgress from './AssistProgress.svelte';
    import { assistAvancementStore } from '../services/assistAvancement.js';
    import { createMoveAssistant } from '../services/moveAssistant.js';
    import { READ_STATE, pickToShow, rollToRead } from '../services/assistPick.js';
    import { jumpTarget, snapRollTime, timelineMarkers, recentOverlay, viewLost as visionViewLost } from '../services/visionTimeline.js';
    import { toCssPx } from '../utils/uiZoom.js';
    import { readOfLibrary, isLibraryLeft } from '../stores/groupActivityStore.js';

    // Mirrors Go's transcript.DefaultMatchLength: the form shows it before any call.
    /** @typedef {import('../services/transcriptionKeys.js').KeyState} KeyState */
    /** @typedef {import('../services/transcriptionPlay.js').BoardPlayState} BoardPlayState */
    /**
     * Une commande de la machine à touches, ou celle d'un coup posé par ses pas.
     *
     * @typedef {import('../services/transcriptionKeys.js').KeyCommand & {steps?: {from: number, to: number}[], board?: any, untimed?: boolean, hole?: boolean, slots?: number[], assist?: string, level?: number}} PanelCommand
     */
    /** @typedef {{move: any, gen: number, steps: any[], after?: import('../../wailsjs/go/models').domain.Board}} Candidate */

    const DEFAULT_MATCH_LENGTH = 7;

    let busy = $state(false);
    let error = $state('');
    let showForm = $state(false);
    // Text, not a number: a number-bound input turns "empty" into 0, i.e. money.
    let formLength = $state('');
    let formJacoby = $state(true);
    let formBeaver = $state(false);
    let panelEl = $state(/** @type {HTMLElement | null} */ (null));
    // Volet des métadonnées, replié par défaut ; l'en-tête vit dans le document.
    let metaOpen = $state(false);

    // Échap referme le formulaire ; le blur valide d'abord le champ en cours de saisie.
    $effect(() => {
        if (!metaOpen) return;
        return closeOnEscape(() => {
            if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
            metaOpen = false;
            // Le champ flou emportait le focus : sans lui le panneau ne reçoit plus les touches du jet.
            panelEl?.focus({ preventScroll: true });
        });
    });

    // ── la vidéo (ADR-0082) ──────────────────────────────────────────────
    // Le volet n'est qu'un fournisseur d'instants : le moteur pose les Repères
    // des gestes qui en portent un, le panneau ne fait que lire l'horloge.

    /** @type {any} */
    let videoPane = $state(null);
    // The bar's two menus open under their button; null while closed.
    /** @type {{ x: number, y: number } | null} */
    let videoMenu = $state(null);
    /** @type {{ x: number, y: number } | null} */
    let moreMenu = $state(null);
    let videoMenuOpen = $derived(videoMenu !== null);
    // The video shows beside the board rather than in this panel.
    let videoOnBoard = $state(false);
    let youtubeOpen = $state(false);
    let youtubeField = $state('');
    /** What the field states: the video itself, or the internet link played where its file is missing. */
    let youtubeMode = $state(/** @type {'source' | 'link'} */ ('source'));
    /** @type {HTMLInputElement | null} */
    let youtubeInput = $state(null);
    const VIDEO_HEIGHT_KEY = 'blunderdb.transcription.videoHeight';
    // While the video plays, its instant is kept this often for the next opening.
    const RESUME_SAVE_EVERY_MS = 5000;
    const VIDEO_HEIGHT_MIN = 120;
    const VIDEO_HEIGHT_MAX = 900;
    let videoHeight = $state(readVideoHeight());

    let draft = $derived($transcriptionStore);
    let annotated = $derived(draft?.annotated ?? null);
    // The draft's video: its file or source, the internet link played when that file is missing here,
    // and the match's interval in the media.
    let videoStored = $derived(annotated?.document?.header?.video_source ?? '');
    let videoLink = $derived(annotated?.document?.header?.video_url ?? '');
    let videoBounds = $derived(boundsOf(annotated?.document?.header));
    // The media's length once its player read it, kept with the source it belongs to.
    let videoLength = $state({ source: '', ms: /** @type {number | null} */ (null) });
    let videoBoundsKey = $derived(JSON.stringify(videoBounds));
    let videoResolved = $state({ key: '', to: '' });
    let videoResolveKey = $derived(JSON.stringify([videoStored, videoLink]));
    // Without a link, or over a web source, nothing is to be resolved; a file with a link is, once.
    let videoSource = $derived(!videoLink || !videoStored || /^https?:\/\//i.test(videoStored) ? videoStored || videoLink : videoResolved.key === videoResolveKey ? videoResolved.to : '');
    let videoDurationMs = $derived(videoLength.source === videoSource ? videoLength.ms : null);
    $effect(() => {
        const key = videoResolveKey;
        const [stored, link] = [videoStored, videoLink];
        if (!link || !stored || /^https?:\/\//i.test(stored)) return;
        let cancelled = false;
        PlayableVideoSource(stored, link)
            .then((to) => !cancelled && (videoResolved = { key, to: to || stored }))
            .catch(() => !cancelled && (videoResolved = { key, to: stored }));
        return () => {
            cancelled = true;
        };
    });
    let draftId = $derived(draft?.id ?? null);
    // Where the draft's video opens: where the user left it, else a little before the last
    // Repère (services/videoResume.js). Read once per draft and source: the player takes it
    // only when it mounts, and the Cursor stays at the end where the user types.
    let videoStart = $derived.by(() => {
        const id = draftId;
        const src = videoSource;
        return src ? untrack(() => clampToBounds(videoResumeMs(id, annotated?.actions), videoBounds)) : 0;
    });
    let keys = $derived($transcriptionKeyStore);
    // `awaits` : ce que le document attend après sa dernière Action ;
    // `expects` : ce qu'attend la cellule sous le curseur (`entry.kind`), sinon
    // `awaits`.
    let awaits = $derived(annotated?.next?.expects ?? '');
    // L'Action sous le Cursor est seulement montrée par la vidéo : ce qui est tapé va en fin de
    // document, `entry` n'est donc la cellule de personne.
    let shown = $derived(annotated?.shown === true);
    let entry = $derived(shown ? null : (annotated?.entry ?? null));
    // Un créneau ouvert derrière un match gagné n'attend rien : le moteur y refuse toute Action.
    let pastEnd = $derived(annotated?.finished === true && entry?.replacing === false && entry.at >= (annotated.actions?.length ?? 0));
    let expects = $derived(pastEnd ? '' : entry?.kind || awaits);
    // Premier coup d'une partie : ses deux dés sont le jet d'ouverture, dé du
    // joueur 1 puis du joueur 2, et le moteur donne le coup au plus fort. Lu
    // sur la cellule sous le curseur, sinon sur la fin du document.
    let gameStart = $derived(entry ? entry.game_start === true : annotated?.next?.game_start === true);
    /** @type {any} */
    let transcriptView = $state(null);
    // Discriminant de la touche chiffrée : Saisie ou décision existante (ADR-0092).
    let mode = $derived(shown ? MODE.ENTRY : transcriptionMode(annotated));
    // Cellule tenue par le curseur, aucun dé tapé : les gestes de videau y
    // corrigent au rang de l'Entry. Dès qu'un dé est tapé, `t`/`p` cessent
    // d'être des réponses (`p` redevient le compte de pips global).
    let editingSlot = $derived(!!entry && !(entry.dice?.[0] > 0) && !(entry.dice?.[1] > 0));
    // The end of game under the Cursor, and whether its cube value is typed there: on an end the
    // assistant proposed, or one whose value the user just typed, while the Cursor stays on it.
    let cursorEnd = $derived(gameEndAt(annotated, annotated?.cursor ?? -1));
    // Set only from the engine's answer to `cube_value`: a value refused leaves a hand-typed end as it was.
    let valueEnd = $state(/** @type {number | null} */ (null));
    $effect(() => {
        const cursor = annotated?.cursor ?? null;
        if (cursor !== untrack(() => valueEnd)) valueEnd = null;
    });
    let cubeEnd = $derived(!!cursorEnd && (cursorEnd.proposed || cursorEnd.end === valueEnd));
    let keyContext = $derived({ expects, mode, editing: editingSlot, shown, cubeEnd });

    // The Propositions of the draft (ADR-0126): drawn, counted and walked while there is one; the
    // switch only decides whether the assistant writes more. Without any, nothing of this exists.
    let assistCount = $derived($assistAvailableStore ? assistCounts(annotated) : { proposals: 0, doubtful: 0, prior: 0 });
    let assistShown = $derived(assistCount.proposals > 0);
    // The draft whose walk between the doubtful keeps to the plays the engine's prior changed.
    let priorWalk = $state(/** @type {number | null} */ (null));
    let walkedReason = $derived(assistCount.prior > 0 && priorWalk !== null && priorWalk === draftId ? REASON_PRIOR : null);
    let cursorProposal = $derived(assistShown ? proposalAt(annotated, annotated?.cursor ?? -1) : null);
    // The review by exception (services/transcriptionReview.js): the engine says where it stops.
    let review = $derived(assistShown ? reviewProgress(annotated, annotated?.cursor ?? -1) : null);
    let cursorReview = $derived(assistShown ? reviewAt(annotated, annotated?.cursor ?? -1) : null);
    let reviewShown = $derived(!!review && review.total > 0);
    let reviewView = $derived.by(() => {
        if (!reviewShown || !review) return null;
        const info = annotated?.actions?.[annotated?.cursor ?? -1];
        const dice = info?.before?.dice;
        const rolled = dice?.[0] > 0 ? `${dice[0]}${dice[1]}: ` : '';
        const reasons = cursorReview?.reasons ?? [];
        const marks = reasons.map((r) => (r === 'doubtful' ? ASSIST_MARK[cursorProposal?.state ?? 'check'] : REVIEW_MARK[r])).join('');
        return {
            rank: review.rank,
            total: review.total,
            pending: review.pending,
            marks,
            why: reasons.map((r) => (REVIEW_REASON_KEY[r] ? $t(REVIEW_REASON_KEY[r]) : r)).join(' · '),
            move: cursorReview && info ? `${rolled}${info.notation ?? ''}` : '',
            rest: acceptRestCount(annotated, staleFrom, staleOf),
            blocked: (review.items ?? []).some((/** @type {any} */ r) => isPending(r) && annotated?.document?.actions?.[r.index]?.assist),
            onNext: () => goDoubtful(1),
            onPrev: () => goDoubtful(-1),
            // A decoding under way still replaces the old suite: nothing of it is taken as is.
            onAcceptRest: $transcriptionDecodingStore ? null : acceptRest
        };
    });

    // L'indicateur de la barre (ADR-0092) : le mode, ce qu'Entrée valide, ce que font les
    // chiffres. Le théâtre cache cette barre : il montre le même, lu dans le store.
    let modeBadge = $derived(
        draft
            ? {
                  mode: transcriptionMode(annotated),
                  n: cursorRowNumber(annotated),
                  move: shown ? '' : entry?.notation || (keys.phase === PHASE.ROLL || keys.phase === PHASE.CANDIDATE ? ($selectedMoveStore ?? '') : ''),
                  rolled: !shown && (keys.phase === PHASE.ROLL || keys.phase === PHASE.CANDIDATE),
                  phase: DICE_KINDS.has(expects) ? keys.phase : 'answer',
                  ...(shown ? { shown } : {}),
                  ...(cursorProposal ? { proposal: cursorProposal.state } : {}),
                  ...(cubeEnd && cursorEnd ? { cube: cursorEnd.value } : {})
              }
            : null
    );
    $effect(() => {
        transcriptionModeStore.set(modeBadge);
    });

    // Length 0 = money, the only case asking for the session's rules (ADR-0028).
    let formIsMoney = $derived(formLength.trim() === '0');
    let formValid = $derived(/^\d+$/.test(formLength.trim()));

    // Length of the latest draft, else 7 (fonctionnel.md §1.1); an unreadable draft carries -1.
    function defaultLength() {
        const last = $transcriptionListStore.find((row) => row.match_length >= 0);
        return last ? String(last.match_length) : String(DEFAULT_MATCH_LENGTH);
    }

    async function refresh() {
        if (!$databaseLoadedStore) {
            transcriptionListStore.set([]);
            return;
        }
        try {
            transcriptionListStore.set((await readOfLibrary(() => ListTranscriptions())) ?? []);
            error = '';
        } catch (err) {
            if (isLibraryLeft(err)) return;
            logger.error('Failed to list the transcription drafts:', err);
            error = String(err);
        }
    }

    // Refresh on tab entry and library change: another file's drafts must not survive an open.
    $effect(() => {
        void $databaseLoadedStore;
        void $libraryChangedStore;
        if ($activeTabStore === 'transcription') refresh();
    });

    function openForm() {
        formLength = defaultLength();
        formJacoby = true;
        formBeaver = false;
        showForm = true;
    }

    async function createDraft() {
        if (busy || !$databaseLoadedStore || !formValid) return;
        busy = true;
        const length = Number(formLength.trim());
        try {
            const state = await CreateTranscription(
                /** @type {any} */ ({
                    match_length: length,
                    jacoby: length === 0 ? formJacoby : false,
                    beaver: length === 0 ? formBeaver : false
                })
            );
            setTranscription(state);
            resetTranscriptionKeys();
            showForm = false;
            await refresh();
            error = '';
        } catch (err) {
            logger.error('Failed to create a transcription draft:', err);
            error = String(err);
        } finally {
            busy = false;
        }
    }

    // Un .mat ou un document JSON devient un brouillon ouvert ; un refus n'écrit rien.
    async function importDraft() {
        if (busy) return;
        busy = true;
        try {
            const path = await PickTranscriptionFile();
            if (!path) {
                error = '';
                return;
            }
            const file = await ReadFileContent(path);
            if (file.error) throw new Error(file.error);
            setTranscription(await ImportTranscription(file.content));
            resetTranscriptionKeys();
            showForm = false;
            await refresh();
            error = '';
        } catch (err) {
            logger.error('Failed to import a transcription draft:', err);
            error = String(err);
        } finally {
            busy = false;
        }
    }

    /** @param {any} row */
    async function openDraft(row) {
        if (busy || !row) return;
        busy = true;
        try {
            setTranscription(await OpenTranscription(row.id));
            resetTranscriptionKeys();
            keyOrder = null;
            error = '';
            const { annotated: ann } = get(transcriptionStore) ?? {};
            order().settle(Promise.resolve(), () => resumeRoll(ann?.entry, ann?.actions?.[ann.cursor ?? 0]));
        } catch (err) {
            logger.error('Failed to open a transcription draft:', err);
            error = String(err);
        } finally {
            busy = false;
        }
    }

    // Back to the list; the draft stays, resumable from it (it leaves only by Terminer or Abandonner).
    const backToList = () =>
        exiting(async () => {
            clearTranscription();
            await refresh();
        });

    // Terminer, exporter, abandonner. `busy` verrouille : un second Ctrl+Entrée
    // relancerait l'écriture du match entier.

    /**
     * Le brouillon une fois servis les gestes déjà tapés, ou null s'il a été
     * quitté entre-temps : terminer, exporter ou abandonner part de ce que
     * l'utilisateur a écrit, jamais d'un document en retard d'une frappe.
     */
    async function settledDraft() {
        const stillOurs = sameDraft();
        await order().drained();
        await pending;
        return stillOurs() ? draft : null;
    }

    /** Tells later whether the draft open now still is, in the same library. */
    function sameDraft() {
        // The stores, not what the panel derives from them: a tab left does not stop what was typed.
        const id = get(transcriptionStore)?.id;
        const library = transcriptionLibrary();
        return () => id != null && get(transcriptionStore)?.id === id && transcriptionLibrary() === library;
    }

    /** An exit is under way: nothing more is typed, what was typed before it is written first. */
    let closing = false;
    /** It is written: from there the draft takes no gesture at all. */
    let leaving = false;

    /** The exit under way: what the assistant proposes meanwhile waits for it. */
    let exit = Promise.resolve();

    /** @param {(current: any) => Promise<unknown>} work */
    function exiting(work) {
        if (busy || !draft) return exit;
        busy = closing = true;
        const run = async () => {
            try {
                const current = await settledDraft();
                leaving = true;
                if (current) await work(current);
            } finally {
                busy = closing = leaving = false;
            }
        };
        const done = run();
        exit = done.catch(() => {});
        return done;
    }

    // Terminer libère le brouillon : le panneau revient à la liste.
    const handleFinish = () =>
        exiting(async (current) => {
            if (!(await finishDraft(current))) return;
            error = '';
            clearTranscription();
            await refresh();
        });

    const handleExport = () => exiting(exportDraftMat);

    const handleAbandon = () =>
        exiting(async (current) => {
            if (!(await abandonDraft(current))) return;
            clearTranscription();
            await refresh();
        });

    // Ce que Terminer fera : créer un Match, ou remplacer celui dont le
    // brouillon a été ouvert.
    let exitState = $derived(draftState(draft));

    // Each command becomes one gesture, sent in order through one promise chain
    // (never a bare `await` per handler) so keystrokes' round trips never interleave.

    let pending = Promise.resolve();
    /** How many batches of gestures have no answer yet. */
    let inFlight = 0;

    /** @type {ReturnType<typeof createKeyOrder> | null} */
    let keyOrder = null;

    /** The order of the keystrokes of the draft open now (services/keyOrder.js). */
    function order() {
        if (!keyOrder?.ours()) {
            // What was typed on the version that lost a conflict goes with it.
            const [stillOurs, epoch] = [sameDraft(), conflictEpoch];
            keyOrder = createKeyOrder({ ours: () => stillOurs() && epoch === conflictEpoch, sent: () => pending, inFlight: () => inFlight });
        }
        return keyOrder;
    }

    // Candidates ranked by 0-ply; `gen` is the index in the engine's `Candidates`
    // order, which `select_candidate` addresses.
    let ranked = $state(/** @type {Candidate[]} */ ([]));
    // Unranked (score beyond the MET, no weights): plays still listed in generator order.
    let unranked = $state(false);
    // The last roll allowed no play at all: the `dance` Action was recorded on
    // its own, without a keystroke.
    let danced = $state(false);

    /** @param {PanelCommand} command */
    function gestureOf(command) {
        switch (command.kind) {
            case COMMAND.DIE:
                return { Kind: 'enter_die', Die: command.value };
            case COMMAND.CLEAR:
                return { Kind: 'clear_dice' };
            case COMMAND.VALIDATE:
                return { Kind: 'validate' };
            case COMMAND.DANCE:
                return { Kind: 'dance' };
            // Coup posé par ses pas (ADR-0052). `BoardAfter` ne vient que des
            // chemins qui peuvent être illégaux ; le moteur le jette dès qu'un
            // coup légal atteint ce plateau (transcript.validate).
            case COMMAND.ENTER_PLAY:
                return {
                    Kind: 'enter_play',
                    Steps: (command.steps ?? []).map((step) => ({ from: step.from, to: step.to, hit: false })),
                    BoardAfter: command.board ?? null
                };
            // Pas de `HasSide` : le moteur prend le camp attendu (transcript.cubeGesture).
            case COMMAND.DOUBLE:
                return { Kind: 'double' };
            case COMMAND.TAKE:
                return { Kind: 'take' };
            case COMMAND.PASS:
                return { Kind: 'pass' };
            // Camp au trait par défaut ; `flip_side` le change ensuite (fonctionnel.md §1.2, §2).
            case COMMAND.RESIGN:
                return { Kind: 'resign', Level: command.value };
            // Le match entier, rien ne suit : `transcript.KindForfeit`, pas une résignation.
            case COMMAND.FORFEIT:
                return { Kind: 'forfeit' };
            case COMMAND.CURSOR_BACK:
                return { Kind: 'cursor_back' };
            case COMMAND.CURSOR_FORWARD:
                return { Kind: 'cursor_forward' };
            case COMMAND.CURSOR_TO:
                return { Kind: 'cursor_to', At: command.index, Hole: !!command.hole };
            case COMMAND.CHOOSE:
                return { Kind: 'cursor_to', At: annotated?.cursor ?? 0, Hole: false };
            // Gestes de correction, sans camp : le moteur le propose, seuls
            // `flip_side` et `flip_onward` le changent (ADR-0045 §4).
            case COMMAND.INSERT_BEFORE:
                return { Kind: 'insert_before' };
            case COMMAND.INSERT_AFTER:
                return { Kind: 'insert_after' };
            case COMMAND.DELETE:
                return { Kind: 'delete' };
            case COMMAND.DELETE_MANY:
                return { Kind: 'delete_many', Slots: command.slots };
            case COMMAND.DOUBLE_TAKE_BEFORE:
                return { Kind: 'double_take_before', At: command.index };
            case COMMAND.CUBE_VALUE: {
                const value = cursorEnd ? nextCubeValue(command, cursorEnd.value) : null;
                if (value === null || !cursorEnd) return null;
                return { Kind: 'cube_value', At: cursorEnd.end, Cube: value };
            }
            case COMMAND.RESIGN_AFTER_ROLL:
                return { Kind: 'resign_after_roll', At: command.index, Level: command.level };
            case COMMAND.FLIP_SIDE:
                return { Kind: 'flip_side' };
            case COMMAND.FLIP_ONWARD:
                return { Kind: 'flip_onward' };
            // Pile en mémoire dans transcript.Editor, hors de transcript.Apply (pure).
            case COMMAND.UNDO:
                return { Kind: 'undo' };
            case COMMAND.REDO:
                return { Kind: 'redo' };
            case COMMAND.SELECT: {
                // Rang dans la liste montrée, réduite par les pas joués (ADR-0052).
                const entry = reachable(/** @type {BoardPlayState | null} */ (get(quizPlayStore)))[/** @type {number} */ (command.index)];
                if (!entry) return null;
                const gesture = /** @type {any} */ ({ Kind: 'select_candidate', Candidate: entry.gen });
                // The engine refuses the rank of another list rather than write another play.
                if (entry.steps?.length) gesture.Steps = entry.steps;
                return command.assist === undefined ? gesture : { ...gesture, Assist: { state: command.assist } };
            }
            default:
                return null;
        }
    }

    // Converted synchronously: a `select` rank refers to the list at keystroke time.
    /** @param {PanelCommand[]} commands @param {number | null} [now] the video's instant at the keystroke */
    function run(commands, now = videoNow()) {
        rememberSteps(commands);
        // A correction in place keeps the Repères it had: the engine ignores an instant
        // there, and the panel sends none. A walk in the batch leads onto an Action that
        // already exists. A validation ends the correction: what follows it opens a new
        // Action at the end of the document.
        let inPlace = entry?.replacing === true || commands.some((c) => WALKS.has(c.kind) || c.kind === COMMAND.CHOOSE);
        // The video is behind the last Repère while it only shows a play: an instant read there is
        // not the one of the roll typed at the end.
        // The roll being typed counts as one: its own instant may be later than every Repère.
        const last = lastRepere(annotated?.actions);
        const behind = () => now !== null && [last, rollTick].some((ms) => ms !== null && now < ms);
        // A play typed and preselected but not validated: a cube gesture validates it on
        // the way, as the next roll's digit does, without an instant.
        const pendingPlay = !inPlace && entry?.dice?.[0] > 0 && entry?.dice?.[1] > 0;
        // A cube decision starts at the previous Action's instant and is never estimated:
        // without it, say how to measure it.
        if (videoSource && !inPlace && !pendingPlay && commands.some((c) => CUBE_KINDS.has(c.kind) && c.kind !== COMMAND.RESIGN && c.kind !== COMMAND.FORFEIT) && !previousTimed()) {
            noticeTranscription('transcription.notice.cubeUntimed');
        }
        /** @type {any[]} */
        const gestures = [];
        // The engine keeps who picked the play: only a validation the user makes for itself takes
        // the assistant's as their own.
        const assisted = !inPlace && (pick !== null || !!entry?.assist);
        if (commands.some((c) => c.assist === undefined)) {
            stopReading();
            unpick();
        }
        commands.forEach((command, i) => {
            const gesture = /** @type {any} */ (gestureOf(command));
            if (!gesture) return;
            if (assisted && command.kind === COMMAND.VALIDATE && i === commands.length - 1 && !command.untimed) gesture.Confirmed = true;
            // A validation that the next roll's digit carries is not the moment the play
            // was finished on screen: it leaves the action untimed rather than timed wrong
            // (ADR-0082 rule 3). Only a validation that ends its batch — Enter, a
            // double-click, a play finished on the board — is explicit.
            const implicit = command.kind === COMMAND.VALIDATE && i < commands.length - 1;
            // The keys are ahead of the gestures: one die alone is the first when the second is awaited.
            const firstDie = command.kind === COMMAND.DIE && (commands[i + 1]?.kind === COMMAND.DIE || get(transcriptionKeyStore).phase === PHASE.DIE1);
            if (firstDie) rollTick = null;
            if (firstDie || CUBE_KINDS.has(command.kind)) {
                rewound = (shown || undone || rewound) && behind();
                undone = false;
            }
            // The video gone back past the roll being typed shows a play already seen, as a
            // play shown or undone does: between two dice or before Enter alike.
            if (rollTick !== null && now !== null && now < rollTick) rewound = true;
            if (now !== null && !(rewound && behind()) && !inPlace && TIMED.has(command.kind) && !implicit && !command.untimed) {
                // The first die of the Action is the roll falling: a rest of the dice detected
                // sure around this instant says when they did (ADR-0109 rule 5).
                const snapped = command.kind === COMMAND.DIE ? snapRollTime(get(visionEventsStore), now / 1000) : null;
                gesture.TickMS = snapped === null ? now : Math.round(snapped * 1000);
                gesture.HasTick = true;
                if (firstDie) rollTick = gesture.TickMS;
            }
            // A resignation takes the pending play back instead of validating it.
            const resigns = command.kind === COMMAND.RESIGN || command.kind === COMMAND.FORFEIT;
            const untimedValidation = (implicit || (pendingPlay && CUBE_KINDS.has(command.kind) && !resigns)) && !inPlace;
            if (untimedValidation && videoSource) noticeTranscription('transcription.notice.untimedAction');
            if (command.kind === COMMAND.VALIDATE) inPlace = false;
            gestures.push(gesture);
        });
        return queue(gestures);
    }

    /** Whether the Action a new one follows has its action's Repère; true when there is none. */
    function previousTimed() {
        const actions = annotated?.actions ?? [];
        const entry = annotated?.entry;
        const prev = actions[(entry && !entry.replacing ? entry.at : actions.length) - 1];
        return !prev || prev.tick_ms != null;
    }

    // The Cursor's moves, onto an Action that already exists.
    /** @type {Set<string>} */
    const WALKS = new Set([COMMAND.CURSOR_BACK, COMMAND.CURSOR_FORWARD, COMMAND.CURSOR_TO]);

    /** @type {Set<string>} */
    const CUBE_KINDS = new Set([COMMAND.DOUBLE, COMMAND.TAKE, COMMAND.PASS, COMMAND.RESIGN, COMMAND.FORFEIT]);

    // The gestures that write a Repère on a new Action; the engine keeps the Repères of
    // a correction in place whatever the panel sends.
    /** @type {Set<string>} */
    const TIMED = new Set([COMMAND.DIE, COMMAND.ENTER_PLAY, COMMAND.VALIDATE, COMMAND.DANCE, COMMAND.DOUBLE, COMMAND.TAKE, COMMAND.PASS, COMMAND.RESIGN, COMMAND.FORFEIT]);

    /** @returns {number | null} the video's current instant, null without a source or a ready player */
    function videoNow() {
        if (!videoSource) return null;
        const ms = videoPane?.currentTimeMs?.();
        return typeof ms === 'number' && Number.isFinite(ms) ? ms : null;
    }

    // Kinds of Action that start with a roll, and so carry the roll's Repère.
    const ROLLING_KINDS = new Set(['checker', 'dance', 'unrecorded']);

    /**
     * `v` / `MAJ-V`: the current instant as the Repère of the action, or of the roll, of
     * the Action under the Cursor (GestureSetTimecode).
     *
     * @param {boolean} roll
     */
    function stampCursor(roll) {
        const now = videoNow();
        if (now === null) return;
        const ann = get(transcriptionStore)?.annotated;
        const info = ann?.actions?.[ann?.cursor ?? -1];
        if (!info) {
            noticeTranscription('transcription.notice.noAction');
            return;
        }
        if (roll && !ROLLING_KINDS.has(info.kind)) {
            noticeTranscription('transcription.notice.noRollToTime');
            return;
        }
        // The follower is set aside until the engine holds the new Repère.
        byHand(Promise.resolve(sendGesture(roll ? { Kind: 'set_timecode', RollTickMS: now, HasRollTick: true } : { Kind: 'set_timecode', TickMS: now, HasTick: true })));
        repereHold = null;
        noticeTranscription(roll ? 'transcription.notice.rollTimed' : 'transcription.notice.actionTimed', { time: fmtClock(now) });
    }

    // A decision held to be retimed: until it is stamped or let go, the playback does not take
    // the Cursor from it, however far the user searches the video.
    let repereHold = $state(/** @type {{ draft: any, cursor: number } | null} */ (null));
    let repereHeld = $derived(!!repereHold && !!videoSource && repereHold.draft === draftId && repereHold.cursor === annotated?.cursor);

    // The Cursor placed elsewhere, or another draft or video: the hold does not come back with it.
    $effect(() => {
        if (repereHold && !repereHeld) repereHold = null;
    });

    $effect(() => {
        if (!repereHeld) return;
        return closeOnEscape(() => (repereHold = null));
    });

    /** `c` and the pin beside the Repère: holds the decision under the Cursor, or lets it go. */
    function toggleRepereHold() {
        if (!videoSource) return;
        if (repereHeld) {
            repereHold = null;
            return;
        }
        const ann = get(transcriptionStore)?.annotated;
        const cursor = ann?.cursor ?? -1;
        if (!ann?.actions?.[cursor]) {
            noticeTranscription('transcription.notice.noAction');
            return;
        }
        repereHold = { draft: draftId, cursor };
    }

    // Moves of a Repère follow one another: each reads what the one before wrote.
    let repereTurn = Promise.resolve();

    /**
     * `,` / `.` and the arrows of the Repère: the decision under the Cursor, its roll and its
     * action together, moved by `delta`; the video shows the new instant.
     *
     * @param {number} delta milliseconds, negative for earlier
     */
    function shiftRepere(delta) {
        repereTurn = repereTurn.then(() => moveRepere(delta)).catch(() => {});
    }

    /** @param {number} delta */
    function moveRepere(delta) {
        if (!videoSource) return;
        const ann = get(transcriptionStore)?.annotated;
        const info = ann?.actions?.[ann?.cursor ?? -1];
        if (!info) {
            noticeTranscription('transcription.notice.noAction');
            return;
        }
        /** @type {any} */
        const gesture = { Kind: 'set_timecode' };
        if (typeof info.tick_ms === 'number') Object.assign(gesture, { TickMS: Math.max(0, info.tick_ms + delta), HasTick: true });
        if (typeof info.roll_tick_ms === 'number') Object.assign(gesture, { RollTickMS: Math.max(0, info.roll_tick_ms + delta), HasRollTick: true });
        if (!gesture.HasTick && !gesture.HasRollTick) {
            noticeTranscription('transcription.notice.noRepere');
            return;
        }
        const shown = gesture.HasRollTick ? gesture.RollTickMS : gesture.TickMS;
        videoPane?.seek?.(shown);
        noticeTranscription('transcription.notice.repereMoved', { time: fmtClockTenths(shown) });
        return sendGesture(gesture);
    }

    // The Cursor placed on a cell brings the video to that Action's roll, else its
    // action, a second early so the moment is seen coming; play or pause is kept.
    function seekToCursor() {
        if (!videoSource || !videoPane) return;
        const ann = get(transcriptionStore)?.annotated;
        const info = ann?.actions?.[ann?.cursor ?? -1];
        const at = info?.roll_tick_ms ?? info?.tick_ms;
        const stretch = reviewPlay ? reviewStretch(info, ann?.actions?.[(ann?.cursor ?? -1) + 1]) : null;
        reviewPlay = false;
        if (typeof at === 'number') videoPane.seek(at - 1000);
        // A review stop plays from just before the roll to the play set down, then waits.
        playUntil = stretch?.to ?? null;
        if (playUntil !== null) videoPane.play?.();
        // A player not ready has not started: no pause is owed.
        if (playUntil !== null && videoPane.isPlaying?.() === false) playUntil = null;
    }

    // The next placement on a review stop plays its stretch of video.
    let reviewPlay = false;
    /** @type {number | null} The instant the review's stretch pauses at. */
    let playUntil = null;
    // Far from the stretch, the user took the video elsewhere: the pause is no longer his.
    const PLAY_UNTIL_SLACK_MS = 60_000;

    /** @type {ReturnType<typeof createTypingPoint> | null} */
    let typingPoint = null;

    // `Fin` brings the video forward to where the typing was, else to the last Repère; never back.
    function seekToTyping() {
        const now = videoNow();
        const target = typingPoint?.at() ?? lastRepere(get(transcriptionStore)?.annotated?.actions);
        if (now !== null && target !== null && now < target) videoPane.seek(target);
    }

    /** The indicator « Coup N » clicked: what `Fin` does. */
    function goToEnd() {
        if (draft) inTurn(COMMAND.CURSOR_END, () => applyResult({ state: initialKeyState(), commands: [{ kind: COMMAND.CURSOR_END }] }));
        panelEl?.focus({ preventScroll: true });
    }
    $effect(() => {
        theatreEndStore.set(goToEnd);
        return () => theatreEndStore.set(null);
    });

    // Placements by hand under way: a move takes one engine round trip, then the
    // video is sought. Until it is, the clock still reads the stretch the Cursor left, and
    // the follower would take it back there mid-walk.
    let placing = 0;

    /**
     * Runs a placement by hand of the Cursor, the follower set aside until it is over.
     *
     * @param {Promise<unknown>} placement
     */
    function byHand(placement) {
        placing++;
        return placement.finally(() => placing--);
    }

    // The Cursor follows the playing video through the timed part, by a seek that writes
    // nothing; the move never seeks the video back (services/videoFollow.js).
    // The same clock keeps where the playback is for the next opening: when it stops, every
    // few seconds while it runs, and when the draft or its source changes.
    $effect(() => {
        if (!videoSource) return;
        const draftKey = draftId;
        const start = videoStart;
        const follower = createCursorFollower({ startMs: start });
        const point = (typingPoint = createTypingPoint());
        let moving = false;
        /** @type {number | null} */
        let seen = null;
        /** @type {number | null} */
        let saved = start;
        let savedAt = Date.now();
        const id = setInterval(() => {
            const now = videoNow();
            if (now !== null) {
                if (now !== saved && (now === seen || Date.now() - savedAt >= RESUME_SAVE_EVERY_MS)) {
                    saveVideoResume(draftKey, now);
                    saved = now;
                    savedAt = Date.now();
                }
                seen = now;
                mediaSec = now / 1000;
                if (playUntil !== null && (now >= playUntil || now < playUntil - PLAY_UNTIL_SLACK_MS)) {
                    if (now >= playUntil) videoPane?.pause?.();
                    playUntil = null;
                }
            }
            if (moving || placing > 0 || order().live()) return;
            point.see(now, get(transcriptionStore)?.annotated);
            const active = document.activeElement;
            const rollTyped = typedRoll(get(transcriptionStore)?.annotated, get(transcriptionKeyStore));
            const quiet = (active instanceof Element && active.matches('input, textarea, select, [contenteditable]')) || isTyping(get(transcriptionStore)?.annotated, get(transcriptionKeyStore));
            // A held decision reads as typing: the follower watches and does not move.
            const target = follower.step(now, get(transcriptionStore)?.annotated, quiet || repereHeld, rollTyped);
            if (target === null) return;
            moving = true;
            order()
                .settle(sendGesture({ Kind: 'seek_cursor', At: target, Shown: true }), () => {
                    if (get(transcriptionStore)?.annotated?.cursor !== target) follower.forget();
                    return settleCursor();
                })
                .finally(() => (moving = false));
        }, 250);
        return () => {
            clearInterval(id);
            if (seen !== null && seen !== saved) saveVideoResume(draftKey, seen);
        };
    });

    // The angle the draft's video is turned to, 0 to 270, kept for the draft on this machine.
    let videoRotation = $state(0);
    $effect(() => {
        const id = draftId;
        videoRotation = untrack(() => loadVideoRotation(id));
    });

    function rotateVideo() {
        videoRotation = nextRotation(videoRotation);
        saveVideoRotation(draftId, videoRotation);
    }

    // The theatre's bar turns the same video, with the same angle.
    $effect(() => {
        if (!videoSource) return;
        theatreRotateStore.set(rotateVideo);
        return () => theatreRotateStore.set(null);
    });

    /**
     * The video keys, live only while a source is attached and read by their position
     * for the arrows (event.code), whatever the layout: Space plays or pauses,
     * Shift+Left/Right step 5 s, Ctrl+Shift+Left/Right 1 s (Ctrl+Left/Right turn the
     * board); `v` / Shift+V, read by their label, time the Cursor; `[` / `]`, by the character
     * typed, slow down or speed up the playback. Space and the Ctrl chords are global everywhere else: they are
     * read before panelKeyGuard, and only here.
     *
     * @param {KeyboardEvent} event
     * @returns {boolean} whether the key was the video's
     */
    function videoKey(event) {
        if (!videoSource) return false;
        if (event.target instanceof Element && event.target.matches('input, textarea, select, [contenteditable]')) return false;
        // [ and ] before the Alt refusal: AltGr types them on AZERTY.
        const rateStep = rateKeyDirection(event);
        if (rateStep !== 0) {
            videoPane?.stepRate?.(rateStep);
            return true;
        }
        if (event.metaKey || event.altKey) return false;
        if (event.code === 'Space' && !event.ctrlKey && !event.shiftKey) {
            videoPane?.togglePlay?.();
            return true;
        }
        if ((event.code === 'ArrowLeft' || event.code === 'ArrowRight') && event.shiftKey) {
            const step = (event.code === 'ArrowLeft' ? -1 : 1) * (event.ctrlKey ? 1 : 5);
            const now = videoNow();
            if (now !== null) videoPane.seek(now + step * 1000);
            return true;
        }
        // A letter follows its label, as every letter shortcut does; only the arrows are read
        // by their place.
        if (event.key === 'o' && !event.ctrlKey && !event.shiftKey) {
            rotateVideo();
            return true;
        }
        if ((event.key === 'v' || event.key === 'V') && !event.ctrlKey) {
            stampCursor(event.key === 'V' || event.shiftKey);
            return true;
        }
        if (isBareLetter(event, 'c')) {
            toggleRepereHold();
            return true;
        }
        // Read by the character typed: `.` is shifted on AZERTY.
        if ((event.key === ',' || event.key === '.') && !event.ctrlKey) {
            shiftRepere(event.key === ',' ? -REPERE_STEP_MS : REPERE_STEP_MS);
            return true;
        }
        if (import.meta.env.DEV && $assistAvailableStore && (event.key === 'g' || event.key === 'G') && !event.ctrlKey) {
            jumpToMarker(event.key === 'G' || event.shiftKey ? -1 : 1);
            return true;
        }
        return false;
    }

    // What the vision core found along the video: the line under it, the jump between its
    // markers (play or pause kept), the verdicts it shows. Nothing here writes to the draft.
    const markers = $derived(timelineMarkers($visionEventsStore));
    const boardOutOfView = $derived(visionViewLost($visionEventsStore));
    let mediaSec = $state(0);
    const overlayDrift = $derived(recentOverlay($visionEventsStore, mediaSec) !== null);

    /** @param {1 | -1} direction */
    function jumpToMarker(direction) {
        const now = videoNow();
        if (now === null) return;
        const target = jumpTarget(markers, now / 1000, direction);
        if (target) videoPane?.seek?.(Math.round(target.mediaTime * 1000));
    }

    // The calibration in force feeds the vision core; one session per draft's video. A development
    // tool: its detector misses most rolls, so a release shows nothing of it and snaps no instant to it.
    /** @type {ReturnType<typeof createVisionSession> | null} */
    let visionSession = null;
    let calibrationName = $state('');
    function endVisionSession() {
        visionSession?.dispose();
        visionSession = null;
        resetVisionEvents();
    }
    /** The draft and video whose calibration was last learnt: the first one learnt is the one loaded. */
    let calibrationSeen = '';
    /** @param {any} next */
    function onCalibration(next) {
        if (!$assistAvailableStore) return;
        const where = JSON.stringify([draftId, videoSource]);
        // A calibration that replaces another on the same video is the user's: the assistant starts on it.
        const fresh = calibrationSeen === where && !!next?.corners && !!next?.player1 && JSON.stringify([next.corners, next.player1]) !== JSON.stringify([calibration?.corners, calibration?.player1]);
        calibrationSeen = where;
        calibration = next;
        if (fresh) launchAssist();
        calibrationName = next?.name ?? '';
        if (!import.meta.env.DEV) return;
        if (!next && !visionSession) return;
        if (!visionSession) {
            const video = videoPane?.videoElement?.();
            if (!video) return;
            try {
                visionSession = createVisionSession({ video, key: draftId, push: pushVisionEvent });
            } catch (_e) {
                return; // no Worker here: the panel works without the assistant
            }
        }
        visionSession.calibrate(next);
    }
    $effect(() => {
        void draftId;
        void videoSource;
        return endVisionSession;
    });

    // The assistant reads the play of the roll just typed on a video of its own (ADR-0126). What it
    // reads is bound to that roll: anything the user does on it, or a newer roll, ends the reading.
    let calibration = $state.raw(/** @type {any} */ (null));
    /** @type {ReturnType<typeof createMoveAssistant> | null} */
    let moveAssistant = null;
    let moveReading = $state.raw(/** @type {import('../services/moveAssistant.js').MoveReading | null} */ (null));
    // The instant the first die of the roll being typed was given, null without a video.
    let rollTick = /** @type {number | null} */ (null);
    // What is typed was begun on a play the video went back to: no gesture takes an instant
    // until the video is past the last Repère again.
    let rewound = false;
    // The last thing done was to undo: the Cursor is at the end, the video where it was reviewed.
    let undone = false;
    // The play the assistant last asked the engine to select, as its index in the engine's list,
    // null when the line is the engine's or the user's. What is written follows the entry alone.
    let pick = $state(/** @type {number | null} */ (null));
    // The setting makes the assistant available, the button on the bar turns it on.
    // At rest on a draft decoded to its end, the assistant is off there only.
    const assistResting = $derived(draftId != null && $transcriptionAssistRestStore === draftId);
    const assistSwitched = $derived($transcriptionAssistStore && !assistResting);
    const assistOn = $derived($assistAvailableStore && assistSwitched);
    const assisting = $derived(assistOn && !!videoSource);
    const assistCalibrated = $derived(!!calibration?.corners && !!calibration?.player1);

    function stopReading() {
        moveAssistant?.cancel();
        moveReading = null;
        pick = null;
    }

    $effect(() => {
        void draftId;
        void videoSource;
        void calibration;
        if (!assisting) return;
        return () => {
            stopReading();
            moveAssistant?.dispose();
            moveAssistant = null;
        };
    });

    // Unticked in the settings, nothing of the vision stays: its Worker goes with the session. Ticked
    // again, the calibration bar reports what it kept.
    $effect(() => {
        if ($assistAvailableStore) return;
        untrack(() => {
            calibration = null;
            calibrationName = '';
            endVisionSession();
        });
    });

    /**
     * Starts reading the play of the roll `pos` carries. A roll already in the document is the
     * user's to correct: nothing is read for it.
     *
     * @param {any} pos
     */
    function readMove(pos) {
        stopReading();
        // A play the assistant picked already is under the next validation.
        if (annotated?.entry?.assist) return;
        if (!assisting || !assistCalibrated || shown || mode !== MODE.ENTRY || ranked.length === 0) return;
        const roll = rollToRead(annotated, pos, rollTick, draftId);
        const src = videoPane?.videoElement?.()?.currentSrc;
        if (!roll || !src) return;
        moveAssistant ??= createMoveAssistant({ src, calibration, decide: ReadTranscribedPlay, onreading: (r) => (moveReading = r) });
        moveAssistant.start(roll);
    }

    // A roll typed before the assistant, its calibration or the video was there is read once they are.
    $effect(() => {
        if (!assisting || !assistCalibrated) return;
        void calibration;
        untrack(() => {
            const now = get(transcriptionKeyStore);
            if (now.phase === PHASE.ROLL && !now.awaitingCandidates && moveReading === null) readMove(rollPosition(now));
        });
    });

    // A play goes under the next validation only while it is sure and read up to the playback;
    // the user's own choice of a line, or a step on the board, is never replaced.
    $effect(() => {
        const reading = moveReading;
        // A resignation being typed holds the line aside: it would be written by its level.
        const held = keys.phase === PHASE.RESIGN ? keys.resume : keys;
        const untouched = held?.phase === PHASE.ROLL && !held.awaitingCandidates && !($quizPlayStore?.steps?.length ?? 0);
        if (!reading || !untouched) return;
        // An undo, a conflict or another draft moves the roll without a command of this panel.
        if (rollToRead(annotated, rollPosition(held), rollTick, draftId)?.key !== reading.key) {
            untrack(stopReading);
            return;
        }
        const row = pickToShow(reading, ranked, mediaSec * 1000);
        const gen = row < 0 ? null : ranked[row].gen;
        if (gen === pick) return;
        pick = gen;
        showLine(Math.max(row, 0));
        run([{ kind: COMMAND.SELECT, index: Math.max(row, 0), assist: gen === null ? '' : READ_STATE }]).then(() => {
            if (pick !== gen || (annotated?.entry?.assist != null) === (gen !== null)) return;
            // The engine did not take it: the line drawn goes back to the one it holds.
            stopReading();
            showLine(
                Math.max(
                    0,
                    ranked.findIndex((r) => r.move.move === annotated?.entry?.notation)
                )
            );
        });
    });

    // The video of the draft is read once, whole, when the assistant is on and the board calibrated: the
    // dice, then the board at rest before each roll. What it reads stays on this machine. Turning the
    // assistant off, another draft or another calibration stops it, and so does closing the draft. A draft
    // number is only worth something in its database.
    let readingKey = $derived(
        $assistAvailableStore && draftId != null && videoSource && assistCalibrated
            ? JSON.stringify([$databasePathStore, draftId, videoSource, calibration.corners, calibration.player1, videoBoundsKey])
            : null
    );
    /** The assistant was turned off since: turning it on again is a request, coming back to the tab is not. */
    let wasOff = false;
    /** Bumped to read the video again after a failure: what was read is kept, and only the rest is. */
    let videoTries = $state(0);
    $effect(() => {
        void videoTries;
        const key = readingKey;
        const id = draftId;
        if (!assistOn || assistPaused || id == null) {
            wasOff = true;
            untrack(() => haltReading(id));
            return;
        }
        if (key === null) return;
        const again = wasOff;
        wasOff = false;
        const held = untrack(() => get(transcriptionDecodingStore));
        if (held?.id === id && held.key === key) {
            // The trace is there. A decoding that had not finished goes on from its anchor by itself.
            if (again && (held.stopped || held.failed || held.decoded !== undefined)) untrack(() => ask(resumed(held)));
            // A provisional trace is only where the reading stood: the reading goes on, and its next trace takes over.
            if (!held.open) return;
        } else {
            if (held?.id === id && held.decoded === undefined) owe({ ...held, stopped: undefined });
            if (held) untrack(() => transcriptionDecodingStore.set(null));
        }
        // The reading belongs to the application: leaving the tab does not stop it.
        untrack(() =>
            startReading({
                id,
                key,
                passKey: `${id}|${videoSource}`,
                calibration,
                interval: videoBounds,
                src: () => videoPane?.videoElement?.()?.currentSrc,
                videoProblem: () => videoPane?.muxProblem?.() ?? null
            })
        );
    });

    // The video read, its trace is decoded from the user's last action, or from what was owed before it.
    // While it is read, each partial trace is decoded the same way, open at its end; the next one, and
    // the whole trace at last, take its Propositions over.
    /** A provisional decoding is under way; `openEnded` is bumped when it ends. */
    let openBusy = false;
    let openEnded = $state(0);
    $effect(() => {
        void openEnded;
        const read = $assistReadingStore;
        const trace = read?.trace ?? read?.partial?.trace;
        if (!read || !trace || read.key !== readingKey || read.id !== draftId || !assistOn || assistPaused) return;
        untrack(() => {
            const held = get(transcriptionDecodingStore);
            const same = held?.id === read.id && held.key === read.key;
            if (same && (!held.open || held.trace === trace)) return;
            if (same && held.stopped) {
                // Stopped by the user, it does not start again by itself: the whole trace waits for the next request.
                if (read.trace) transcriptionDecodingStore.set({ ...held, trace, open: undefined });
                return;
            }
            // A provisional trace that failed costs itself only: the whole one is decoded as if it had not been.
            if (same && held.failed && !read.trace) return;
            // Each provisional trace is decoded from the anchor: one under way ends before the next takes over,
            // or none would ever reach the end of what is read.
            if (same && !read.trace && openBusy) return;
            const { actions } = decodedDraft();
            const at = afterUserActions(actions);
            const owed = owedTo(read.id);
            // What a partial trace proposed is taken over from where it started: the whole trace is decoded from
            // the anchor it would have had alone, so a later one would keep provisional Propositions as history.
            const before = same ? held : owed;
            const request = requestFrom({ id: read.id, key: read.key, trace, at, open: !read.trace }, before ? Math.min(at, anchorSlot(before, actions)) : at, actions);
            if (same) request.takesOver = true;
            ask(request);
        });
    });

    /** Stops the reading; in pause, or at its end, the bar keeps saying where the assistant stands. @param {number | null} id */
    function haltReading(id) {
        stopVideoReading();
        transcriptionAssistProgressStore.update((p) => (p && p.id === id && (p.stage === 'done' || get(transcriptionAssistPauseStore) === id) ? p : null));
    }

    /** Where the assistant stands on this draft: another draft's work is not this one's. */
    let assistProgress = $derived($transcriptionAssistProgressStore && ($transcriptionAssistProgressStore.id ?? draftId) === draftId ? $transcriptionAssistProgressStore : null);

    /** The draft's work is suspended: what is read is kept, and the passes go on from it. */
    const assistPaused = $derived(draftId != null && $transcriptionAssistPauseStore === draftId);

    function launchAssist() {
        transcriptionAssistPauseStore.set(null);
        transcriptionAssistRestStore.set(null);
        setAssistOn(true);
    }

    function pauseAssist() {
        if (draftId != null) transcriptionAssistPauseStore.set(draftId);
    }

    /** Stopped, the assistant keeps what it wrote; turned on again it goes on from there. */
    function stopAssist() {
        transcriptionAssistPauseStore.set(null);
        transcriptionAssistProgressStore.set(null);
        transcriptionAssistRestStore.set(null);
        setAssistOn(false);
    }

    /**
     * The video decoded to its end: the assistant is done and turns itself off on this draft only. A
     * correction afterwards wakes it for the rest.
     *
     * @param {number} id @param {string | undefined} key
     */
    function finishAssist(id, key) {
        transcriptionAssistProgressStore.set({ stage: 'done', id, key });
        transcriptionAssistPauseStore.set(null);
        transcriptionAssistRestStore.set(id);
    }

    /** What a correction or an unfinished decoding leaves to decode once the video is read. @param {import('../services/assistDecoding.js').DecodingRequest} owed */
    function owe(owed) {
        transcriptionSuiteStore.update((suite) => ({ ...suite, owed }));
    }

    /** @param {number} id */
    function owedTo(id) {
        const { owed } = get(transcriptionSuiteStore);
        return owed?.id === id ? owed : null;
    }

    /** @param {import('../services/assistDecoding.js').DecodingRequest} request a new one: what was decoded after its anchor is over */
    function ask(request) {
        // Taking over a provisional decoding, what it proposed stays shown until a batch replaces it.
        transcriptionSuiteStore.update((suite) => (request.takesOver ? { ...suite, owed: null } : { stale: true, lots: 0, owed: null }));
        transcriptionDecodingStore.set(request);
    }

    /** Turned on again: from what was left to decode, or the user's last action once it was all decoded. @param {any} held */
    function resumed(held) {
        const { actions } = decodedDraft();
        return requestFrom(held, held.decoded === undefined ? anchorSlot(held, actions) : afterUserActions(actions), actions);
    }

    /**
     * What a gesture does to the decoding: a correction or an insertion before the Propositions decodes the
     * rest again from it, deleting, taking a Proposition back or undoing a batch stops everything until a new request,
     * confirming one changes nothing. Turned off, the assistant still learns where it will start again.
     *
     * @param {number} id
     * @param {string} kind '' when another writer changed the draft
     * @param {string | undefined} moved
     * @param {any[]} before
     */
    function followGesture(id, kind, moved, before) {
        const held = get(transcriptionDecodingStore);
        const request = held?.id === id ? held : null;
        const { actions } = decodedDraft();
        // Without the assistant a gesture has nothing to follow, and the documents are not compared.
        if (!$assistAvailableStore && !request && !actions.some(isWhollyProposed)) return;
        const change = changeOf(kind, moved, before, actions);
        if (request) {
            const { stale, lots } = get(transcriptionSuiteStore);
            const next = follow({ request, stale, lots }, change, actions);
            const { reached } = get(transcriptionSuiteStore);
            transcriptionSuiteStore.set({ stale: next.stale, lots: next.lots, owed: null, ...(next.request === request ? { reached } : {}) });
            if (next.request !== request) transcriptionDecodingStore.set(next.request);
            // Done, the assistant rests: a correction wakes it for the rest of the video, unless paused.
            if (next.request !== request && !next.request.stopped && !assistOn && !assistPaused && assistProgress?.stage === 'done') {
                wasOff = false;
                transcriptionAssistRestStore.set(null);
            }
        } else if (change.kind === 'edit' && actions.slice(change.at).some(isWhollyProposed)) {
            // The video is not read yet: the Propositions there from before are to be decoded again.
            const owed = owedTo(id);
            const at = owed ? Math.min(anchorSlot(owed, actions), change.at) : change.at;
            owe(requestFrom({ id, trace: null, at }, at, actions));
        }
    }

    // At rest, the draft is decoded to its end with the prior of then: the other one wakes it too.
    $effect(() => {
        const request = $transcriptionDecodingStore;
        const noPrior = !$transcriptionPriorStore;
        if (!assistResting || assistPaused || !request || request.stopped || request.id !== draftId || request.decoded === undefined || request.decoded === noPrior) return;
        wasOff = false;
        transcriptionAssistRestStore.set(null);
    });

    // What there is to decode of the video is proposed from its anchor on; the engine's prior turned
    // on or off does it over from there, the decoding under way stopped.
    let staleFrom = $derived.by(() => {
        const request = $transcriptionDecodingStore;
        if (!$transcriptionSuiteStore.stale || !request || request.id !== draftId) return null;
        return anchorSlot(request, annotated?.document?.actions ?? []);
    });
    // Past the first batch, a Proposition no batch has reached yet is still the old one: drawn aside
    // as well, until one replaces it or the decoding is asked again.
    let staleOf = $derived.by(() => {
        const request = $transcriptionDecodingStore;
        const { reached } = $transcriptionSuiteStore;
        if (reached == null || !request || request.id !== draftId || request.decoded !== undefined || request.takesOver) return null;
        const actions = annotated?.document?.actions ?? [];
        const from = anchorSlot(request, actions);
        return (/** @type {number} */ i) => i >= from && isWhollyProposed(actions[i]) && (repereOf(actions[i]) ?? -Infinity) > reached;
    });
    $effect(() => {
        const request = $transcriptionDecodingStore;
        const noPrior = !$transcriptionPriorStore;
        if (!assistOn || assistPaused || !request || request.stopped || request.id !== draftId || request.decoded === noPrior) return;
        const key = request.key;
        return decodeDraft(request, {
            noPrior,
            draft: () => pending.then(decodedDraft),
            record: recordBatch,
            onphase: (phase) => {
                if (phase !== 'done') transcriptionSuiteStore.update((suite) => (phase === 'landing' ? { ...suite, stale: false } : request.takesOver ? suite : { ...suite, stale: true, lots: 0 }));
                if (request.open) {
                    // While the video is read, the bar says where the reading is.
                    openBusy = phase !== 'done';
                    if (phase === 'done') openEnded++;
                } else if (phase !== 'done') transcriptionAssistProgressStore.update((p) => ({ stage: 'decoding', phase, id: request.id, key, atMs: p?.stage === 'decoding' ? p.atMs : undefined }));
                else if (request.decoded !== undefined && !request.failed) finishAssist(request.id, key);
                else transcriptionAssistProgressStore.update((p) => (p?.stage === 'decoding' && !p.problem && untrack(() => get(transcriptionAssistPauseStore)) !== request.id ? null : p));
            },
            onreach: (atMs) => {
                transcriptionSuiteStore.update((suite) => ({ ...suite, reached: atMs }));
                transcriptionAssistProgressStore.update((p) => (p?.stage === 'decoding' ? { ...p, atMs } : p));
            },
            onerror: (reason) => {
                // A provisional trace that cannot be decoded is passed over: the whole one is still to come.
                if (request.open) return;
                // A roll nobody put a Repère on: the decoder cannot tell which one it is, and says it to the user.
                const noMark = String(/** @type {any} */ (reason)?.message ?? reason).includes(NO_REPERE);
                transcriptionAssistProgressStore.set({ stage: 'decoding', problem: noMark ? 'noRepere' : 'failed', id: request.id, key });
                if (!noMark) noticeTranscription('transcription.assist.decodingFailed');
            }
        });
    });

    /** The line drawn as selected, aside too while a resignation is typed. @param {number} selected */
    function showLine(selected) {
        const now = get(transcriptionKeyStore);
        transcriptionKeyStore.set(now.phase === PHASE.RESIGN && now.resume ? { ...now, resume: { ...now.resume, selected } } : { ...now, selected });
    }

    function readVideoHeight() {
        try {
            const v = Number(localStorage.getItem(VIDEO_HEIGHT_KEY));
            if (Number.isFinite(v) && v >= VIDEO_HEIGHT_MIN && v <= VIDEO_HEIGHT_MAX) return v;
        } catch (_e) {
            /* storage unavailable: the default height */
        }
        return 240;
    }

    /** @param {PointerEvent} event */
    function startVideoResize(event) {
        event.preventDefault();
        const startY = event.clientY;
        const startHeight = videoHeight;
        /** @param {PointerEvent} e */
        const move = (e) => {
            videoHeight = Math.min(VIDEO_HEIGHT_MAX, Math.max(VIDEO_HEIGHT_MIN, Math.round(startHeight + toCssPx(e.clientY - startY))));
        };
        const up = () => {
            window.removeEventListener('pointermove', move);
            window.removeEventListener('pointerup', up);
            try {
                localStorage.setItem(VIDEO_HEIGHT_KEY, String(videoHeight));
            } catch (_e) {
                /* storage unavailable: the height lasts the session */
            }
        };
        window.addEventListener('pointermove', move);
        window.addEventListener('pointerup', up);
    }

    /** @param {HTMLElement} button */
    function below(button) {
        const r = button.getBoundingClientRect();
        return { x: r.left, y: r.bottom + 2 };
    }

    /** @param {MouseEvent} event */
    function toggleVideoMenu(event) {
        youtubeOpen = false;
        videoMenu = videoMenu ? null : below(/** @type {HTMLElement} */ (event.currentTarget));
    }

    /** @param {MouseEvent} event */
    function toggleMoreMenu(event) {
        moreMenu = moreMenu ? null : below(/** @type {HTMLElement} */ (event.currentTarget));
    }

    function closeVideoMenu() {
        videoMenu = null;
        youtubeOpen = false;
    }

    // The bar's button says which video is attached: a file by its name, a link by its site.
    let videoLabel = $derived.by(() => {
        const src = videoSource;
        if (!src) return '';
        if (/(^|[/.])(youtube\.com|youtu\.be)(\/|$)/i.test(src)) return 'YouTube';
        if (/^https?:\/\//i.test(src)) {
            try {
                return new URL(src).hostname;
            } catch (_e) {
                return src;
            }
        }
        return src.split(/[\\/]/).pop() || src;
    });

    // With no bound set the match covers the whole media: 0:00, and its length once known.
    /** @param {number | null} ms */
    const boundLabel = (ms) => (ms == null ? '' : ` (${formatVideoTime(ms)})`);
    let videoMenuItems = $derived([
        { label: $t('transcription.videoFile'), onClick: pickVideoFile },
        { label: $t('transcription.videoYouTube'), onClick: () => toggleYouTubeField('source'), keepOpen: true },
        // A local file may have its copy on the internet, played where the file is not.
        ...(videoStored && !/^https?:\/\//i.test(videoStored) ? [{ label: $t('transcription.videoLink'), onClick: () => toggleYouTubeField('link'), keepOpen: true }] : []),
        ...(videoSource
            ? [
                  { label: $t('transcription.videoStartHere') + boundLabel(videoBounds.startMs ?? 0), separatorBefore: true, onClick: () => boundHere('start') },
                  { label: $t('transcription.videoEndHere') + boundLabel(videoBounds.endMs ?? videoDurationMs), onClick: () => boundHere('end') },
                  ...(videoBounds.startMs != null || videoBounds.endMs != null
                      ? [{ label: $t('transcription.videoBoundsClear'), onClick: () => sendVideo({ VideoStartMS: null, VideoEndMS: null }) }]
                      : []),
                  { label: $t('transcription.videoRemove'), separatorBefore: true, onClick: () => attachVideo('') }
              ]
            : [])
    ]);

    // The theatre opens over a draft with its video, on this tab; losing any of the three ends it.
    $effect(() => {
        theatreAvailableStore.set($activeTabStore === 'transcription' && !!draft && !!videoSource);
    });

    // In the theatre the panel is hidden, its keys are not: the focus comes back to it.
    $effect(() => {
        if ($theatreStore && !untrack(ownsFocus)) panelEl?.focus({ preventScroll: true });
    });

    let moreMenuItems = $derived([
        { label: $t('transcription.matModal'), onClick: () => (matOpen = true) },
        { label: $t('transcription.exportMat'), onClick: handleExport, disabled: busy },
        ...(import.meta.env.DEV && assistOn ? [{ label: $t('transcription.assist.inject'), onClick: injectProposals, disabled: busy }] : [])
    ]);

    /**
     * States the draft's whole video, the parts not named kept as they are.
     * @param {{ VideoSource?: string, VideoURL?: string, VideoStartMS?: number | null, VideoEndMS?: number | null }} patch
     */
    function sendVideo(patch) {
        closeVideoMenu();
        sendGesture({ Kind: 'set_video', VideoSource: videoStored, VideoURL: videoLink, VideoStartMS: videoBounds.startMs, VideoEndMS: videoBounds.endMs, ...patch });
        panelEl?.focus({ preventScroll: true });
    }

    /**
     * Another video chosen: the link and the bounds of the previous one do not describe it. A
     * relocated file is the same video and keeps them (relocateVideo).
     * @param {string} source a local path or an http(s) URL; '' detaches the whole video
     */
    function attachVideo(source) {
        sendVideo(source && source === videoStored ? { VideoSource: source } : { VideoSource: source, VideoURL: '', VideoStartMS: null, VideoEndMS: null });
    }

    /** @param {string} path where the missing file of the same video now is */
    function relocateVideo(path) {
        sendVideo({ VideoSource: path });
    }

    /**
     * The match begins or ends at the video's current instant; a bound it passes is dropped.
     * @param {'start' | 'end'} which
     */
    function boundHere(which) {
        const at = videoPane?.currentTimeMs?.();
        if (at == null) return closeVideoMenu();
        const { startMs, endMs } = videoBounds;
        if (which === 'start') sendVideo({ VideoStartMS: at, VideoEndMS: endMs != null && endMs <= at ? null : endMs });
        else sendVideo({ VideoEndMS: at, VideoStartMS: startMs != null && startMs >= at ? null : startMs });
    }

    async function pickVideoFile() {
        closeVideoMenu();
        try {
            const path = await PickTranscriptionVideo();
            if (path) attachVideo(path);
        } catch (err) {
            logger.error('Choosing the video failed:', err);
            error = String(err);
        }
    }

    // Opened over an attached YouTube video, the field shows its address selected: a paste
    // replaces it. Over a file it opens empty; for the fallback link, on the link.
    /** @param {'source' | 'link'} mode */
    async function toggleYouTubeField(mode) {
        youtubeOpen = !(youtubeOpen && youtubeMode === mode);
        youtubeMode = mode;
        if (!youtubeOpen) return;
        let url;
        try {
            url = mode === 'link' ? videoLink : videoStored ? (await YouTubeWatchURL(videoStored)) || '' : '';
        } catch (_e) {
            url = '';
        }
        if (!youtubeOpen) return;
        youtubeField = url;
        await tick();
        youtubeInput?.focus({ preventScroll: true });
        if (url) youtubeInput?.select();
    }

    function submitYouTube() {
        const url = youtubeField.trim();
        youtubeField = '';
        // An emptied link field detaches the link alone.
        if (youtubeMode === 'link') return sendVideo({ VideoURL: url });
        if (url) attachVideo(url);
    }

    let conflictEpoch = 0;

    /**
     * The Action whose roll was typed over and not written yet, null without one: typed as it was, nothing
     * in the draft says so.
     *
     * @type {number | null}
     */
    let retyped = null;

    /**
     * One round trip, the panel redrawn with its answer; false when the gesture was not recorded.
     *
     * @param {number} id @param {any} gesture @param {() => boolean} stillOurs
     */
    async function applyGesture(id, gesture, stillOurs) {
        const before = decodedDraft().actions;
        const next = await ApplyTranscriptionGesture(id, gesture);
        if (!stillOurs()) return false;
        // Before the store: a batch waiting on it looks at both.
        retyped = retypedAfter(retyped, gesture, next?.annotated?.entry, !!next?.conflict);
        if (gesture.Kind === 'cube_value' && !next?.conflict) valueEnd = next?.annotated?.cursor ?? null;
        setTranscription(next);
        followGesture(id, next?.conflict ? '' : gesture.Kind, next?.moved, before);
        if (!next?.conflict) return true;
        // Another writer changed the draft: the gesture was not recorded and the
        // draft is redrawn as it now stands.
        conflictEpoch++;
        error = $t('transcription.conflict');
        order().settle(Promise.resolve(), settleCursor);
        return false;
    }

    /** The draft a decoding goes on. */
    function decodedDraft() {
        const now = get(transcriptionStore);
        return { revision: now?.revision ?? 0, actions: now?.annotated?.document?.actions ?? [] };
    }

    /**
     * Whether what is being typed corrects a Proposition a batch at `at` would take away: half a roll has
     * nowhere to go then, and a line looked at would be written as the user's.
     *
     * @param {number} at
     */
    function correctsAfter(at) {
        const ann = get(transcriptionStore)?.annotated;
        const e = ann?.entry;
        return !!e?.replacing && e.at >= at && isWhollyProposed(ann.document?.actions?.[e.at]) && (retyped === e.at || isTyping(ann, get(transcriptionKeyStore)));
    }

    /** Waits for the correction under way to be written or left. @param {() => boolean} busyTyping */
    function typingOver(busyTyping) {
        return new Promise((/** @type {(v?: any) => void} */ resolve) => {
            /** @type {(() => void)[]} */
            const offs = [];
            const look = () => {
                if (busyTyping()) return;
                offs.forEach((off) => off());
                resolve();
            };
            offs.push(transcriptionStore.subscribe(look), transcriptionKeyStore.subscribe(look));
            look();
        });
    }

    /**
     * A batch of the decoding, by the queue of the keystrokes: recorded only on the revision it was
     * decoded for, and while it is `wanted`, null otherwise. An exit under way may end on « Annuler »: the
     * batch waits for it, as for a correction being typed where it lands.
     *
     * @param {any} gesture @param {number} revision @param {() => boolean} wanted
     */
    async function recordBatch(gesture, revision, wanted) {
        const id = draft?.id;
        const stillOurs = sameDraft();
        const held = () => stillOurs() && wanted() && correctsAfter(gesture.At);
        for (;;) {
            let left;
            do await (left = exit);
            while (left !== exit);
            await typingOver(held);
            /** @type {{ typing?: boolean, draft?: ReturnType<typeof decodedDraft> | null }} */
            let answer = {};
            const run = pending.then(async () => {
                if (id == null || !stillOurs() || !wanted() || decodedDraft().revision !== revision) return;
                // A key sent before the batch opened a correction.
                if (held()) return void (answer = { typing: true });
                const shownCell = cellUnderCursor();
                if (!(await applyGesture(id, gesture, stillOurs))) return;
                answer = { draft: decodedDraft() };
                // The Cursor's Action went away with the ones replaced: the keyboard is on the one it is now.
                if (shownCell !== cellUnderCursor()) order().settle(Promise.resolve(), settleCursor);
            });
            pending = run.then(
                () => {},
                () => {}
            );
            await run;
            if (!answer.typing) return answer.draft ?? null;
        }
    }

    /** What the Cursor is on, '' at the end of the document or on a roll of its own. */
    function cellUnderCursor() {
        const ann = get(transcriptionStore)?.annotated;
        return ann?.entry?.replacing ? bareAction(ann.document?.actions?.[ann.entry.at]) : '';
    }

    /** @param {any[]} gestures sent in order, one round trip each; a function is asked for its own, if any, when its turn comes */
    function queue(gestures) {
        if (!gestures.length) return pending;
        const id = draft?.id;
        if (id == null) return pending;
        // Terminer, exporter et abandonner attendent la file puis agissent : un
        // geste envoyé ensuite arriverait sur un brouillon déjà libéré.
        if (leaving) return pending;
        const stillOurs = sameDraft();
        // Keystrokes queued before a conflict was answered were typed on the version that
        // lost: they are dropped, and the message stays until the user's next gesture.
        const epoch = conflictEpoch;
        inFlight++;
        pending = pending
            .then(async () => {
                if (epoch !== conflictEpoch) return;
                for (const wanted of gestures) {
                    // Le brouillon a changé (un autre ouvert, la base changée) :
                    // ni la suite des gestes ni la réponse ne sont les siennes.
                    if (!stillOurs()) return;
                    const gesture = typeof wanted === 'function' ? wanted() : wanted;
                    if (gesture && !(await applyGesture(id, gesture, stillOurs))) return;
                }
                error = '';
            })
            .catch((err) => {
                logger.error('A transcription gesture failed:', err);
                const cubeRefused = gestures.some((g) => typeof g !== 'function' && g?.Kind === 'cube_value');
                error = cubeRefused ? $t('transcription.cubeValueRefused') : String(err);
                // The die refused is already on the keyboard: it goes back to the engine's roll.
                if (stillOurs() && gestures.some((g) => g.Kind === 'enter_die')) order().settle(Promise.resolve(), settleCursor);
            })
            .finally(() => {
                inFlight--;
            });
        return pending;
    }

    /**
     * Geste des métadonnées, par la même file que les touches pour ne pas doubler un jet en vol.
     *
     * @param {any} gesture
     */
    function sendGesture(gesture) {
        return gesture ? queue([gesture]) : pending;
    }

    // Candidates: TranscriptionCandidates, every play at the transcription depth
    // (0-ply unless configured), never the display or analysis depth. Never
    // StartEvaluationAtRest: too slow between two keystrokes.

    let candidateGeneration = 0;

    /** Starts a reading of the plays; tells later whether it is still the last one, of this draft. */
    function newestReading() {
        const generation = ++candidateGeneration;
        const stillOurs = sameDraft();
        return () => generation === candidateGeneration && stillOurs();
    }

    /** What was typed now makes the answers under way pointless: they no longer touch the keyboard. */
    function supersede() {
        candidateGeneration++;
        order().supersede();
    }

    /**
     * The Position the roll being entered is played from, dice and side set:
     * `annotated.entry` (transcript.EntryInfo) for a correction or insertion,
     * never `next.position`, which is the end of the document.
     */
    function entryPosition() {
        const ann = get(transcriptionStore)?.annotated;
        if (!ann) return null;
        const entry = ann.entry;
        const at = entry?.at ?? ann.cursor ?? 0;
        const base = positionAt(ann, at);
        const side = entry ? entry.side : ann.next?.side;
        if (!base) return null;
        return { ...structuredClone(base), id: 0, dice: [0, 0], player_on_roll: side, decision_type: 0 };
    }

    /**
     * La Position d'où part l'Action de rang `at`, et celle que le match a
     * atteinte en bout de document.
     *
     * `has_position` faux (ouverture, abandon) ne veut pas dire « rien à
     * montrer » : le Replay remplit `before` pour toutes (transcript/replay.go).
     *
     * @param {any} ann
     * @param {number} at
     */
    function positionAt(ann, at) {
        const actions = ann?.actions ?? [];
        const info = at >= 0 && at < actions.length ? actions[at] : null;
        return info?.before ?? ann?.next?.position ?? null;
    }

    function rollPosition(state = get(transcriptionKeyStore)) {
        const pos = entryPosition();
        if (!pos || !state.dice[0] || !state.dice[1]) return null;
        return { ...pos, dice: [state.dice[0], state.dice[1]] };
    }

    /**
     * The plays of the roll the session is on, best first, each with its index
     * in the engine's `Candidates` (what `select_candidate` names). The ranking
     * is the library's (TranscriptionCandidates: every play, 0-ply, no pruning),
     * the one the daemon's `transcriptions.candidates` serves.
     *
     * @returns {Promise<{list: Candidate[], unranked: boolean}>}
     */
    async function computeCandidates() {
        let ply = 0;
        try {
            ply = await GetGammonNetTranscriptionPly();
        } catch (err) {
            logger.error('The transcription depth is unreadable, ranking at 0-ply:', err);
        }
        const answer = await TranscriptionCandidates(/** @type {number} */ (draftId), ply);
        const list = (answer?.candidates ?? []).map((/** @type {any} */ c) => ({
            move: c.analysis ?? { index: c.index, move: c.notation },
            gen: c.index,
            steps: c.steps ?? [],
            after: c.after
        }));
        return { list, unranked: answer?.unranked === true };
    }

    /**
     * computeCandidates, asked again when a gesture ended the ranking and this reading is still
     * the one awaited: not every gesture types another roll.
     *
     * @param {() => boolean} current
     */
    async function askCandidates(current) {
        for (;;) {
            try {
                return await computeCandidates();
            } catch (err) {
                if (!/search canceled/.test(String(err))) throw err;
                await pending;
                await tick();
                if (!current()) throw err;
            }
        }
    }

    /**
     * Answers the awaited roll: no legal play is a dance, else the first is
     * preselected. A stale answer is dropped, never applied to a newer roll.
     *
     * @param {string | null} [held] the play the engine already holds for this roll, which is kept
     */
    async function settleCandidates(held = null) {
        if (!get(transcriptionKeyStore).awaitingCandidates) return;
        const pos = rollPosition();
        if (!pos) return;

        const current = newestReading();
        let answer;
        try {
            answer = await askCandidates(current);
        } catch (err) {
            if (!current()) return;
            logger.error('The legal plays of a transcription roll failed:', err);
            error = String(err);
            return;
        }
        if (!current()) return;

        ranked = answer.list;
        unranked = answer.unranked;
        danced = answer.list.length === 0;

        const next = applyCandidates(get(transcriptionKeyStore), answer.list.length);
        if (held !== null && answer.list.length > 0) {
            transcriptionKeyStore.set({ ...next.state, selected: answer.list.findIndex((row) => row.move.move === held) });
            readMove(pos);
            return;
        }
        transcriptionKeyStore.set(next.state);
        const sent = run(next.commands);
        readMove(pos);
        await sent;
        // A dance written over a decision leads to the next one, loaded like any validation does.
        if (danced && get(transcriptionStore)?.annotated?.entry?.replacing === true) await settleCursor();
    }

    /**
     * After a batch: a validation that corrected a decision in place leaves the Cursor on the
     * next one already written, which is re-armed as a walk would; otherwise the roll typed
     * waits for its list.
     *
     * @param {PanelCommand[]} commands
     * @param {number | null} [from] the review stop Enter validated, to go on from once through
     */
    function settleAfter(commands, from = null) {
        const settled = settleCursorAfter(commands);
        if (from === null || !commands.some((c) => c.kind === COMMAND.VALIDATE)) return settled;
        return settled.then(() => queueMicrotask(() => advanceReview(from)));
    }

    /** @param {PanelCommand[]} commands */
    function settleCursorAfter(commands) {
        const correctedInPlace = commands.some((c) => c.kind === COMMAND.VALIDATE) && get(transcriptionStore)?.annotated?.entry?.replacing === true;
        const rollsNext = commands.some((c) => c.kind === COMMAND.DIE);
        return correctedInPlace && !rollsNext ? settleCursor() : settleCandidates();
    }

    // The engine moves the Cursor; the panel re-asks the candidates, an
    // Evaluation never stored (ADR-0045 rule 8).

    /**
     * Re-arms the panel on the Cursor's Action, recorded play selected; any
     * non-checker-play cell leaves the keyboard machine at rest.
     */
    async function settleCursor() {
        const ann = get(transcriptionStore)?.annotated;
        if (!ann) return;
        const current = newestReading();
        const info = (ann.actions ?? [])[ann.cursor ?? 0];
        ranked = [];
        unranked = false;
        danced = false;
        hoveredMove = null;

        if (await resumeRoll(ann.entry, info)) return;

        // Une insertion ne charge pas le voisin qu'elle repousse ; `entry.replacing` tranche.
        const inserting = ann.entry != null && ann.entry.replacing === false;
        // `unrecorded` : jet connu, coup à renseigner — candidats listés, aucun présélectionné.
        const playable = info?.kind === 'checker' || info?.kind === 'dance' || info?.kind === 'unrecorded';
        // A roll erased and not typed again has no plays to list: an undo may give that back.
        const erased = ann.entry != null && !(ann.entry.dice?.[0] > 0);
        if (inserting || erased || !info?.before || !playable) {
            resetTranscriptionKeys();
            return;
        }

        let answer;
        try {
            answer = await askCandidates(current);
        } catch (err) {
            if (!current()) return;
            logger.error('The legal plays of the Action under the cursor failed:', err);
            error = String(err);
            return;
        }
        if (!current()) return;

        ranked = answer.list;
        unranked = answer.unranked;
        danced = answer.list.length === 0;

        // Recorded play found by notation or, failing it, by the board it leaves: "14/12 12/6" is the
        // candidate "14/6". One no legal play matches — illegal, or made so by a
        // correction upstream — selects no line: the board draws what was written, never a
        // candidate standing in for it.
        // A line picked but not validated yet is the engine's entry, which an undo may give back.
        const entry = ann.entry?.selected ? ann.entry.notation : '';
        const written = info.kind === 'checker' && info.after ? JSON.stringify(info.after) : null;
        // The entry a walk loads holds the Action's own steps, hence its notation: its board is the Action's.
        const asWritten = !entry || entry === info.notation;
        const played = ranked.findIndex((row) => row.move.move === (entry || info.notation) || (asWritten && written !== null && row.after != null && JSON.stringify(row.after) === written));
        transcriptionKeyStore.set({
            ...initialKeyState(),
            phase: PHASE.ROLL,
            dice: [info.before.dice?.[0] ?? 0, info.before.dice?.[1] ?? 0],
            candidateCount: ranked.length,
            selected: played
        });
    }

    /**
     * Puts the keyboard where the engine's entry is, when it holds a roll under way rather than the
     * Action written: after an undo, or on a draft reopened. False when there is none.
     *
     * @param {any} entry
     * @param {any} info the Action under the Cursor
     */
    async function resumeRoll(entry, info) {
        const [d1, d2] = entry?.dice ?? [0, 0];
        const written = entry?.replacing ? (info?.before?.dice ?? [0, 0]) : [0, 0];
        if (!(d1 > 0) || (d1 === written[0] && d2 === written[1]) || (d1 === written[1] && d2 === written[0])) return false;
        rollTick = entry.roll_tick_ms ?? null;
        if (!(d2 > 0)) {
            transcriptionKeyStore.set({ ...initialKeyState(), phase: PHASE.DIE1, dice: [d1, 0] });
            return true;
        }
        transcriptionKeyStore.set({ ...initialKeyState(), phase: PHASE.ROLL, dice: [d1, d2], awaitingCandidates: true });
        await settleCandidates(entry.selected ? (entry.notation ?? '') : null);
        giveStepsBack();
        return true;
    }

    /**
     * A click on a cell of the Transcript: the Cursor walks to that Action.
     *
     * @param {number} index
     */
    function selectAction(index, hole = false) {
        const ann = get(transcriptionStore)?.annotated;
        if (!ann) return;
        const to = cursorStop(ann, index, hole);
        // Le second clic d'un double-clic (ADR-0052) arrive souvent avant le
        // retour du premier : ne pas refaire le chemin deux fois.
        // A click on the Action whose dice Escape erased gives them back: the engine reloads it.
        const reload = ann.entry?.replacing === true && !(ann.entry.dice?.[0] > 0);
        if ((to === currentStop(ann) && !ann.shown && !reload) || to === walkingTo) return;
        walkingTo = to;
        inTurn(COMMAND.CURSOR_TO, () => {
            supersede();
            const now = get(transcriptionStore)?.annotated;
            const commands = cursorCommands(now, index, hole);
            byHand(
                order()
                    .settle(run(commands.length || !reload ? commands : [{ kind: COMMAND.CURSOR_TO, index, hole }]), settleCursor)
                    .then(seekToCursor)
            ).finally(() => {
                if (walkingTo === to) walkingTo = null;
            });
        });
        panelEl?.focus({ preventScroll: true });
    }

    /**
     * A click on the hole of a double turn: the Cursor walks onto it, where the
     * missing turn is typed (ADR-0054).
     *
     * @param {number} index - the Action the hole stands before
     */
    function selectHole(index) {
        selectAction(index, true);
    }

    /** @type {number | null} L'arrêt ([cursorStop]) vers lequel le Cursor est en chemin. */
    let walkingTo = null;

    // Triangle des jets : le clic passe par la même machine que les touches
    // (`enterDicePair` = deux frappes), puis le focus revient au panneau.

    /** @param {{state: KeyState, commands: PanelCommand[]}} next */
    function applyMouseDice(next) {
        ranked = [];
        unranked = false;
        danced = false;
        transcriptionKeyStore.set(next.state);
        const sent = run(next.commands);
        if (next.state.awaitingCandidates) order().settle(sent, () => settleCandidates());
        else if (shown) order().settle(sent, () => {});
        panelEl?.focus({ preventScroll: true });
    }

    /**
     * Une case du triangle : le jet entier, dé fort d'abord.
     *
     * @param {number} high
     * @param {number} low
     */
    function pickDice(high, low) {
        if (!draft) return;
        // Le coup achevé au plateau est enregistré avant que le jet suivant ne commence.
        validatePlay();
        inTurn(COMMAND.DIE, () => applyMouseDice(enterDicePair(get(transcriptionKeyStore), high, low, keyContext)));
    }

    /** @type {boolean} Une recherche de jet dansant est en cours : `f` répété aussitôt ne la double pas. */
    let seekingDance = false;

    /**
     * `f` : le joueur au trait fait gala. Ce qui précède la saisie est réglé
     * comme pour un chiffre — coup achevé au plateau enregistré, candidat en
     * attente validé sans instant, dé isolé effacé — puis le premier jet de
     * [DANCE_ROLLS] sans coup légal est saisi comme deux frappes ; le moteur
     * n'en trouvant aucun crée la danse ([applyCandidates]).
     */
    function enterDanceRoll() {
        if (!draft || seekingDance) return;
        seekingDance = true;
        order().settle(seekDanceRoll(), () => {}, true);
    }

    async function seekDanceRoll() {
        try {
            await validatePlay();
            if (shown) {
                transcriptionKeyStore.set(initialKeyState());
                await sendGesture({ Kind: 'seek_cursor', At: annotated?.actions?.length ?? 0 });
            }
            const keys = get(transcriptionKeyStore);
            const restarts = mode === MODE.EDIT;
            if ((keys.phase === PHASE.ROLL || keys.phase === PHASE.CANDIDATE) && !restarts) {
                transcriptionKeyStore.set(initialKeyState());
                await run([{ kind: COMMAND.VALIDATE, untimed: true }]);
            } else if (keys.phase === PHASE.DIE1) {
                transcriptionKeyStore.set(initialKeyState());
                await run([{ kind: COMMAND.CLEAR }]);
            }

            const pos = entryPosition();
            if (!pos || !onBar(pos)) {
                noticeTranscription('transcription.notice.notOnBar');
                return;
            }
            let roll = null;
            for (const dice of DANCE_ROLLS) {
                const plays = (await LegalMoves({ ...pos, dice: [...dice] })) ?? [];
                if (plays.length === 0) {
                    roll = dice;
                    break;
                }
            }
            if (!roll) {
                noticeTranscription('transcription.notice.noDanceRoll');
                return;
            }
            applyMouseDice(enterDicePair(get(transcriptionKeyStore), roll[1], roll[0], keyContext));
        } catch (err) {
            logger.error('The dance roll of the side on roll failed:', err);
            error = String(err);
        } finally {
            seekingDance = false;
        }
    }

    /**
     * Une case de la rangée des six : le dé d'un camp, à l'ouverture.
     *
     * @param {number} die
     */
    function pickDie(die) {
        if (!draft) return;
        inTurn(COMMAND.DIE, () => applyMouseDice(enterSingleDie(get(transcriptionKeyStore), die, keyContext)));
    }

    let choosing = false;

    /** The play the video shows becomes the user's to correct: the roll and the list stay as they are. */
    function chooseShown() {
        if (!shown || choosing) return;
        choosing = true;
        order().settle(
            run([{ kind: COMMAND.CHOOSE }]).finally(() => (choosing = false)),
            () => {}
        );
    }

    // The click under way began on a play only shown: the rest of a double-click does nothing more.
    let clickChose = false;

    /** @param {number} index @param {MouseEvent} [event] */
    function chooseCandidate(index, event) {
        if (index < 0) return;
        hoveredMove = null;
        if (!event || event.detail < 2) clickChose = shown;
        if (clickChose) {
            chooseShown();
            panelEl?.focus({ preventScroll: true });
            return;
        }
        const next = selectCandidate(get(transcriptionKeyStore), index);
        transcriptionKeyStore.set(next.state);
        run(next.commands);
        panelEl?.focus({ preventScroll: true });
    }

    // Chaque geste est atteignable à la souris (ADR-0048 décision 11).

    /**
     * Un cran de molette = `j`/`k`, sur la liste et sur le plateau (App.svelte
     * la laisse passer en mode TRANSCRIBE) : on reconnaît le coup par ses flèches.
     *
     * @param {number} delta
     */
    function stepCandidate(delta) {
        hoveredMove = null;
        const state = get(transcriptionKeyStore);
        // A notch of the wheel chooses nothing: the next one would already pick another play.
        if (shown || state.candidateCount <= 0) return false;
        const next = selectCandidate(state, state.selected + delta);
        if (next.state.selected === state.selected && state.phase === next.state.phase) return true;
        transcriptionKeyStore.set(next.state);
        run(next.commands);
        return true;
    }

    // Molette sur le plateau, relayée par un magasin (le panneau ne reçoit pas ses événements).
    $effect(() => {
        const wanted = $transcriptionWheelStore;
        if (!wanted) return;
        transcriptionWheelStore.set(null);
        if (!draft || $activeTabStore !== 'transcription') return;
        stepCandidate(wanted.delta);
    });

    /** @param {WheelEvent} event */
    function wheelCandidates(event) {
        if (!draft || !visible.length) return;
        const delta = event.deltaY > 0 ? 1 : event.deltaY < 0 ? -1 : 0;
        if (delta === 0) return;
        event.preventDefault();
        stepCandidate(delta);
    }

    /**
     * Double-clic : valider (= `Entrée`) ; seul chemin souris pour le dernier
     * coup d'une partie, sans jet suivant pour le valider.
     *
     * @param {number} index
     */
    function commitCandidate(index) {
        if (!draft || clickChose) return;
        const next = selectCandidate(get(transcriptionKeyStore), index);
        // Converted before the list is emptied: `select` addresses a row of it.
        const commands = [...next.commands, { kind: COMMAND.VALIDATE }];
        const sent = run(commands);
        transcriptionKeyStore.set(initialKeyState());
        ranked = [];
        unranked = false;
        danced = false;
        order().settle(sent, () => settleAfter(commands));
        panelEl?.focus({ preventScroll: true });
    }

    /** Un clic sur les cases du jet les efface : l'équivalent de Retour arrière. */
    function clearDice() {
        if (!draft) return;
        const state = get(transcriptionKeyStore);
        if (shown || state.phase === PHASE.DICE) {
            noticeTranscription('transcription.notice.noDice');
            return;
        }
        applyResult({ state: initialKeyState(), commands: [{ kind: COMMAND.CLEAR }] });
        panelEl?.focus({ preventScroll: true });
    }

    // Videau à la souris (rangée [D][T][P][R] et videau du plateau) : mêmes
    // `cubeGesture`/`beginResign` que `d`/`t`/`p`/`r`, puis `applyResult`.

    /**
     * Un des trois gestes de videau : double, prise, passe.
     *
     * @param {string} kind
     */
    function sendCube(kind) {
        if (!draft) return;
        inTurn(kind, () => applyResult(cubeGesture(get(transcriptionKeyStore), kind)));
        panelEl?.focus({ preventScroll: true });
    }

    /** `[R]` : la résignation annoncée, son niveau attendu. Rien n'est écrit. */
    function startResign() {
        if (!draft) return;
        applyResult(beginResign(get(transcriptionKeyStore)));
        panelEl?.focus({ preventScroll: true });
    }

    /**
     * Le niveau donné au clic — le second des deux gestes d'une résignation.
     *
     * @param {number} level
     */
    function pickResignLevel(level) {
        if (!draft) return;
        applyResult(resignWithLevel(get(transcriptionKeyStore), level));
        panelEl?.focus({ preventScroll: true });
    }

    /** La résignation abandonnée : le bouton qui double `Échap`. */
    function abortResign() {
        if (!draft) return;
        applyResult(cancelResign(get(transcriptionKeyStore)));
        panelEl?.focus({ preventScroll: true });
    }

    // Videau cliqué sur le plateau (utils/boardInteractions.js) : jugé ici,
    // jeté devant une offre, où la réponse revient au camp d'en face.
    $effect(() => {
        const wanted = $transcriptionCubeRequestStore;
        if (!wanted) return;
        transcriptionCubeRequestStore.set(null);
        if (!draft || !canCubeAct) return;
        sendCube(COMMAND.DOUBLE);
    });

    // Decisions selected together: by index, with what each said, so that a batch of the assistant
    // or a gesture from elsewhere that moves them lifts the selection instead of moving it.
    let picks = $state.raw({ draft: /** @type {number | null} */ (null), said: /** @type {Map<number, string>} */ (new Map()) });

    /** The indices still naming what was selected, none once one of them does not. @param {any} current the open draft */
    function pickedIn(current) {
        const actions = current?.annotated?.document?.actions ?? [];
        const held = picks.draft === current?.id && [...picks.said].every(([i, said]) => actions[i] && bareAction(actions[i]) === said);
        return held ? [...picks.said.keys()].sort((a, b) => a - b) : [];
    }
    let picked = $derived(new Set(pickedIn(draft)));

    function unpick() {
        if (picks.said.size) picks = { draft: null, said: new Map() };
    }

    // The theatre hides the Transcript: a selection nobody sees is not one to delete.
    $effect(() => {
        if ($theatreStore) unpick();
    });

    /**
     * Shift+click selects from the Cursor to the cell, Ctrl+click adds or takes back the cell.
     *
     * @param {number} index
     * @param {boolean} range
     */
    function pickAction(index, range) {
        if (!draft) return;
        // Behind a click under way: the Cursor it moves is where the range starts.
        inTurn(COMMAND.CURSOR_TO, () => {
            const current = get(transcriptionStore);
            const ann = current?.annotated;
            const actions = ann?.document?.actions ?? [];
            if (!current || !actions[index]) return;
            let slots = pickedIn(current);
            if (range) {
                const at = Math.min(ann.cursor ?? 0, actions.length);
                // An insertion or the end stands in front of its index: it is no decision itself.
                const from = index < at && (at === actions.length || insertingBefore(ann) === at) ? at - 1 : at;
                const first = Math.min(from, index);
                slots = Array.from({ length: Math.abs(from - index) + 1 }, (_, i) => first + i);
            } else slots = slots.includes(index) ? slots.filter((i) => i !== index) : [...slots, index];
            picks = { draft: current.id, said: new Map(slots.map((i) => [i, bareAction(actions[i])])) };
        });
        panelEl?.focus({ preventScroll: true });
    }

    function deletePicked() {
        inTurn(COMMAND.DELETE, () => {
            const slots = pickedIn(get(transcriptionStore));
            if (slots.length) editFromCursor([{ kind: COMMAND.DELETE_MANY, slots }]);
        });
        panelEl?.focus({ preventScroll: true });
    }

    /** @param {PanelCommand[]} commands */
    function editFromCursor(commands) {
        supersede();
        resetTranscriptionKeys();
        ranked = [];
        unranked = false;
        danced = false;
        byHand(order().settle(run(commands), settleCursor));
    }

    // Menu contextuel : `i`/`a`/`x`/`s` agissent au Cursor, donc le menu y mène
    // d'abord le Cursor (`menuCommands`).

    let transcriptMenu = $state(/** @type {{index: number, slot: boolean, x: number, y: number} | null} */ (null));

    /**
     * @param {number} index
     * @param {{x: number, y: number}} at
     * @param {boolean} [slot] the insertion open in front of `index`
     */
    function openTranscriptMenu(index, at, slot = false) {
        if (!draft) return;
        if (slot || !picked.has(index)) unpick();
        transcriptMenu = { index, slot, x: at.x, y: at.y };
    }

    /**
     * Une entrée du menu : le Cursor mené à la cellule, puis la correction.
     *
     * @param {number} index
     * @param {string} kind
     * @param {boolean} slot the Cursor is on the insertion right-clicked
     */
    function menuCommand(index, kind, slot) {
        if (!draft) return;
        inTurn(kind, () => editFromCursor(slot ? [{ kind }] : menuCommands(get(transcriptionStore)?.annotated, index, kind)));
        panelEl?.focus({ preventScroll: true });
    }

    /** @param {number} index the roll the double comes before */
    function doubleTakeBefore(index) {
        if (!draft) return;
        inTurn(COMMAND.DOUBLE_TAKE_BEFORE, () => editFromCursor([{ kind: COMMAND.DOUBLE_TAKE_BEFORE, index }]));
        panelEl?.focus({ preventScroll: true });
    }

    // A roll not played is still a roll a side may resign after.
    const ROLLED = new Set([...DICE_KINDS, 'unrecorded']);

    /** @param {number} index the roll resigned after @param {number} level */
    function resignAfterRoll(index, level) {
        if (!draft) return;
        inTurn(COMMAND.RESIGN_AFTER_ROLL, () => editFromCursor([{ kind: COMMAND.RESIGN_AFTER_ROLL, index, level }]));
        panelEl?.focus({ preventScroll: true });
    }

    let transcriptMenuItems = $derived.by(() => {
        if (!transcriptMenu) return [];
        const { index: at, slot } = transcriptMenu;
        if (picked.size > 1 && !slot && picked.has(at)) return [{ label: $t('transcription.deleteMany', { n: picked.size }), onClick: deletePicked }];
        return [
            { label: $t('transcription.insertBefore'), onClick: () => menuCommand(at, COMMAND.INSERT_BEFORE, slot) },
            { label: $t('transcription.insertAfter'), onClick: () => menuCommand(at, COMMAND.INSERT_AFTER, slot) },
            // The engine says where a side may double; an open insertion is no roll yet.
            { label: $t('transcription.doubleTakeBefore'), onClick: () => doubleTakeBefore(at), disabled: slot || !annotated?.actions?.[at]?.may_double },
            {
                label: $t('transcription.resignAfterRoll'),
                disabled: slot || !ROLLED.has(annotated?.document?.actions?.[at]?.kind),
                submenu: [
                    { label: $t('transcription.resignSingle'), onClick: () => resignAfterRoll(at, 1) },
                    { label: $t('transcription.resignGammon'), onClick: () => resignAfterRoll(at, 2) },
                    { label: $t('transcription.resignBackgammon'), onClick: () => resignAfterRoll(at, 3) }
                ]
            },
            { label: $t('transcription.delete'), onClick: () => menuCommand(at, COMMAND.DELETE, slot) },
            { label: $t('transcription.flipSide'), onClick: () => menuCommand(at, COMMAND.FLIP_SIDE, slot) },
            { label: $t('transcription.flipOnward'), onClick: () => menuCommand(at, COMMAND.FLIP_ONWARD, slot) }
        ];
    });

    // The panel owns its keys while focused (digits are dice, ux.md §3);
    // panelKeyGuard says what it may never swallow.

    // The video is the panel's even beside the board: focus there keeps the panel's keys.
    function ownsFocus() {
        const active = document.activeElement;
        return !!panelEl?.contains(active) || !!videoPane?.holds?.(active) || theatreHolds(active);
    }

    // A position-browsing key the panel does not use stays with the panel: left unclaimed, the
    // global dispatcher would move the library under it.
    /** @param {KeyboardEvent} event */
    function claimBrowsingKey(event) {
        if (isBoardNavigationKey(event)) event.preventDefault();
    }

    /** @param {KeyboardEvent} event */
    function handleKeyDown(event) {
        reviewEnter = null;
        // Already handled: a dialog delegated on the app root runs first and claims its keys this way.
        if (event.defaultPrevented) return;
        // An open menu keeps its keys: Enter and Space choose an item, digits do not reach the dice.
        if (document.activeElement?.closest('[role="menu"]')) return;
        if (!draft) return handleListKeyDown(event);
        // Ctrl+Entrée (Ctrl+S est pris globalement) : lu avant panelKeyGuard,
        // qui laisse passer tout combo Ctrl, puis arrêté.
        if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {
            if (!ownsFocus()) return;
            event.preventDefault();
            event.stopPropagation();
            handleFinish();
            return;
        }
        // Before panelKeyGuard: Space and Ctrl+Shift+Left/Right are global keys the panel
        // takes over only while a video is attached (shortcutMap `shadows`).
        if (ownsFocus() && videoKey(event)) {
            event.preventDefault();
            event.stopPropagation();
            return;
        }
        if (panelKeyGuard(event)) return;
        if (!ownsFocus()) return;

        // While a resignation waits for its level, Enter and the digits are levels, not the board's play.
        const boardPlayKeys = keys.phase !== PHASE.RESIGN;
        // Enter on a decision to review confirms it, or the correction typed over it, and goes on to the next.
        const bare = !event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey;
        reviewEnter = boardPlayKeys && bare && event.key === 'Enter' && cursorReview && isPending(cursorReview) ? cursorReview.index : null;
        // Coup en cours au plateau : Retour arrière défait le dernier pas.
        if (boardPlayKeys && event.key === 'Backspace' && ($quizPlayStore?.steps?.length ?? 0) > 0) {
            event.preventDefault();
            event.stopPropagation();
            undoBoardPlayStep();
            return;
        }
        // Coup achevé ou hors des règles : Entrée l'enregistre (avec son plateau s'il est libre).
        if (boardPlayKeys && event.key === 'Enter' && playSettled()) {
            event.preventDefault();
            event.stopPropagation();
            const from = reviewEnter;
            reviewEnter = null;
            const recorded = validatePlay();
            if (from !== null) recorded?.then(() => queueMicrotask(() => advanceReview(from)));
            return;
        }
        // Un coup achevé est enregistré avant que le chiffre ne commence le jet
        // suivant, sinon le candidat sélectionné le remplacerait. En Saisie
        // seulement : en Édition le chiffre recommence le jet, Entrée seule valide.
        if (boardPlayKeys && mode === MODE.ENTRY && dieOf(event) > 0 && playSettled()) validatePlay();

        // The doubtful Propositions' keys exist only while there is one: otherwise `u` is as free as ever.
        if (assistShown && (event.key === 'u' || event.key === 'U') && !event.ctrlKey && !event.metaKey && !event.altKey) {
            event.preventDefault();
            event.stopPropagation();
            const direction = event.key === 'U' || event.shiftKey ? -1 : 1;
            inTurn(COMMAND.CURSOR_TO, () => goDoubtful(direction));
            return;
        }

        // Read here, not as an overlay: a field elsewhere, or whatever opens over the panel, has its Escape first.
        if (picked.size && event.key === 'Escape') {
            event.preventDefault();
            event.stopPropagation();
            unpick();
            return;
        }
        if (picked.size && keys.phase !== PHASE.RESIGN && (isBareLetter(event, 'x') || (event.key === 'Delete' && !event.ctrlKey && !event.metaKey && !event.altKey))) {
            event.preventDefault();
            event.stopPropagation();
            deletePicked();
            return;
        }

        const result = pressKey(keys, event, keyContext);
        const kind = result.commands[0]?.kind;
        const now = videoNow();
        const waits = !order().ready(() => needOf(event));
        if (!result.handled && !(waits && mayBeMine(event))) {
            claimBrowsingKey(event);
            return;
        }
        event.preventDefault();
        event.stopPropagation();
        if (kind === COMMAND.DANCE_ROLL && seekingDance && !order().queued()) return;
        if (closing) return;
        order().turn(
            () => needOf(event),
            () => serveKey(event, now)
        );
    }

    /**
     * A key of the panel, its turn come, read against the keyboard as it is now.
     *
     * @param {KeyboardEvent} event @param {number | null} now the video's instant at the keystroke
     */
    function serveKey(event, now) {
        const state = get(transcriptionKeyStore);
        const result = pressKey(state, event, keyContext);
        if (!result.handled) return;
        if (result.commands[0]?.kind === COMMAND.DANCE_ROLL) {
            enterDanceRoll();
            return;
        }
        // Retour arrière sur un jet vide : pris, sans effet.
        if (event.key === 'Backspace' && !result.commands.length && (shown || state.phase === PHASE.DICE)) {
            noticeTranscription('transcription.notice.noDice');
            return;
        }
        // A key naming a line takes it from the pointer even when the selection stays put.
        if (selectionDelta(event) !== 0) hoveredMove = null;
        applyResult(result, now);
    }

    /** Whether `t` and `p` answer something is read from the document. @param {KeyboardEvent} event */
    const answers = (event) => isBareLetter(event, 't') || isBareLetter(event, 'p');

    /**
     * A key the panel would take once what is under way has landed, whatever it makes of it now.
     * `p` counts the pips unless a gesture without its answer may change what is expected.
     *
     * @param {KeyboardEvent} event
     */
    function mayBeMine(event) {
        if (answers(event)) return !order().ready(() => 'gestures');
        return pressKey({ ...initialKeyState(), phase: PHASE.ROLL }, event, { expects: 'checker' }).handled;
    }

    /**
     * What a key waits for. Taking back a roll whose plays are still being ranked does without them:
     * the depth of the ranking would otherwise be felt on `Échap`.
     *
     * @param {KeyboardEvent} event
     * @returns {import('../services/keyOrder.js').Need}
     */
    function needOf(event) {
        if (answers(event)) return 'all';
        const state = get(transcriptionKeyStore);
        const kind = pressKey(state, event, keyContext).commands[0]?.kind;
        return kind === COMMAND.CLEAR && state.awaitingCandidates ? 'nothing' : needOfCommand(kind);
    }

    /**
     * A walk or an edit reads the Cursor, never the list of the cell it leaves; on a roll under way
     * it waits for its plays, the first of which it would otherwise drop.
     *
     * @param {string | undefined} kind
     * @returns {import('../services/keyOrder.js').Need}
     */
    function needOfCommand(kind) {
        return kind !== undefined && OF_THE_DOCUMENT.has(kind) && !get(transcriptionKeyStore).awaitingCandidates ? 'gestures' : 'keyboard';
    }

    /** A command from the mouse or the dispatcher, behind the keys typed before it. @param {string} kind @param {() => void} step */
    function inTurn(kind, step) {
        if (!closing) order().turn(() => needOfCommand(kind), step);
    }

    // Liste des brouillons au clavier (ADR-0048 décision 10). Triée du plus
    // récent au plus ancien : `Ctrl+Maj+T` `Entrée` rouvre le brouillon en cours.

    let listIndex = $state(0);

    // La liste change : le surlignage revient en haut.
    $effect(() => {
        const rows = $transcriptionListStore;
        if (listIndex >= rows.length) listIndex = 0;
    });

    /** @param {KeyboardEvent} event */
    function handleListKeyDown(event) {
        if ($activeTabStore !== 'transcription') return;
        if (panelKeyGuard(event)) return;
        if (!panelEl?.contains(document.activeElement)) return;

        const rows = $transcriptionListStore;
        const delta = selectionDelta(event);
        if (delta !== 0 && rows.length) {
            event.preventDefault();
            event.stopPropagation();
            listIndex = Math.min(Math.max(listIndex + delta, 0), rows.length - 1);
            return;
        }
        if (event.key === 'Enter' && !showForm && rows[listIndex]) {
            event.preventDefault();
            event.stopPropagation();
            openDraft(rows[listIndex]);
            return;
        }
        if (isBareLetter(event, 'n') && !showForm) {
            event.preventDefault();
            event.stopPropagation();
            openForm();
            return;
        }
        if (isBareLetter(event, 'i') && !showForm) {
            event.preventDefault();
            event.stopPropagation();
            importDraft();
        }
    }

    /**
     * La suite de tout geste (touche, triangle, videau), écrite une seule fois
     * pour qu'un bouton et sa touche ne divergent jamais.
     *
     * @param {{state: KeyState, commands: PanelCommand[]}} result
     * @param {number | null} [now]
     */
    function applyResult(result, now = videoNow()) {
        // The Enter that ran this: whatever runs next is no longer it.
        const reviewFrom = reviewEnter;
        reviewEnter = null;
        if (result.commands[0]?.kind === COMMAND.EDIT) {
            transcriptView?.editAtCursor();
            return;
        }
        if (result.commands[0]?.kind === COMMAND.CHOOSE) {
            chooseShown();
            return;
        }
        // Before the keyboard is touched: a refused edit leaves it on the roll the engine holds.
        if (result.commands.length === 1 && EDITS.has(result.commands[0].kind)) {
            edit(result.commands[0].kind);
            return;
        }
        const toEnd = result.commands.some((c) => c.kind === COMMAND.CURSOR_END);
        if (toEnd) {
            const ann = get(transcriptionStore)?.annotated;
            const end = ann ? cursorCommands(ann, ann.actions?.length ?? 0) : [];
            // Already there: the roll being typed stays on the keyboard as in the engine.
            if (!end.length) {
                seekToTyping();
                return;
            }
            result = { ...result, commands: result.commands.flatMap((c) => (c.kind === COMMAND.CURSOR_END ? end : [c])) };
        }
        supersede();
        // A restarted or validated roll drops its list before any gesture can `select` it.
        if (result.state.phase === PHASE.DICE || result.state.phase === PHASE.DIE1) {
            ranked = [];
            unranked = false;
        }
        danced = false;

        transcriptionKeyStore.set(result.state);
        // Moving/editing re-arms on the Cursor (ADR-0045 rule 8); filling a die
        // waits for the roll.
        const rearms = result.commands.some((c) => REARMING.has(c.kind));
        const walks = result.commands.some((c) => WALKS.has(c.kind));
        const leaves = shown;
        const sent = run(result.commands, now);
        // From a play only shown the engine goes back to the end first: what the next key
        // means is read there.
        if (leaves && !rearms && !result.state.awaitingCandidates) {
            order().settle(sent, () => {});
            return;
        }
        // A die alone, a line picked, a roll cleared: the keyboard is already where the engine will be.
        if (!rearms && !result.state.awaitingCandidates && result.commands.at(-1)?.kind !== COMMAND.VALIDATE) return;
        const done = order().settle(sent, () => (rearms ? settleCursor() : settleAfter(result.commands, reviewFrom)));
        if (walks) byHand(done.then(toEnd ? seekToTyping : seekToCursor));
    }

    // Document-changing commands a button also offers: both go through runCommand.
    /** @type {Set<string>} */
    const EDITS = new Set([COMMAND.INSERT_BEFORE, COMMAND.INSERT_AFTER, COMMAND.DELETE, COMMAND.FLIP_SIDE, COMMAND.FLIP_ONWARD, COMMAND.UNDO, COMMAND.REDO]);
    // Commands after which the panel re-reads the Cursor the engine chose:
    // walking, every edit, and the cube gestures (which may correct in place).
    /** @type {Set<string>} */
    const REARMING = new Set([...WALKS, COMMAND.DOUBLE, COMMAND.TAKE, COMMAND.PASS, COMMAND.RESIGN, COMMAND.FORFEIT, COMMAND.CUBE_VALUE, ...EDITS]);
    // Commands read from the document and its Cursor alone, whatever list is on its way.
    /** @type {Set<string>} */
    const OF_THE_DOCUMENT = new Set([...WALKS, COMMAND.CHOOSE, COMMAND.CURSOR_END, COMMAND.EDIT, COMMAND.DOUBLE_TAKE_BEFORE, COMMAND.CUBE_VALUE, COMMAND.RESIGN_AFTER_ROLL, ...EDITS]);

    /**
     * Runs one command from a key, a button or the global dispatcher.
     *
     * At the end of the document a camp change has no Action and does nothing;
     * delete steps back onto the last Action (ADR-0050).
     *
     * @param {string} kind
     */
    function runCommand(kind) {
        if (!draft) return;
        if (kind === COMMAND.DELETE && picked.size) deletePicked();
        else inTurn(kind, () => edit(kind));
    }

    /** @param {string} kind */
    function edit(kind) {
        if (shown && (kind === COMMAND.DELETE || kind === COMMAND.FLIP_SIDE)) {
            chooseShown();
            return;
        }
        // Un geste sans effet répond dans la barre d'état (ADR-0048 décision 9).
        const nothingToDelete = kind === COMMAND.DELETE && !(annotated?.actions?.length ?? 0) && !annotated?.entry;
        if ((kind === COMMAND.FLIP_SIDE && !onAction) || nothingToDelete) {
            noticeTranscription('transcription.notice.noAction');
            return;
        }
        if (kind === COMMAND.UNDO && !history.canUndo) {
            noticeTranscription('transcription.notice.nothingToUndo');
            return;
        }
        if (kind === COMMAND.REDO && !history.canRedo) {
            noticeTranscription('transcription.notice.nothingToRedo');
            return;
        }
        supersede();
        resetTranscriptionKeys();
        ranked = [];
        unranked = false;
        danced = false;
        undone = kind === COMMAND.UNDO;
        order().settle(run([{ kind }]), settleCursor);
        panelEl?.focus({ preventScroll: true });
    }

    /**
     * The doubtful Proposition after (1) or before (-1) the Cursor, walked to like any cell, of those
     * the walk keeps to.
     *
     * @param {1 | -1} direction
     */
    function goDoubtful(direction) {
        const ann = get(transcriptionStore)?.annotated;
        if (!ann) return;
        const byReview = walkedReason === null && ann.review !== undefined;
        const target = byReview ? pendingFrom(ann, ann.cursor ?? 0, direction) : doubtfulFrom(ann, ann.cursor ?? 0, direction, walkedReason);
        if (target === null) {
            noticeTranscription(byReview ? 'transcription.review.done' : 'transcription.assist.noDoubtful');
            return;
        }
        goToStop(ann, target);
    }

    /**
     * A review stop: a missing turn is reached in its hole, and the video plays the stretch.
     *
     * @param {any} ann
     * @param {number} target
     */
    function goToStop(ann, target) {
        reviewPlay = !!videoSource;
        goToAction(ann, target, !!reviewAt(ann, target)?.reasons?.includes('hole'));
    }

    /** @param {any} ann @param {number} target @param {boolean} [hole] */
    function goToAction(ann, target, hole = false) {
        resetTranscriptionKeys();
        ranked = [];
        unranked = false;
        danced = false;
        const commands = cursorCommands(ann, target, hole);
        if (commands.length) applyResult({ state: initialKeyState(), commands });
        // Already there: nothing is sought, nothing is to play.
        else reviewPlay = false;
        panelEl?.focus({ preventScroll: true });
    }

    /** A count clicked: the walk keeps to what it counts. @param {boolean} prior */
    function walkDoubtful(prior) {
        priorWalk = prior ? draftId : null;
        goDoubtful(1);
    }

    // Accepting or withdrawing are ordinary gestures: the engine's one undo stack takes them, a
    // batch as one step, and nothing the user typed is in their range.
    // Never past the first Proposition that is not sure: what follows it is only as good as it is. Without
    // any sure one there is nothing to accept in bulk, and no button. Decided
    // when the gesture's turn comes: a batch or a correction may land between the click and it.
    async function acceptUpToHere() {
        const seen = decodedDraft().actions;
        /** @type {number | null} */
        let goTo = null;
        await sendGesture(() => {
            const ann = get(transcriptionStore)?.annotated;
            const plan = acceptUpToPlan(ann, ann?.cursor ?? 0, seen, staleFrom);
            goTo = plan.goTo;
            return plan.gesture;
        });
        if (goTo !== null) goToAction(get(transcriptionStore)?.annotated, goTo);
    }
    // The review over, what remains is accepted in bulk, as bulk: the engine refuses while a doubt
    // is left, and the acceptance is one step to undo.
    function acceptRest() {
        const seen = decodedDraft().actions;
        order().settle(
            sendGesture(() => acceptRestGesture(get(transcriptionStore)?.annotated, seen, staleFrom, staleOf)),
            settleCursor
        );
    }

    /**
     * Enter on a review stop: once the validation is through, on to the next stop.
     *
     * @param {number} from the stop validated
     */
    function advanceReview(from) {
        const ann = get(transcriptionStore)?.annotated;
        // A validation the engine refused leaves the stop to check: the Cursor stays on it.
        const stop = ann ? reviewAt(ann, from) : null;
        if (!ann || (stop && isPending(stop))) return;
        const target = pendingFrom(ann, from, 1);
        if (target === null) {
            noticeTranscription('transcription.review.done');
            return;
        }
        reviewPlay = !!videoSource;
        inTurn(COMMAND.CURSOR_TO, () => goToStop(get(transcriptionStore)?.annotated, target));
    }
    /** @type {number | null} The review stop Enter is validating. */
    let reviewEnter = null;

    function withdrawAll() {
        order().settle(sendGesture(withdrawAllGesture(annotated)), settleCursor);
    }
    function withdrawHere() {
        if (cursorProposal) order().settle(sendGesture(withdrawOneGesture(cursorProposal.index)), settleCursor);
    }
    function acceptHere() {
        if (cursorProposal) runCommand(COMMAND.VALIDATE);
    }
    function injectProposals() {
        if (annotated) sendGesture(fictiveProposeGesture(annotated));
    }

    // Ctrl combos are always global (isAlwaysGlobal): undo/redo arrive through a store.
    $effect(() => {
        const wanted = $transcriptionHistoryActionStore;
        if (!wanted) return;
        transcriptionHistoryActionStore.set(null);
        if ($activeTabStore !== 'transcription') return;
        runCommand(wanted === 'redo' ? COMMAND.REDO : COMMAND.UNDO);
    });

    /** @type {(() => void) | null} */
    let unregisterKeys = null;

    onMount(() => {
        unregisterKeys = registerKeys('transcription', handleKeyDown);
    });

    onDestroy(() => {
        unregisterKeys?.();
        theatreAvailableStore.set(false);
        clearTimeout(matCopyTimer);
        clearTranscriptionNotice();
        selectedMoveStore.set(null);
        transcriptionArrowsStore.set(null);
        transcriptionModeStore.set(null);
        // Démonté, le panneau retire son coup du plateau.
        quizPlayStore.set(null);
        boardPlayArmed = false;
        // Pas de clic de videau périmé au remontage.
        transcriptionCubeRequestStore.set(null);
    });

    // Focus on tab entry so the first keystroke lands (ADR-0048 décision 10),
    // unless a Transcript cell is being typed in (ADR-0052). Not while a dialog is open: a
    // draft updated under it (the video moving the Cursor, a decoding) would pull the focus
    // out of the dialog, which hears Escape only from inside. matOpen is read for its
    // closing: the panel then takes the focus back.
    $effect(() => {
        void draft;
        if ($activeTabStore !== 'transcription' || matOpen || document.querySelector('[aria-modal="true"]')) return;
        const active = document.activeElement;
        if (active && panelEl?.contains(active) && active.matches('input, textarea, select')) return;
        panelEl?.focus({ preventScroll: true });
    });

    // Le panneau pose l'état (barre de match) et l'Action attendue (barre
    // d'état) sans les dessiner (ADR-0048 décision 2, ux.md §5).

    $effect(() => {
        if (!draft || !annotated) {
            transcriptionInfoStore.set(null);
            return;
        }
        transcriptionInfoStore.set({
            lengthKey: matchLength === 0 ? 'transcription.money' : 'transcription.points',
            lengthParams: { n: matchLength },
            score: matchLength > 0 ? [score[0], score[1]] : null,
            crawford: annotated?.next?.crawford === true,
            gameNumber,
            cubeKey: cubeLabelKey.key,
            cubeParams: cubeLabelKey.params,
            onRoll: playerName(sideOnRoll),
            player1: playerName(0),
            player2: playerName(1)
        });
    });

    /**
     * L'Action attendue en un mot, toujours une tant qu'un brouillon est ouvert.
     * Pas d'instruction permanente : sa place est `raccourcis.rst` (décision 8).
     */
    let promptState = $derived.by(() => {
        if (!draft) return null;
        if (matchOver) return { key: 'transcription.matchOver', params: { player: playerName(matchWinner), a: score[0], b: score[1] } };
        if (keys.phase === PHASE.RESIGN) return { key: 'transcription.resignPrompt', params: { player: playerName(resigner) } };
        if (awaitingAnswer) return { key: 'transcription.answerPrompt', params: { player: playerName(sideOnRoll) } };
        if (underReview) return { key: 'transcription.reviewHint', params: {} };
        if (correcting) return { key: 'transcription.correcting', params: {} };
        if (danced) return { key: 'transcription.dance', params: {} };
        if (gameStart && (keys.phase === PHASE.DICE || keys.phase === PHASE.DIE1)) return { key: 'transcription.firstPlayPrompt', params: {} };
        return { key: 'transcription.rollPrompt', params: { player: playerName(sideOnRoll) } };
    });

    $effect(() => {
        transcriptionPromptStore.set(promptState);
    });

    // ── the board ────────────────────────────────────────────────────────

    // The board shows the Cursor's Action's starting Position (the match's
    // current one at the end), with the dice as typed.
    /**
     * @param {any} ann
     * @param {number[]} dice
     */
    function boardPosition(ann, dice) {
        const at = ann.cursor ?? 0;
        const base = positionAt(ann, at);
        if (!base) return null;
        const rolled = dice[0] > 0 && dice[1] > 0 ? [dice[0], dice[1]] : [0, 0];
        const pos = { ...structuredClone(base), id: 0, dice: rolled };
        // Dés du côté du camp de l'Action saisie, pas du voisin qu'une insertion repousse.
        if (ann.entry && ann.entry.at === at && typeof ann.entry.side === 'number') pos.player_on_roll = ann.entry.side;
        return pos;
    }

    $effect(() => {
        if (!annotated || $statusBarModeStore !== 'TRANSCRIBE') return;
        const pos = boardPosition(annotated, keys.dice);
        if (pos) positionStore.set(pos);
    });

    // The line of the analysis under the pointer: its arrows while it stays there.
    let hoveredMove = $state(/** @type {string | null} */ (null));
    // The last gesture names the line: a key, a click or the wheel takes it back from a pointer
    // left resting over the list, until the pointer moves to another row.
    let selectedSeen = -1;
    $effect(() => {
        const selected = keys.selected;
        if (selected === selectedSeen) return;
        selectedSeen = selected;
        hoveredMove = null;
    });

    // The decision under the Cursor as it was written, unless the Cursor makes room for an
    // insertion or the roll was retyped: the written move then belongs to another roll.
    let recordedAction = $derived.by(() => {
        const ann = annotated;
        if (!ann || (ann.entry != null && ann.entry.replacing === false)) return null;
        const info = (ann.actions ?? [])[ann.cursor ?? 0];
        const dice = info?.before?.dice ?? [];
        return info?.kind === 'checker' && dice[0] === keys.dice[0] && dice[1] === keys.dice[1] ? info : null;
    });

    // Highlighted line and board arrows: display only, never written to the library. The board
    // draws the written move; a line of the analysis only when the user points at it — hovered,
    // or picked by j/k or a click. In Saisie the line preselected for Enter is drawn too:
    // it is the move about to be recorded. On a decision already written it draws nothing
    // more: an arrow the user did not ask for reads as that decision.
    $effect(() => {
        if (!draft || keys.phase === PHASE.DICE || keys.phase === PHASE.DIE1) {
            selectedMoveStore.set(null);
            transcriptionArrowsStore.set(null);
            return;
        }
        const line = ranked.length ? (visible[keys.selected]?.move?.move ?? null) : null;
        selectedMoveStore.set(line);
        const pointed = keys.phase === PHASE.CANDIDATE || (mode === MODE.ENTRY && !shown && !recordedAction) ? line : null;
        transcriptionArrowsStore.set(transcriptionArrows({ info: recordedAction, engineMove: hoveredMove ?? pointed }));
    });

    // ── what the panel reads ─────────────────────────────────────────────

    const columns = $derived([
        { key: 'updated', label: $t('transcription.updated'), narrow: true },
        { key: 'players', label: $t('transcription.players'), elastic: true },
        { key: 'length', label: $t('transcription.length'), narrow: true, align: 'right' },
        { key: 'actions', label: $t('transcription.actionCount'), narrow: true, align: 'right' },
        { key: 'match', label: $t('transcription.match'), narrow: true }
    ]);

    // Timestamps are text ("YYYY-MM-DD hh:mm:ss"); seconds dropped.
    /** @param {string | null | undefined} stamp */
    function shortStamp(stamp) {
        return stamp && stamp.length >= 16 ? stamp.slice(0, 16) : (stamp ?? '');
    }

    /** @param {any} row */
    function playersOf(row) {
        if (row.label) return row.label;
        const pair = [row.player1, row.player2].filter(Boolean);
        return pair.length ? pair.join(' — ') : $t('transcription.unnamed');
    }

    // 0 = money; -1 = unreadable draft, still listed so it can be deleted.
    /** @param {any} row */
    function lengthOf(row) {
        if (row.match_length < 0) return '—';
        return row.match_length === 0 ? $t('transcription.money') : $t('transcription.points', { n: row.match_length });
    }

    let matchLength = $derived(annotated?.document?.header?.match_length ?? 0);
    let score = $derived(annotated?.score ?? [0, 0]);
    // Au premier coup d'une partie, le camp est celui que le jet d'ouverture
    // vient de désigner sur l'entrée, pas le défaut de `next`.
    let sideOnRoll = $derived(gameStart && typeof entry?.side === 'number' ? entry.side : (annotated?.next?.side ?? 0));

    // Celui qu'un abandon désignerait, dit par le moteur : il a lancé et n'a pas validé, ou il est au trait.
    let resigner = $derived(annotated?.resign_side ?? sideOnRoll);

    /** @param {number} side */
    function playerName(side) {
        const header = annotated?.document?.header ?? {};
        const named = side === 0 ? header.player1 : header.player2;
        return named || (side === 0 ? $t('transcription.player1') : $t('transcription.player2'));
    }

    // Cube, game and match end are read off the Replay, never derived (ADR-0045 rule 9).

    // `value` is the log2 exponent; `owner` -1 (domain.None) = centred.
    let cube = $derived(annotated?.next?.position?.cube ?? { owner: -1, value: 0 });
    // A pending double shows the offered level (fonctionnel.md §1.2); it is a
    // fact of the match, read at the document's end, not at the Cursor.
    let awaitingAnswer = $derived(awaits === 'take');
    // La clé, non la phrase : seule la barre de match traduit.
    let cubeLabelKey = $derived.by(() => {
        const v = 1 << (cube.value ?? 0);
        if (awaitingAnswer) return { key: 'transcription.doubleOffered', params: { v } };
        if (cube.owner !== 0 && cube.owner !== 1) return { key: 'transcription.cubeCentred', params: { v } };
        return { key: 'transcription.cubeOwned', params: { v, player: playerName(cube.owner) } };
    });

    let matchOver = $derived(annotated?.finished === true);
    let matchWinner = $derived(annotated?.winner ?? -1);
    let gameNumber = $derived(annotated?.next?.game_number ?? 1);

    // Inconsistencies are shown, never refused (ADR-0044); each names the rule it
    // breaks, never the engine's English detail.
    let lastFlags = $derived.by(() => {
        const actions = annotated?.actions ?? [];
        const last = actions[actions.length - 1];
        return (last?.inconsistencies ?? []).map((/** @type {any} */ i) => flawText(i, $t, playerName));
    });

    // Boutons de correction : chacun double une touche (ux.md §3), pour la découverte.

    let history = $derived($transcriptionHistoryStore);
    // Insérer, supprimer, changer de camp n'ont de sens que sur une Action.
    let onAction = $derived((annotated?.actions?.length ?? 0) > 0 && (annotated?.cursor ?? 0) < (annotated?.actions?.length ?? 0));
    // « À revoir » : le coup enregistré n'est pas du nouveau jet — dit par le moteur (fonctionnel.md §2).
    let underReview = $derived(entry?.review === true);
    let correcting = $derived(entry?.replacing === true);
    // A finished match takes no new Action, but one reviewed is still corrected at the board.
    let entryClosed = $derived(matchOver && !correcting);

    // The dice as typed, "·" for a missing one.
    let dieCells = $derived([keys.dice[0] || '·', keys.dice[1] || '·']);

    // Triangle seulement quand un jet est attendu : pas de cible qui ne répond à rien.
    let diceEntryOpen = $derived(!!draft && !entryClosed && !awaitingAnswer && keys.phase !== PHASE.RESIGN && DICE_KINDS.has(expects));

    // Rangée [D][T][P][R] : annonce du camp au trait ou réponse d'en face, jamais
    // les quatre ; masquée match fini, hors d'une Action relue. Le clavier, lui, accepte tout (ADR-0044).
    let resigning = $derived(keys.phase === PHASE.RESIGN);
    let cubeRowOpen = $derived(!!draft && !entryClosed);
    // The side on roll announces: a resignation always, a double where the rules allow one.
    let canAnnounce = $derived(cubeRowOpen && !awaitingAnswer && !resigning);
    // Dice typed for the roll being entered, the keys in flight counted.
    let diceTyped = $derived(Math.max((entry?.dice ?? []).filter((/** @type {number} */ d) => d > 0).length, keys.dice.filter((d) => d > 0).length));
    // Who a double would come from: the side on roll before its dice; once a play is typed and
    // not yet validated, its opponent, the double validating it on the way. One die alone: nobody.
    let doubler = $derived.by(() => {
        if (diceTyped === 0) return sideOnRoll;
        if (diceTyped < 2 || entry?.replacing === true || gameStart) return -1;
        return 1 - (typeof entry?.side === 'number' ? entry.side : sideOnRoll);
    });
    // The button follows the engine's rule (machine.go mayDouble): no Crawford game, a centred
    // cube or one the doubler holds, and a cube still alive at this score.
    let mayDoubleNow = $derived.by(() => {
        if (doubler !== 0 && doubler !== 1) return false;
        if (annotated?.next?.crawford === true) return false;
        if ((cube.owner === 0 || cube.owner === 1) && cube.owner !== doubler) return false;
        return !(matchLength > 0 && (score[doubler] ?? 0) + (1 << (cube.value ?? 0)) >= matchLength);
    });
    let canCubeAct = $derived(canAnnounce && mayDoubleNow);
    // Face à un double, le répondant peut aussi abandonner.
    let canCubeResign = $derived(cubeRowOpen && awaitingAnswer && !resigning);
    // [T]/[P] répondent à une offre ou corrigent la cellule tenue par le curseur.
    let canCubeAnswer = $derived(cubeRowOpen && (awaitingAnswer || editingSlot) && !resigning);

    // The Repère of the decision under the Cursor: its roll's, else its action's.
    let cursorRepere = $derived.by(() => {
        if (!videoSource || !onAction) return undefined;
        const info = annotated?.actions?.[annotated?.cursor ?? -1];
        return info?.roll_tick_ms ?? info?.tick_ms ?? null;
    });

    // The theatre covers the row and the Repère: it shows what of them answers to something.
    $effect(() => {
        theatreCubeStore.set(cubeRowOpen ? { canAct: canCubeAct, canAnswer: canCubeAnswer, canResign: canAnnounce || canCubeResign, resigning, onGesture: sendCube, onResign: startResign } : null);
    });
    $effect(() => {
        theatreRepereStore.set(cursorRepere === undefined ? null : { at: cursorRepere, held: repereHeld, onShift: shiftRepere, onStamp: () => stampCursor(false), onHold: toggleRepereHold });
    });
    $effect(() => {
        theatreReviewStore.set(reviewView);
    });
    onDestroy(() => {
        theatreCubeStore.set(null);
        theatreRepereStore.set(null);
        theatreReviewStore.set(null);
    });

    // Chaque pas joué ne garde que les candidats encore atteignables depuis le
    // plateau montré (`alivePlays`, ADR-0052), par quelque chemin que ce soit.
    // `ranked` reste complet ; `visible` est ce que tout rang désigne (`j`/`k`, clic, flèches).
    let visible = $derived(reachable(/** @type {BoardPlayState | null} */ ($quizPlayStore)));

    /** @param {BoardPlayState | null} play @returns {Candidate[]} */
    function reachable(play) {
        if (!play?.rolled) return ranked;
        if (play.free) return [];
        if (!play.steps.length) return ranked;
        return /** @type {Candidate[]} */ (/** @type {unknown} */ (alivePlays({ ...play, plays: /** @type {any[]} */ (ranked.filter((row) => row.steps)) })));
    }
    let playFree = $derived(/** @type {BoardPlayState | null} */ ($quizPlayStore)?.free === true);

    // Pas changés : présélectionner le premier restant. Gardé par la clé des pas,
    // pour ne pas écraser la présélection posée par `settleCursor`.
    let stepsKey = '';
    /** @param {BoardPlayState | null} play */
    const stepsKeyOf = (play) => (!play?.rolled ? '' : play.free ? 'free' : play.steps.map((s) => `${s.from}>${s.to}`).join(' '));
    $effect(() => {
        const play = /** @type {BoardPlayState | null} */ ($quizPlayStore);
        const list = visible;
        const key = stepsKeyOf(play);
        if (key === stepsKey) return;
        stepsKey = key;
        if (!play?.rolled) return;

        const state = get(transcriptionKeyStore);
        if (state.phase !== PHASE.ROLL && state.phase !== PHASE.CANDIDATE) return;
        transcriptionKeyStore.set({ ...state, candidateCount: list.length, selected: 0 });
        if (list.length) run([{ kind: COMMAND.SELECT, index: 0 }]);
    });

    let rankedMoves = $derived(visible.map((row) => row.move));
    // Which referential the equity column is stated in (ADR-0016 point 6,
    // ADR-0019): money points at money play, normalised match equity at a score.
    let isMoney = $derived(isMoneyPosition(annotated?.next?.position));

    // Coup joué au plateau (ADR-0052), sans geste d'armement. Dés non saisis :
    // union des coups des 21 jets, dés déduits des pas. Dés saisis : coups de ce
    // jet ; un coup légal achevé part seul, un glissé hors règles attend Entrée.
    // Le coup vit dans `quizPlayStore` (services/quizPlay.js) ; ici : armement,
    // déduction, envoi.

    // Désarme le plateau pendant l'envoi, sinon chaque réponse réarmerait le coup.
    let recordingPlay = $state(false);
    let boardPlayArmed = false;
    let boardPlayGeneration = 0;
    /** La clé du coup armé. */
    let armedKey = '';
    /** @type {{key: string, play: any} | null} Les pas qu'un abandon vient d'effacer, que son annulation rend : le moteur ne les a jamais reçus. */
    let takenBack = null;
    /** @type {Set<string>} */
    const KEEPS_TAKEN_BACK = new Set([COMMAND.UNDO, COMMAND.REDO, COMMAND.SELECT]);

    /** @param {PanelCommand[]} commands */
    function rememberSteps(commands) {
        if (commands.some((c) => c.kind === COMMAND.RESIGN || c.kind === COMMAND.FORFEIT)) {
            const play = /** @type {BoardPlayState | null} */ (get(quizPlayStore));
            takenBack = play?.rolled && play.steps.length ? { key: armedKey, play } : null;
        } else if (commands.some((c) => !KEEPS_TAKEN_BACK.has(c.kind))) takenBack = null;
    }

    /** Les pas rendus au plateau, une fois le coup réarmé et sa liste classée ; aucun geste. */
    function giveStepsBack() {
        const state = get(transcriptionKeyStore);
        if (!takenBack || !boardPlayArmed || armedKey !== takenBack.key || state.awaitingCandidates) return;
        const { play } = takenBack;
        takenBack = null;
        stepsKey = stepsKeyOf(play);
        quizPlayStore.set(play);
        const held = get(transcriptionStore)?.annotated?.entry?.notation;
        const list = reachable(play);
        transcriptionKeyStore.set({ ...state, candidateCount: list.length, selected: list.findIndex((row) => row.move.move === held) });
    }

    // Le jet saisi (ou chargé par `settleCursor` sur une Action relue).
    // Un abandon qui attend son niveau le garde : repris, le coup commencé est encore là.
    let boardRoll = $derived.by(() => {
        const held = keys.phase === PHASE.RESIGN && keys.resume ? keys.resume : keys;
        return held.dice[0] > 0 && held.dice[1] > 0 && (held.phase === PHASE.ROLL || held.phase === PHASE.CANDIDATE) ? [held.dice[0], held.dice[1]] : null;
    });
    // Sans jet saisi, aucun coup n'est armé : tout coup au plateau commence par les dés.
    // Un coup seulement montré par la vidéo ne se rejoue pas non plus.
    let boardPlayOpen = $derived(!!draft && !shown && !entryClosed && !awaitingAnswer && !recordingPlay && expects === 'checker' && boardRoll !== null);

    // Clé d'armement (place, camp, position, jet) — pas le document, qui change à chaque pas.
    let boardPlayKey = $derived.by(() => {
        if (!boardPlayOpen || !annotated) return '';
        const at = annotated.entry?.at ?? annotated.cursor ?? 0;
        const side = annotated.entry ? annotated.entry.side : annotated.next?.side;
        return JSON.stringify([at, side, boardRoll, annotated.actions?.length ?? 0, positionAt(annotated, at)?.board ?? null]);
    });

    /**
     * Arme le coup du jet saisi : coups légaux de ce jet, grammaire commune du plateau.
     *
     * @param {any} pos
     * @param {number} generation
     * @param {number[]} rolled
     * @param {string} key
     */
    async function loadBoardPlay(pos, generation, rolled, key) {
        const plays = await LegalMoves({ ...pos, dice: [rolled[0], rolled[1]] }).catch(() => []);
        if (generation !== boardPlayGeneration) return;
        stepsKey = '';
        armBoardMove(newBoardPlay(pos, plays?.length ? [{ dice: rolled, plays }] : [], { rolled }), () => void validatePlay());
        boardPlayArmed = true;
        armedKey = key;
        giveStepsBack();
    }

    $effect(() => {
        const key = boardPlayKey;
        const rolled = untrack(() => boardRoll);
        const generation = ++boardPlayGeneration;
        if (!key) {
            if (boardPlayArmed) {
                stepsKey = '';
                quizPlayStore.set(null);
                boardPlayArmed = false;
            }
            return;
        }
        const pos = entryPosition();
        if (!pos) return;
        if (rolled) loadBoardPlay(pos, generation, rolled, key);
    });

    /** Le coup du plateau est-il achevé (légal complet, ou posé hors des règles) ? */
    function playSettled() {
        const play = /** @type {BoardPlayState | null} */ (get(quizPlayStore));
        if (!play?.rolled || !play.steps.length) return false;
        return play.free || completedPlay(play) !== null;
    }

    /**
     * Enregistre le coup achevé (clic sur les dés, Entrée, jet suivant). `null` quand il n'y en a pas.
     * @returns {Promise<unknown>|null|undefined}
     */
    function validatePlay() {
        if (keys.phase === PHASE.RESIGN || !playSettled()) return null;
        const play = /** @type {BoardPlayState} */ (get(quizPlayStore));
        const rolled = /** @type {number[]} */ (play.rolled);
        return sendPlay(rolled, play.steps, play.free ? play.board : null);
    }

    /**
     * L'Action : dés, pas, et plateau si besoin. Les dés sont toujours renvoyés
     * (`enter_die` sur une Entry pleine recommence le jet à l'identique) ;
     * `lead` mène d'abord le Cursor à la cellule.
     *
     * @param {number[]} dice
     * @param {{from: number, to: number}[]} steps
     * @param {any} board
     * @param {PanelCommand[]} [lead]
     */
    function sendPlay(dice, steps, board, lead = []) {
        if (recordingPlay || !draft) return;
        recordingPlay = true;
        return order().settle(recordPlay(dice, steps, board, lead), () => {}, true);
    }

    /** @param {number[]} dice @param {{from: number, to: number}[]} steps @param {any} board @param {PanelCommand[]} lead */
    async function recordPlay(dice, steps, board, lead) {
        quizPlayStore.set(null);
        boardPlayArmed = false;
        stepsKey = '';
        ranked = [];
        unranked = false;
        danced = false;
        try {
            // The dice come from the board or the triangle, not from a die falling on
            // screen: they carry no roll instant. Dice typed before kept theirs.
            await run([
                ...lead,
                { kind: COMMAND.DIE, value: dice[0], untimed: true },
                { kind: COMMAND.DIE, value: dice[1], untimed: true },
                { kind: COMMAND.ENTER_PLAY, steps, board },
                { kind: COMMAND.VALIDATE }
            ]);
        } finally {
            recordingPlay = false;
        }
        resetTranscriptionKeys();
        if (get(transcriptionStore)?.annotated?.entry?.replacing === true) await settleCursor();
    }

    // Cellules dont le coup se tape (ADR-0052) : celles que `settleCursor` rejoue.
    const TYPABLE_KINDS = new Set(['checker', 'dance', 'unrecorded']);

    /**
     * Coup tapé dans une cellule du Transcript (`62: 13/7 8/7*`, ADR-0052,
     * ADR-0092) : dés facultatifs devant « : », sinon ceux de la cellule ; coup
     * parsé par `parseMoveNotation`. Des dés illisibles ou un coup sans pas
     * laissent le champ ouvert ; un coup illégal est enregistré et marqué
     * (ADR-0044), jamais remplacé par un coup deviné.
     *
     * @param {number} index l'Action de la cellule
     * @param {string} text
     * @param {boolean} pending la cellule en pointillés de la saisie en cours
     * @returns {boolean} vrai quand le coup part — le champ se ferme alors
     */
    function commitNotation(index, text, pending) {
        const ann = get(transcriptionStore)?.annotated;
        if (!draft || !ann || recordingPlay) return false;
        /** @type {any} */
        let pos;
        /** @type {number[]} */
        let dice;
        /** @type {PanelCommand[]} */
        let lead = [];
        if (pending) {
            if (!ann.entry) return false;
            pos = entryPosition();
            dice = ann.entry.dice ?? [0, 0];
        } else {
            const info = (ann.actions ?? [])[index];
            if (!info?.before || !TYPABLE_KINDS.has(info.kind)) return false;
            pos = { ...structuredClone(info.before), player_on_roll: typeof info.side === 'number' ? info.side : info.before.player_on_roll };
            dice = info.before.dice ?? [0, 0];
            // Cursor pas encore sur la cellule : le chemin précède le coup, même file.
            lead = cursorCommands(ann, index);
        }
        if (!pos || !(dice[0] > 0) || !(dice[1] > 0)) return false;
        const parsed = parseDiceMove(text);
        if ('error' in parsed) {
            noticeTranscription('transcription.notice.badDice');
            return false;
        }
        // The same roll typed in the other order is no correction: keep the cell's order.
        const typed = parsed.dice;
        if (typed && !(Math.min(...typed) === Math.min(...dice) && Math.max(...typed) === Math.max(...dice))) dice = typed;
        const mover = pos.player_on_roll;
        const steps = stepsFromNotation(parsed.move, mover);
        if (!steps.length) {
            noticeTranscription('transcription.notice.badMove');
            return false;
        }
        sendPlay([dice[0], dice[1]], steps, boardAfterSteps(pos.board, steps, mover), lead);
        panelEl?.focus({ preventScroll: true });
        return true;
    }

    /**
     * Score annoncé d'une partie (ADR-0053) : `[p1, p2]`, ou `null` pour le
     * score déduit. Même file que les touches.
     *
     * @param {number} first - la première Action de la partie
     * @param {[number, number] | null} score
     */
    function declareScore(first, score) {
        if (!draft) return false;
        sendGesture({ Kind: 'set_score', At: first, Score: score });
        panelEl?.focus({ preventScroll: true });
        return true;
    }

    /**
     * Déclare que la première partie suit la partie Crawford : le brouillon
     * reprend un match en cours. Même file que les touches.
     *
     * @param {boolean} on
     */
    function declarePostCrawford(on) {
        if (!draft) return;
        sendGesture({ Kind: 'set_post_crawford', PostCrawford: on });
        panelEl?.focus({ preventScroll: true });
    }

    /** Retour arrière pendant un coup au plateau : le dernier pas est défait. */
    function undoBoardPlayStep() {
        quizPlayStore.update((play) => undoBoardStep(play));
    }

    // Le .mat en modale (ADR-0048 décision 6), rendu par ingest.RenderMAT via
    // TranscriptionMAT, demandé seulement modale ouverte. Une modale parce que
    // ses colonnes alignées demandent ~409 px (62 car.).
    let matOpen = $state(false);
    let matText = $state('');
    let matCopied = $state(false);
    /** @type {ReturnType<typeof setTimeout> | undefined} */
    let matCopyTimer = undefined;

    async function copyMat() {
        try {
            await writeTextToClipboard(matText);
        } catch (err) {
            logger.error('Copying the .mat text of a transcription draft failed:', err);
            setStatusBarMessage(tMsg('status.errorCopyingClipboard'));
            return;
        }
        matCopied = true;
        clearTimeout(matCopyTimer);
        matCopyTimer = setTimeout(() => (matCopied = false), 1500);
    }

    $effect(() => {
        const id = draft?.id;
        void annotated;
        if (!matOpen || id == null) return;
        let live = true;
        TranscriptionMAT(id)
            .then((text) => {
                if (live) matText = text ?? '';
            })
            .catch((err) => {
                logger.error('The .mat text of a transcription draft failed:', err);
            });
        return () => {
            live = false;
        };
    });
</script>

<section class="transcription-panel" id="transcriptionPanel" aria-label={$t('transcription.title')} tabindex="-1" bind:this={panelEl} onpointerdowncapture={() => (reviewEnter = null)}>
    {#if !draft}
        <PanelHeader title={$t('transcription.title')}>
            {#snippet actions()}
                <button class="new-btn" id="transcriptionImport" title={$t('transcription.importTooltip')} disabled={busy || !$databaseLoadedStore} onclick={importDraft}>
                    {$t('transcription.import')}
                </button>
                <NewButton label={$t('transcription.new')} title={$t('transcription.newTooltip')} disabled={busy || !$databaseLoadedStore} onclick={openForm} />
            {/snippet}
        </PanelHeader>
        <PanelTable
            rows={$transcriptionListStore}
            {columns}
            emptyText={$t('transcription.empty')}
            emptyActions={$databaseLoadedStore}
            emptyAction={busy || !$databaseLoadedStore ? null : { label: $t('transcription.new'), onClick: openForm }}
            pointerRows
            onSelect={openDraft}
        >
            {#snippet subheader()}
                {#if showForm}
                    <form
                        class="create-form"
                        onsubmit={(e) => {
                            e.preventDefault();
                            createDraft();
                        }}
                    >
                        <label for="transcriptionLength">{$t('transcription.matchLength')}</label>
                        <!-- svelte-ignore a11y_autofocus -->
                        <input id="transcriptionLength" class="length-input" title={$t('transcription.moneyHint')} type="text" inputmode="numeric" autofocus bind:value={formLength} />
                        {#if formIsMoney}
                            <label class="rule"><input type="checkbox" bind:checked={formJacoby} /> {$t('transcription.jacoby')}</label>
                            <label class="rule"><input type="checkbox" bind:checked={formBeaver} /> {$t('transcription.beaver')}</label>
                        {/if}
                        <button class="new-btn" type="submit" disabled={busy || !formValid}>{$t('transcription.create')}</button>
                        <button class="new-btn" type="button" onclick={() => (showForm = false)}>{$t('transcription.cancel')}</button>
                    </form>
                {/if}
            {/snippet}
            {#snippet cells(/** @type {any} */ row)}
                <td class="stamp-cell">{shortStamp(row.updated_at || row.created_at)}</td>
                <td>{playersOf(row)}</td>
                <td class="narrow-col align-right">{lengthOf(row)}</td>
                <td class="narrow-col align-right">{row.action_count < 0 ? '—' : row.action_count}</td>
                <td class="narrow-col">{row.match_id ? `#${row.match_id}` : $t('transcription.noMatch')}</td>
            {/snippet}
        </PanelTable>
    {:else}
        <div class="draft">
            <!-- Barre du brouillon : les gestes qui le font sortir, l'état du Match
                 et l'annulation à la souris (ADR-0048 décisions 2, 3 et 11). -->
            <div class="draft-bar">
                <!-- Les outils de saisie suivent le contexte qu'ils modifient ; la sortie du
                     brouillon est en bout de bande, l'action qui le termine la dernière (ADR-0085). -->
                <div class="bar-group bar-nav">
                    <button class="new-btn" onclick={backToList} disabled={busy}>{$t('transcription.backToList')}</button>
                    <span class="save-state" title={$t(exitState.key, exitState.params)}>{$t(exitState.key, exitState.params)}</span>
                </div>
                <div class="bar-group bar-entry">
                    <button
                        class="icon-btn"
                        class:active={$transcriptionBoardSwapStore}
                        onclick={() => transcriptionBoardSwapStore.update((v) => !v)}
                        title={$t('transcription.boardSwapTooltip')}
                        aria-label={$t('transcription.boardSwap')}
                        aria-pressed={$transcriptionBoardSwapStore}
                    >
                        ⇅
                    </button>
                    <button class="icon-btn" onclick={() => runCommand(COMMAND.UNDO)} title={$t('transcription.undoTooltip')} aria-label={$t('transcription.undo')}>↶</button>
                    <button class="icon-btn" onclick={() => runCommand(COMMAND.REDO)} title={$t('transcription.redoTooltip')} aria-label={$t('transcription.redo')}>↷</button>
                    <button
                        class="new-btn menu-btn video-btn"
                        class:active={videoMenuOpen}
                        class:attached={!!videoSource}
                        onclick={toggleVideoMenu}
                        title={videoSource ? `${$t('transcription.videoTooltip')} — ${videoSource}` : $t('transcription.videoTooltip')}
                        aria-haspopup="menu"
                        aria-expanded={videoMenuOpen}
                        data-testid="transcription-video-button"
                    >
                        <span class="btn-label">{videoLabel || $t('transcription.video')}</span><span class="caret" aria-hidden="true">▾</span>
                    </button>
                    <button class="new-btn" class:active={metaOpen} aria-pressed={metaOpen} onclick={() => (metaOpen = !metaOpen)} title={$t('transcription.metadataTooltip')}>
                        {$t('transcription.metadata')}
                    </button>
                </div>
                {#if $assistAvailableStore}
                    <div class="bar-group">
                        <button
                            class="new-btn"
                            class:active={assistSwitched}
                            aria-pressed={assistSwitched}
                            onclick={() => (assistSwitched ? setAssistOn(false) : launchAssist())}
                            title={$t('transcription.assist.toggleTooltip')}
                            data-testid="transcription-assist-toggle"
                        >
                            {$t('transcription.assist.toggle')}
                        </button>
                        {#if assistSwitched}
                            <AssistStatus
                                video={!!videoSource && !/^https?:/i.test(videoSource)}
                                calibrated={assistCalibrated}
                                reading={moveReading}
                                written={annotated?.entry?.assist ? (annotated.entry.notation ?? '') : ''}
                                {ranked}
                                oncalibrate={() => videoPane?.startCalibration?.()}
                                onpick={(row) => chooseCandidate(visible.indexOf(ranked[row]))}
                            />
                        {/if}
                        {#if assistSwitched || assistProgress?.stage === 'done'}
                            <AssistProgress
                                progress={assistProgress}
                                view={assistProgress ? $assistAvancementStore : null}
                                counts={assistCount}
                                oncalibrate={() => videoPane?.startCalibration?.()}
                                onresume={() => videoTries++}
                                onpause={pauseAssist}
                                onplay={() => transcriptionAssistPauseStore.set(null)}
                                onstop={stopAssist}
                            />
                        {/if}
                    </div>
                {/if}
                <div class="bar-group bar-exit">
                    <button
                        class="icon-btn more-btn"
                        class:active={moreMenu !== null}
                        onclick={toggleMoreMenu}
                        title={$t('transcription.moreActions')}
                        aria-label={$t('transcription.moreActions')}
                        aria-haspopup="menu"
                        aria-expanded={moreMenu !== null}
                        data-testid="transcription-more-button"
                    >
                        ⋯
                    </button>
                    <button class="danger-btn" onclick={handleAbandon} disabled={busy} title={$t('transcription.abandonTooltip')}>{$t('transcription.abandon')}</button>
                    <button class="primary-btn" onclick={handleFinish} disabled={busy} title={$t('transcription.finishTooltip')}>{$t('transcription.finish')}</button>
                </div>
            </div>

            {#if videoSource}
                <!-- Replié tant qu'aucune source n'est attachée (ADR-0082 règle 3). -->
                <!-- Beside the board the dock leaves this slot empty, and the slot folds. -->
                <div class="video-slot" class:folded={videoOnBoard} style={videoOnBoard ? '' : `height: ${videoHeight}px`}>
                    <!-- Another draft opens its own video where it was left: the player remounts. -->
                    {#key draftId}
                        <VideoDock
                            bind:this={videoPane}
                            bind:onBoard={videoOnBoard}
                            owner="transcription"
                            source={videoSource}
                            startMs={videoStart}
                            endMs={videoBounds.endMs}
                            rotation={videoRotation}
                            calibrationKey={draftId}
                            calibrationPlayer={annotated?.document?.header?.player1 ?? ''}
                            oncalibration={onCalibration}
                            onduration={(/** @type {number} */ ms) => (videoLength = { source: videoSource, ms })}
                            viewLost={boardOutOfView}
                            {markers}
                            {overlayDrift}
                            onjump={(/** @type {number} */ sec) => videoPane?.seek?.(Math.round(sec * 1000))}
                            onrotate={rotateVideo}
                            onrelocate={(/** @type {string} */ path) => relocateVideo(path)}
                            theatreTarget={$theatreStore ? $theatreTargetStore : null}
                            ontheatre={enterTheatre}
                        />
                    {/key}
                </div>
                {#if import.meta.env.DEV && $assistAvailableStore}
                    <VisionBenchExport events={$visionEventsStore} calibration={calibrationName} source={videoSource} {draftId} getVideo={() => videoPane?.videoElement?.()} />
                {/if}
                {#if !videoOnBoard}
                    <div class="video-resize" role="separator" aria-orientation="horizontal" aria-label={$t('transcription.videoResize')} onpointerdown={startVideoResize}></div>
                {/if}
            {/if}

            {#if metaOpen}
                <!-- En-tête du brouillon : rien n'y est exigé. Il remplace la saisie. -->
                <TranscriptionMetadata header={annotated?.document?.header ?? {}} apply={sendGesture} {busy} />
            {/if}
            <!-- Ordre du DOM = boîte étroite ; en large, `order` (ADR-0048 décision 5).
                 Rien ne s'intercale entre les cases du jet et le premier candidat. -->
            <div class="draft-body" class:meta-open={metaOpen}>
                {#if !metaOpen}
                    <div class="candidates-col">
                        {#if unranked && visible.length}
                            <!-- Message sur la liste, donc dans son en-tête. -->
                            <div class="list-head">
                                <span class="list-note">{$t('transcription.unranked')}</span>
                            </div>
                        {/if}
                        {#if playFree}
                            <!-- Coup hors des règles : la touche qui l'enregistre (ADR-0052). -->
                            <p class="list-note" data-testid="transcription-free-hint">{$t('transcription.freePlayHint')}</p>
                        {/if}
                        {#if visible.length}
                            {#if unranked}
                                <ol class="plain-candidates" data-testid="transcription-candidates">
                                    {#each visible as row, index (row.gen)}
                                        <li>
                                            <button
                                                class="plain-candidate"
                                                class:selected={index === keys.selected}
                                                onclick={(event) => chooseCandidate(index, event)}
                                                ondblclick={() => commitCandidate(index)}
                                                onmouseenter={() => (hoveredMove = row.move.move)}
                                                onmouseleave={() => (hoveredMove = null)}
                                            >
                                                {row.move.move}
                                            </button>
                                        </li>
                                    {/each}
                                </ol>
                            {:else}
                                <!-- Molette = `j`/`k` (décision 11). -->
                                <div class="candidates" data-testid="transcription-candidates" role="listbox" tabindex="-1" aria-label={$t('transcription.candidatesLabel')} onwheel={wheelCandidates}>
                                    <CandidateMovesTable
                                        moves={rankedMoves}
                                        selectedMove={$selectedMoveStore}
                                        onRowClick={(/** @type {any} */ move, /** @type {MouseEvent} */ event) => chooseCandidate(rankedMoves.indexOf(move), event)}
                                        onRowDblClick={(/** @type {any} */ move) => commitCandidate(rankedMoves.indexOf(move))}
                                        onRowHover={(/** @type {any} */ move) => (hoveredMove = move?.move ?? null)}
                                        showProvenance={false}
                                        baseline={null}
                                        projection="identify"
                                        {isMoney}
                                    />
                                </div>
                            {/if}
                        {/if}
                    </div>

                    <div class="palette-col" data-testid="transcription-palette">
                        <!-- Dés et gestes de videau sur une ligne, triangle dessous (décision 7). -->
                        <div class="entry-row" data-testid="transcription-dice">
                            <TranscriptionModeBadge state={modeBadge} onEnd={goToEnd} />
                            {#if !awaitingAnswer && keys.phase !== PHASE.RESIGN}
                                <!-- Cliquables : Retour arrière à la souris. -->
                                <button class="die" class:filled={keys.dice[0] > 0} onclick={clearDice} title={$t('transcription.clearDice')} aria-label={$t('transcription.clearDice')}>
                                    {dieCells[0]}
                                </button>
                                <button class="die" class:filled={keys.dice[1] > 0} onclick={clearDice} title={$t('transcription.clearDice')} aria-label={$t('transcription.clearDice')}>
                                    {dieCells[1]}
                                </button>
                            {/if}
                        </div>

                        {#if cubeRowOpen}
                            <CubeActionRow
                                canAct={canCubeAct}
                                canAnswer={canCubeAnswer}
                                canResign={canAnnounce || canCubeResign}
                                {resigning}
                                onGesture={sendCube}
                                onResign={startResign}
                                onLevel={pickResignLevel}
                                onCancelResign={abortResign}
                            />
                        {/if}
                        {#if cursorRepere !== undefined}
                            <RepereNudge at={cursorRepere} held={repereHeld} onShift={shiftRepere} onStamp={() => stampCursor(false)} onHold={toggleRepereHold} />
                        {/if}
                        <!-- The theatre covers the row above: the same choice, over it. -->
                        <ResignLevelModal open={resigning && $theatreStore} player={playerName(resigner)} onLevel={pickResignLevel} onCancel={abortResign} />

                        {#if diceEntryOpen}
                            <!-- Sous les cases du jet, jamais à leur place : le clavier reste deux fois plus rapide. -->
                            <DiceTriangle single={gameStart} onPick={pickDice} onDie={pickDie} />
                        {/if}
                    </div>
                {/if}
                <div class="transcript-col">
                    {#if lastFlags.length}
                        <!-- Incohérence marquée, jamais refusée (ADR-0044), visible sans chercher. -->
                        <p class="flag">{$t('transcription.inconsistencyPrefix')} {lastFlags.join(' · ')}</p>
                    {/if}
                    {#if assistShown}
                        <div class="assist-strip" role="group" aria-label={$t('transcription.assist.strip')} data-testid="assist-strip">
                            <span data-testid="assist-proposals">{$t('transcription.assist.proposals', { n: assistCount.proposals })}</span>
                            {#if reviewView}
                                <ReviewStop {...reviewView} />
                            {/if}
                            <button type="button" class="new-btn" onclick={() => walkDoubtful(false)} title={$t('transcription.assist.doubtfulTooltip')} data-testid="assist-doubtful">
                                {$t('transcription.assist.doubtful', { n: assistCount.doubtful })}
                            </button>
                            {#if assistCount.prior > 0}
                                <button
                                    type="button"
                                    class="new-btn"
                                    class:active={walkedReason === REASON_PRIOR}
                                    aria-pressed={walkedReason === REASON_PRIOR}
                                    onclick={() => walkDoubtful(true)}
                                    title={$t('transcription.assist.priorTooltip')}
                                    data-testid="assist-prior"
                                >
                                    {$t('transcription.assist.prior', { n: assistCount.prior })}
                                </button>
                            {/if}
                            <button
                                type="button"
                                class="new-btn"
                                onclick={() => goDoubtful(-1)}
                                title={$t('transcription.assist.prev')}
                                aria-label={$t('transcription.assist.prev')}
                                data-testid="assist-prev"
                            >
                                ◀
                            </button>
                            <button
                                type="button"
                                class="new-btn"
                                onclick={() => goDoubtful(1)}
                                title={$t('transcription.assist.next')}
                                aria-label={$t('transcription.assist.next')}
                                data-testid="assist-next"
                            >
                                ▶
                            </button>
                            {#if cursorProposal}
                                <button type="button" class="new-btn" onclick={acceptHere} data-testid="assist-accept-one">{$t('transcription.assist.acceptOne')}</button>
                                <button type="button" class="new-btn" onclick={withdrawHere} data-testid="assist-withdraw-one">{$t('transcription.assist.withdrawOne')}</button>
                            {/if}
                            {#if assistCount.proposals > assistCount.doubtful}
                                <button type="button" class="new-btn" onclick={acceptUpToHere} title={$t('transcription.assist.acceptUpToTooltip')} data-testid="assist-accept-upto">
                                    {$t('transcription.assist.acceptUpTo')}
                                </button>
                            {/if}
                            <button type="button" class="new-btn" onclick={withdrawAll} data-testid="assist-withdraw-all">{$t('transcription.assist.withdrawAll')}</button>
                        </div>
                    {/if}
                    <TranscriptView
                        bind:this={transcriptView}
                        {annotated}
                        showAssist={assistShown}
                        unverifiedFrom={assistShown ? firstUnsure(annotated) : null}
                        staleFrom={assistShown ? staleFrom : null}
                        staleOf={assistShown ? staleOf : null}
                        cursor={annotated?.cursor ?? 0}
                        players={[playerName(0), playerName(1)]}
                        {picked}
                        onSelect={(/** @type {number} */ index, /** @type {boolean | undefined} */ slot) => {
                            unpick();
                            if (slot) panelEl?.focus({ preventScroll: true });
                            else selectAction(index);
                        }}
                        onPick={pickAction}
                        onHole={selectHole}
                        onMenu={openTranscriptMenu}
                        onEditMove={commitNotation}
                        onEditEnd={() => panelEl?.focus({ preventScroll: true })}
                        onEditScore={declareScore}
                        onPostCrawford={declarePostCrawford}
                    />
                </div>
            </div>
        </div>
    {/if}
    {#if error}
        <p class="error">{error}</p>
    {/if}
    <!-- Hors de .draft : un conteneur de requêtes y fausserait la position fixe. -->
    {#if videoMenu}
        <ContextMenu x={videoMenu.x} y={videoMenu.y} items={videoMenuItems} onClose={closeVideoMenu} returnFocus={panelEl} testid="transcription-video-menu">
            {#if youtubeOpen}
                <form
                    class="video-url"
                    onsubmit={(event) => {
                        event.preventDefault();
                        submitYouTube();
                    }}
                >
                    <input
                        type="url"
                        bind:this={youtubeInput}
                        bind:value={youtubeField}
                        placeholder="https://www.youtube.com/watch?v=…"
                        aria-label={$t(youtubeMode === 'link' ? 'transcription.videoLink' : 'transcription.videoYouTube')}
                    />
                    <button class="new-btn" type="submit">{$t('transcription.videoAttach')}</button>
                </form>
            {/if}
        </ContextMenu>
    {/if}
    {#if moreMenu}
        <ContextMenu x={moreMenu.x} y={moreMenu.y} items={moreMenuItems} onClose={() => (moreMenu = null)} returnFocus={panelEl} testid="transcription-more-menu" />
    {/if}
    {#if transcriptMenu}
        <ContextMenu x={transcriptMenu.x} y={transcriptMenu.y} items={transcriptMenuItems} onClose={() => (transcriptMenu = null)} />
    {/if}
</section>

<!-- `wide` : 62 caractères alignés demandent ~409 px (décision 6). -->
<Modal open={matOpen} onclose={() => (matOpen = false)} size="wide" closeOnOverlay label={$t('transcription.matModal')}>
    <h2 class="mat-title">{$t('transcription.matModal')}</h2>
    <div class="mat-body">
        <button class="new-btn" type="button" onclick={copyMat}>{matCopied ? $t('transcript.copied') : $t('transcript.copy')}</button>
        <pre class="mat-text">{matText}</pre>
    </div>
</Modal>

<style>
    /* A drag across labels and cells would select the panel's text; only the fields
       hold text the user edits or copies. */
    .transcription-panel {
        display: flex;
        flex-direction: column;
        height: 100%;
        min-height: 0;
        outline: none;
        user-select: none;
        -webkit-user-select: none;
    }
    .transcription-panel :global(:is(input, textarea, [contenteditable])) {
        user-select: text;
        -webkit-user-select: text;
    }

    .new-btn {
        margin-left: auto;
        padding: var(--space-1) var(--space-2);
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        background: var(--color-surface);
        color: var(--color-text);
        cursor: pointer;
    }

    .new-btn:hover:not(:disabled) {
        background: var(--color-surface-alt);
    }

    .new-btn:disabled,
    .primary-btn:disabled,
    .danger-btn:disabled {
        color: var(--color-text-muted);
        cursor: default;
    }

    /* Hiérarchie (ADR-0048 décision 3) : action principale = matérialiser le Match. */
    .primary-btn,
    .danger-btn,
    .icon-btn {
        padding: var(--space-1) var(--space-2);
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        background: var(--color-surface);
        color: var(--color-text);
        cursor: pointer;
    }

    .primary-btn {
        border-color: var(--color-primary);
        color: var(--color-primary);
        font-weight: 600;
    }

    .primary-btn:hover:not(:disabled),
    .danger-btn:hover:not(:disabled),
    .icon-btn:hover:not(:disabled) {
        background: var(--color-surface-alt);
    }

    .danger-btn {
        color: var(--color-danger);
    }

    .icon-btn {
        min-width: 1.9em;
        text-align: center;
    }

    .icon-btn.active {
        border-color: var(--color-primary);
        color: var(--color-primary);
        font-weight: 600;
    }

    .create-form {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-2);
        padding: var(--space-2);
        border-bottom: 1px solid var(--color-border);
    }

    .create-form .new-btn {
        margin-left: 0;
    }

    .length-input {
        width: 4em;
        padding: var(--space-1);
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        background: var(--color-surface);
        color: var(--color-text);
    }

    .rule {
        display: inline-flex;
        align-items: center;
        gap: var(--space-1);
    }

    /* Chaîne de hauteur (ADR-0048 décision 5) : `flex: 1; min-height: 0` jusqu'en
       bas, sinon le panneau défile en bloc et saute à chaque Action. */
    .draft {
        display: flex;
        flex: 1;
        flex-direction: column;
        gap: var(--space-2);
        padding: var(--space-2);
        min-height: 0;
        container-type: inline-size;
    }

    /* Le champ d'URL s'ouvre dans le menu Vidéo, sous ses entrées. */
    .video-url {
        display: flex;
        gap: var(--space-1);
        width: min(24rem, calc(100vw / var(--ui-scale, 1) - 2 * var(--space-2)));
        padding: var(--space-1) var(--space-2) var(--space-2);
        box-sizing: border-box;
    }
    .video-url input {
        flex: 1;
        min-width: 0;
    }
    .video-url .new-btn {
        margin-left: 0;
    }
    .video-slot {
        flex: 0 1 auto;
        min-height: 5rem;
        overflow: hidden;
        /* However far the handle went, the draft below keeps room to be typed in. */
        max-height: 60%;
    }
    /* The player sits beside the board: an empty slot keeps no floor. */
    .video-slot.folded {
        min-height: 0;
    }
    .video-resize {
        flex: 0 0 auto;
        height: 6px;
        cursor: row-resize;
        background: var(--color-border);
        touch-action: none;
    }
    /* Trois groupes, chacun d'un bloc : le contexte et ses outils à gauche, la sortie
       poussée au bord droit ; l'état du brouillon cède la place (tronqué, entier au survol). */
    .draft-bar {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        column-gap: var(--space-3);
        row-gap: var(--space-1);
        flex: 0 0 auto;
    }

    .assist-strip {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-1);
        padding: var(--space-1) 0;
        font-size: var(--font-size-small);
    }

    .bar-group {
        display: flex;
        align-items: center;
        gap: var(--space-1);
        flex: 0 0 auto;
        min-width: 0;
    }

    .bar-nav {
        flex: 0 1 auto;
    }

    .bar-exit {
        flex: 1 0 auto;
        justify-content: flex-end;
    }

    /* Étroit (dock latéral) : navigation et sortie sur la première ligne, la saisie
       sur la seconde, plutôt que trois lignes ou un état écrasé. */
    @container (max-width: 640px) {
        .bar-nav,
        .bar-exit {
            flex: 1 1 auto;
        }

        .bar-entry {
            order: 3;
            flex-basis: 100%;
        }

        .menu-btn {
            max-width: 10em;
        }
    }

    .draft-bar .new-btn {
        margin-left: 0;
        white-space: nowrap;
    }

    .new-btn.active {
        border-color: var(--color-primary);
        color: var(--color-primary);
    }

    .save-state {
        min-width: 0;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        color: var(--color-text-muted);
    }

    /* Le nom d'un fichier vidéo peut être long : le bouton le tronque. */
    .menu-btn {
        display: inline-flex;
        align-items: center;
        gap: var(--space-1);
        max-width: 14em;
    }

    .menu-btn .btn-label {
        min-width: 0;
        overflow: hidden;
        text-overflow: ellipsis;
    }

    .caret {
        color: var(--color-text-muted);
    }

    .more-btn {
        font-weight: 600;
    }

    /* Étroit : les trois régions se suivent ; les points de rupture les posent
       sur une grille nommée. Contrat : les deux cases du jet et cinq candidats
       sans défilement. Le Transcript partage la rangée du triangle dès 485 px
       (triangle 211 px + Transcript 250 px) ; en dessous il serait rogné. */
    .draft-body {
        --candidates-floor: 7rem;
        display: flex;
        flex: 1;
        flex-direction: column;
        gap: var(--space-2);
        min-height: 0;
    }

    .candidates-col,
    .palette-col,
    .transcript-col {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
        min-width: 0;
        min-height: 0;
    }

    /* Le plancher de la liste : la vidéo, l'en-tête et la palette cèdent avant elle. */
    .candidates-col {
        flex: 1 1 auto;
        min-height: var(--candidates-floor);
        grid-area: candidates;
    }

    /* Sous le plancher, la palette défile seule ; la ligne du jet reste visible. */
    .palette-col {
        flex: 0 1 auto;
        overflow: auto;
        grid-area: palette;
    }

    .transcript-col {
        flex: 1 1 auto;
        grid-area: transcript;
    }

    /* Le Transcript à côté du triangle, dans le blanc qu'il laissait. */
    @container (min-width: 500px) {
        .draft-body {
            display: grid;
            grid-template-columns: max-content minmax(0, 1fr);
            grid-template-rows: minmax(var(--candidates-floor), 1fr) minmax(0, auto);
            grid-template-areas:
                'candidates candidates'
                'palette    transcript';
        }
    }

    /* Trois de front, palette sous les dés (ADR-0048 décision 5). */
    @container (min-width: 900px) {
        .draft-body {
            grid-template-columns: 220px minmax(0, 1fr) minmax(0, 1.14fr);
            grid-template-rows: minmax(0, 1fr);
            grid-template-areas: 'palette candidates transcript';
        }
    }

    /* Le formulaire a pris la saisie : le Transcript garde une bande sous lui. */
    .draft-body.meta-open {
        display: flex;
        flex: 0 1 40%;
    }

    /* Les deux dés et les quatre gestes de videau sur une ligne. */
    .entry-row {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-1);
        flex: 0 0 auto;
    }

    /* Sans largeur propre : la colonne garde celle du triangle, le badge prend le reste. */
    .entry-row :global(.mode-badge) {
        flex: 1 1 0;
        contain: inline-size;
    }

    .die {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 24px;
        height: 24px;
        padding: 0;
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        background: var(--color-surface);
        color: var(--color-text-muted);
        font-variant-numeric: tabular-nums;
        cursor: pointer;
    }

    .die:hover {
        background: var(--color-surface-alt);
    }

    .die.filled {
        color: var(--color-text);
        font-weight: 600;
    }

    .list-head {
        display: flex;
        align-items: center;
        gap: var(--space-1);
        flex: 0 0 auto;
    }

    /* Note sur la liste : ordre du générateur, ou coup hors des règles. */
    .list-note {
        margin: 0;
        color: var(--color-text-muted);
        font-size: var(--font-size-small);
    }

    /* Le seul conteneur qui défile. */
    .candidates {
        flex: 1;
        min-height: 0;
        overflow: auto;
        container-type: inline-size;
    }

    .plain-candidates {
        flex: 1;
        margin: 0;
        padding-left: var(--space-4);
        min-height: 0;
        overflow: auto;
    }

    .plain-candidate {
        padding: 0;
        border: none;
        background: none;
        color: var(--color-text);
        cursor: pointer;
    }

    .plain-candidate.selected {
        font-weight: 600;
    }

    .flag {
        margin: 0;
        flex: 0 0 auto;
        color: var(--color-danger);
        font-size: var(--font-size-small);
    }

    .stamp-cell {
        white-space: nowrap;
        color: var(--color-text-muted);
    }

    .error {
        margin: var(--space-2);
        color: var(--color-danger);
    }

    .mat-title {
        margin: 0 0 var(--space-2);
        font-size: var(--font-size-title);
    }

    .mat-body {
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
    }

    /* 62 caractères, la plus longue ligne d'un `.mat`. */
    .mat-text {
        margin: 0;
        max-height: calc(60vh / var(--ui-scale, 1));
        overflow: auto;
        font-family: var(--font-family-mono);
        font-size: var(--font-size-small);
    }
</style>
