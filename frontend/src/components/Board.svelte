<script>
    import { t, translate, language } from '../i18n';
    import { logger } from '../utils/logger.js';
    import { positionStore, matchContextStore } from '../stores/positionStore';
    import { analysisStore, selectedMoveStore } from '../stores/analysisStore';
    import { rollPreviewStore } from '../stores/mapStore.js';
    import { isResponseCubeAction } from '../utils/cubeAction.js';
    import { parseMoveNotation, mirrorPosition, boardMetrics, checkerPointAndCountAt, boardMouseToDrawing } from '../utils/boardGeometry.js';
    import { layerOf, drawStaticScene, drawDynamicScene, drawFrame, diceFrame, flightSpot, drawFlyingCheckers } from '../utils/boardScene.js';
    import { arcPoint } from '../services/duelFlight.js';
    import { defaultBoardConfig, applyPalette } from '../utils/boardConfig.js';
    import { attachBoardInteractions } from '../utils/boardInteractions.js';
    import { resetBoard, resetEvalBoard, startingBoard as startingBoardFor } from '../services/boardReset.js';
    import { onMount, onDestroy } from 'svelte';
    import Two from 'two.js';
    import { get } from 'svelte/store';
    import { statusBarModeStore, isAnyModalOpen, pipcountVisibleStore, activeTabStore } from '../stores/uiStore';
    import { subscribeBoardRedrawTriggers as subscribeSharedRedrawTriggers } from '../services/boardRedraw.js';
    import { boardOrientationStore, chooseMoverSide } from '../stores/boardOrientationStore.js';
    import { setBoardDirection } from '../services/boardDirectionSetting.js';
    import { moverSideShownStore } from '../stores/onRollSideStore.js';
    import { boardIsMirrored, labelsFlipped, screenOfModelPoint, moverSideApplies } from '../services/boardOrientation.js';
    import { searchStructureModeStore, searchOfferedCubeStore } from '../stores/searchExcludePositionStore';
    import { boardColorsStore } from '../stores/boardColorsStore';
    import { boardMarksStore } from '../stores/themeStore.js';
    import * as anki from '../services/ankiService.js';
    import { ankiDecksStore } from '../stores/ankiStore.js';
    import { quizPlayStore, quizPlayValidateStore } from '../stores/quizPlayStore.js';
    import { diceShade, orderedDice } from '../services/boardMove.js';
    import { arrowsHiddenBy } from '../services/boardMoveInput.js';
    import { screenMoves } from '../services/transcribedArrows.js';
    import { captureDoubtsStore } from '../stores/captureStore.js';
    import { transcriptionCubeRequestStore, transcriptionBoardSwapStore, transcriptionArrowsStore } from '../stores/transcriptionStore.js';
    import { resetBoardPlay } from '../services/transcriptionPlay.js';
    import ContextMenu from './ContextMenu.svelte';
    import { menuFor } from '../services/actionCatalog.js';
    import { positionContext } from '../services/positionActions.js';
    import { refreshStudied } from '../services/studyQueueService.js';
    import { onPileStore, refreshPileState, togglePile } from '../services/pileService.js';
    import { duelHoldsBoardStore, duelFlightStore } from '../stores/duelStore.js';
    import { duelBoardPress, duelBoardDrop, duelBoardContextMenu } from '../services/duelService.js';
    import DuelBoardPrompt from './DuelBoardPrompt.svelte';
    import ElsewhereSwap from './ElsewhereSwap.svelte';
    import { arkidDisplayStore, arkHighlightStore } from '../stores/arkidStore.js';
    import { arkTarget, arkLetterOfPoint, bestiaryEntry } from '../utils/arkBestiary.js';
    import { registerKeys } from '../services/keyDispatch.js';

    // Read-only mirrors of stores — always current when read inside drawing/handler functions
    let mode = $derived($statusBarModeStore);
    // No PANEL entry for the comment tab: CommentPanel is mounted by TabbedPanel per active tab.
    let showComment = $derived($activeTabStore === 'comments');
    // Préférence, surchargée pendant une question de Pions (uiStore.pipcountVisibleStore) ;
    // le redessin vient de boardRedraw.js.
    let showPipcount = $derived($pipcountVisibleStore);

    let canvasCfg = {
        aspectFactor: 0.72
    };

    // Partagée avec les diagrammes du rapport (utils/boardConfig.js) : une seule palette.
    let boardCfg = defaultBoardConfig();

    /** @typedef {import('../utils/boardGeometry.js').BoardPosition} BoardPosition */
    /** @typedef {import('../services/actionCatalog.js').MenuItem} MenuItem */
    /** @typedef {import('../utils/boardGeometry.js').BoardMetrics} BoardMetrics */
    /** @typedef {import('two.js').default['scene']} Group */

    /** @type {Two | null} */
    let two = null;
    /** @type {HTMLElement | null} */
    let canvas = null;
    let width = 0;
    let height = 0;
    // Le milieu de la moitié droite du damier, depuis le centre du conteneur : la confirmation du
    // videau d'un Duel s'y pose, là où se lancent les dés.
    let promptAnchor = $state({ dx: 0, dy: 0 });
    // The dice as drawn, from the centre of the container: the halo of a finished move follows it.
    let diceBox = $state({ dx: 0, dy: 0, w: 0, h: 0 });
    /** @type {(() => void) | null} */
    let unsubscribeBoardRedrawTriggers = null;
    /** @type {(() => void) | null} */
    let detachInteractions = null;
    let cubePosition = { x: 0, y: 0, size: 0 }; // where the cube was last drawn (hit-testing)
    let previousDice = get(positionStore).dice; // Save previous dice values

    // enterEvalMode() starts with dice [0, 0]; reset so the first die click
    // does not restore a stale previousDice.
    $effect(() => {
        if (mode === 'EVAL') {
            previousDice = [0, 0];
        }
    });

    // Read by drawBoard(); redraw is triggered by scheduleRedraw().
    let selectedMove = $derived($selectedMoveStore);

    // Redraw coalescing: several stores can dirty the board in one tick.
    // scheduleRedraw() sets a flag and requests one animation frame; by then
    // every store has settled, and drawBoard() (which re-reads them all)
    // paints once per frame.
    let redrawScheduled = false;
    /** @type {number | null} */
    let redrawFrameId = null;
    function scheduleRedraw() {
        if (redrawScheduled) return;
        redrawScheduled = true;
        redrawFrameId = requestAnimationFrame(() => {
            redrawScheduled = false;
            redrawFrameId = null;
            if (two && canvas) drawBoard();
        });
    }

    // Svelte 5 store-rule exception (CLAUDE.md): drawBoard() re-reads every
    // store whichever changed, so one grouped subscription beats an $effect
    // per store. positionStore's callback also resets the selected move on a
    // real navigation (id change) BEFORE the redraw; synchronous .subscribe()
    // makes that ordering unambiguous, an $effect's would not be.
    function subscribeBoardRedrawTriggers() {
        /** @type {number | null} */
        let previousPositionId = null;
        const unsubPosition = positionStore.subscribe(() => {
            const position = get(positionStore);
            // Only on a real navigation (id change), not on edits or analysis refresh.
            if (position.id !== previousPositionId) {
                selectedMoveStore.set(null);
                previousPositionId = position.id;
            }
            scheduleRedraw();
        });

        // Les autres déclencheurs : liste nommée et testée dans services/boardRedraw.js.
        const unsubShared = subscribeSharedRedrawTriggers(scheduleRedraw);

        return () => {
            unsubPosition();
            unsubShared();
        };
    }

    // boardCfg is a plain object read imperatively: mutate in place, then redraw.
    $effect(() => {
        applyPalette(boardCfg, $boardColorsStore);
        invalidateStaticLayer(); // triangles, bar and frame carry the palette
        if (two && canvas) scheduleRedraw();
    });

    // Les marques et leur liseré suivent le thème et le bureau, que la palette ne voit pas changer.
    $effect(() => {
        void $boardMarksStore;
        invalidateStaticLayer(); // the excluded cell is drawn there
        if (two && canvas) scheduleRedraw();
    });

    // The point labels are in the static layer; the hovered ArkID letter is drawn over the checkers.
    $effect(() => {
        void $arkidDisplayStore.labels;
        invalidateStaticLayer();
        if (two && canvas) scheduleRedraw();
    });
    $effect(() => {
        void $arkHighlightStore;
        if (two && canvas) scheduleRedraw();
    });

    // With ArkID letters on the board, a point names its animal under the pointer, in the player
    // on roll's letter as the labels give it.
    let pointTitle = $state('');
    /** @param {MouseEvent} event */
    function onBoardHover(event) {
        if ($arkidDisplayStore.labels === 'numbers' || !canvas) {
            pointTitle = '';
            return;
        }
        const { x, y } = boardMouseToDrawing(event.clientX, event.clientY, canvas.getBoundingClientRect(), width, height);
        const p = checkerPointAndCountAt(x, y, width, height, boardCfg.widthFactor, boardCfg.orientation).checkerPoint;
        if (p < 0) {
            pointTitle = '';
            return;
        }
        const n = labelsFlipped(getDisplayPosition()) ? 25 - p : p;
        const entry = bestiaryEntry(arkLetterOfPoint(n), $language);
        pointTitle = entry ? `${entry.letter.toLowerCase()}${n >= 1 && n <= 24 ? ' ' + n : ''} — ${entry.name}` : '';
    }

    // Les libellés du plateau sont peints, pas rendus par Svelte : un changement de langue les repeint.
    $effect(() => {
        void $t;
        if (two && canvas) scheduleRedraw();
    });

    let boardDescription = $derived.by(() => {
        const pos = $positionStore;
        if (!pos || !pos.board || !pos.board.points) return $t('board.label');
        let pip1 = 0;
        let pip2 = 0;
        pos.board.points.forEach((point, index) => {
            if (point.color === 0) pip1 += point.checkers * index;
            else if (point.color === 1) pip2 += point.checkers * (25 - index);
        });
        const roller = pos.player_on_roll === 0 ? $t('board.player1') : $t('board.player2');
        return $t('board.description', { pip1, pip2, roller });
    });
    function resizeBoard() {
        if (!canvas || !two) return;
        const container = /** @type {HTMLElement} */ (canvas.parentElement);
        const containerWidth = container.clientWidth;
        const containerHeight = container.clientHeight;
        const heightFromWidth = containerWidth * canvasCfg.aspectFactor;
        if (heightFromWidth <= containerHeight) {
            width = containerWidth;
            height = heightFromWidth;
        } else {
            height = containerHeight;
            width = containerHeight / canvasCfg.aspectFactor;
        }
        two.width = width;
        two.height = height;
        two.renderer.setSize(width, height);
        invalidateStaticLayer(); // every coordinate depends on the size
        // Measure synchronously, repaint coalesced (a resize burst paints once per frame).
        scheduleRedraw();
    }

    function startingBoard() {
        startingBoardFor(mode);
    }

    function logCanvasSize() {
        if (!canvas || !two) return;
        const actualWidth = canvas.clientWidth;
        const actualHeight = canvas.clientHeight;
        logger.log('Actual canvas width: ', actualWidth, 'Actual canvas height: ', actualHeight);
        logger.log('Two.js width: ', two.width, 'Two.js height: ', two.height);
    }

    // A side chosen by hand holds for the session, over a pasted position's source orientation
    // too, until the paste-orientation setting changes (moverSideShownStore).
    /** @param {'bottom' | 'top'} side */
    function setMoverSide(side) {
        if (!moverSideApplies({ mode, matchContext: get(matchContextStore) })) return;
        chooseMoverSide(side);
    }

    /** @returns {MenuItem[]} */
    function orientationItems() {
        if (!moverSideApplies({ mode, matchContext: get(matchContextStore) })) return [];
        const mover = get(moverSideShownStore);
        const trays = get(boardOrientationStore);
        return [
            { label: $t('board.menu.moverTop'), shortcut: 'Ctrl+↑', disabled: mover === 'top', onClick: () => setMoverSide('top'), separatorBefore: true },
            { label: $t('board.menu.moverBottom'), shortcut: 'Ctrl+↓', disabled: mover === 'bottom', onClick: () => setMoverSide('bottom') },
            { label: $t('board.menu.bearoffLeft'), shortcut: 'Ctrl+←', disabled: trays === 'left', onClick: () => setBoardDirection('left') },
            { label: $t('board.menu.bearoffRight'), shortcut: 'Ctrl+→', disabled: trays === 'right', onClick: () => setBoardDirection('right') }
        ];
    }

    /** @type {(() => void)[]} */
    let unregisterKeys = [];

    /** @param {KeyboardEvent} event */
    function handleOrientationChange(event) {
        const isAnyModalOpenVal = get(isAnyModalOpen);
        if (isAnyModalOpenVal || showComment) return; // Disable orientation change when any modal or comment panel is open
        if (event.ctrlKey && event.key === 'ArrowLeft') {
            setBoardDirection('left');
        } else if (event.ctrlKey && event.key === 'ArrowRight') {
            setBoardDirection('right');
        } else if (event.ctrlKey && (event.key === 'ArrowUp' || event.key === 'ArrowDown')) {
            setMoverSide(event.key === 'ArrowUp' ? 'top' : 'bottom');
        }
    }

    /** @param {KeyboardEvent} event */
    function handleKeyDown(event) {
        if (mode !== 'EDIT' && mode !== 'EVAL') return;

        if (event.key === 'Backspace' && document.activeElement?.tagName !== 'INPUT' && document.activeElement?.tagName !== 'TEXTAREA') {
            event.preventDefault();
            if (mode === 'EVAL') resetEvalBoard();
            else resetBoard();
        }
    }

    onMount(() => {
        const element = /** @type {HTMLElement} */ (document.getElementById('backgammon-board'));
        canvas = element;
        const container = /** @type {HTMLElement} */ (element.parentElement);
        const params = { width: window.innerWidth, height: window.innerHeight };
        const surface = new Two(params).appendTo(element);
        two = surface;

        const containerWidth = container.clientWidth;
        const containerHeight = container.clientHeight;
        const heightFromWidth = containerWidth * canvasCfg.aspectFactor;
        if (heightFromWidth <= containerHeight) {
            width = containerWidth;
            height = heightFromWidth;
        } else {
            height = containerHeight;
            width = containerHeight / canvasCfg.aspectFactor;
        }
        surface.width = width;
        surface.height = height;
        surface.renderer.setSize(width, height);

        // boardInteractions.js reads live state through getters: no re-attach on redraw.
        detachInteractions = attachBoardInteractions(element, {
            getMode: () => mode,
            getSize: () => ({ width, height }),
            cfg: boardCfg,
            getCubeBox: () => cubePosition,
            stores: {
                position: positionStore,
                structureMode: searchStructureModeStore,
                activeTab: activeTabStore,
                offeredCube: searchOfferedCubeStore,
                anyModalOpen: isAnyModalOpen,
                quizPlay: quizPlayStore,
                // Non nul : le coup armé suit la grammaire d'ADR-0086.
                quizPlayValidate: quizPlayValidateStore,
                // Transcription : le plateau pose la demande, le panneau décide.
                transcriptionCube: transcriptionCubeRequestStore
            },
            // Plateau retourné : point cliqué → point du modèle, 25 - p.
            quizDisplayMirrored: () => displayMirrored(),
            // Côté de sortie du camp au trait : 0 en bas, 1 en haut (en
            // transcription le joueur 2 sort par le haut).
            quizBearoffSide: () => getDisplayPosition().player_on_roll,
            getPreviousDice: () => previousDice,
            setPreviousDice: (/** @type {number[]} */ dice) => (previousDice = dice),
            openContextMenu,
            displayRoller: () => getDisplayPosition().player_on_roll,
            togglePile,
            container,
            // Un Duel tient le plateau : chaque clic est le sien (services/duelBoard.js).
            duel: {
                holds: () => get(duelHoldsBoardStore),
                press: duelBoardPress,
                drop: duelBoardDrop,
                context: duelBoardContextMenu
            },
            logger
        });
        // No direct drawBoard(): the subscriptions fire synchronously and
        // schedule the first paint; drawing here too would build it twice.
        window.addEventListener('resize', resizeBoard);
        unregisterKeys = [registerKeys('boardOrientation', handleOrientationChange), registerKeys('boardEdit', handleKeyDown)];

        unsubscribeBoardRedrawTriggers = subscribeBoardRedrawTriggers();

        logCanvasSize();
        window.addEventListener('resize', logCanvasSize);
    });

    onDestroy(() => {
        if (detachInteractions) detachInteractions();
        window.removeEventListener('resize', resizeBoard);
        window.removeEventListener('resize', logCanvasSize);
        for (const unregister of unregisterKeys) unregister();
        if (unsubscribeBoardRedrawTriggers) unsubscribeBoardRedrawTriggers();
        // Cancel a pending rAF so drawBoard() never hits a detached two.js.
        if (redrawFrameId !== null) cancelAnimationFrame(redrawFrameId);
    });

    // Board context menu; gating (EDIT/EVAL only outside the frame, never over a modal) is
    // boardInteractions.js's.
    /** @type {{ x: number, y: number, items: MenuItem[] } | null} */
    let boardMenu = $state(null);

    /** @param {{ x: number, y: number }} at client coordinates */
    function openContextMenu({ x, y }) {
        // A Duel opens no menu on the board: its gestures are in the panel's strip.
        if (get(duelHoldsBoardStore)) return;
        /** @type {MenuItem[]} */
        const items = [];
        // EDIT and EVAL: the two resets come first; the right button edits the board elsewhere.
        if (mode === 'EDIT' || mode === 'EVAL') {
            items.push(
                { label: $t('board.menu.clearPosition'), onClick: () => (mode === 'EVAL' ? resetEvalBoard() : resetBoard()) },
                { label: $t('board.menu.startingPosition'), onClick: () => startingBoard() }
            );
        }
        // A play in progress (quiz, Transcription): its reset clears the play, not the position.
        // Under ADR-0086's grammar the right click on the board takes the play back instead.
        if (get(quizPlayStore) && !get(quizPlayValidateStore)) {
            items.push({
                label: $t('training.resetPlay'),
                onClick: () => quizPlayStore.update((s) => (s ? resetBoardPlay(s, get(positionStore)) : s))
            });
        }
        // The evaluations read the position as displayed (possibly mirrored), not the stored record.
        // The orientation comes last, where Ctrl+Up / Ctrl+Down act; the current side is disabled.
        const build = () => {
            const actions = menuFor('position', positionContext({ displayPosition: getDisplayPosition }), $t);
            if (items.length > 0 && actions.length > 0) actions[0] = { ...actions[0], separatorBefore: true };
            return [...items, ...actions, ...orientationItems()];
        };
        boardMenu = { x, y, items: build() };

        // Decks load only once the Anki tab is visited: fetch here, non-blocking,
        // and rebuild the menu when they arrive.
        const position = get(positionStore);
        if (position?.id) {
            refreshStudied(position.id).then(() => {
                if (boardMenu?.x === x && boardMenu?.y === y) boardMenu = { ...boardMenu, items: build() };
            });
        }
        if (position?.id && get(ankiDecksStore).length === 0) {
            anki.loadDecks()
                .then(() => {
                    if (boardMenu?.x !== x || boardMenu?.y !== y) return; // menu closed/reopened meanwhile
                    if (get(ankiDecksStore).length > 0) boardMenu = { ...boardMenu, items: build() };
                })
                .catch((err) => logger.error('Failed to load Anki decks for the board context menu:', err));
        }
    }

    // Le sens du plateau est décidé une fois (services/boardOrientation.js) pour
    // les pions, les clics et les flèches.
    /** @param {BoardPosition} position */
    function displayIsMirrored(position) {
        return boardIsMirrored({
            mode,
            position,
            matchContext: get(matchContextStore),
            transcriptionSwap: get(transcriptionBoardSwapStore),
            moverOnTop: get(moverSideShownStore) === 'top'
        });
    }

    // La position telle qu'elle est DESSINÉE.
    function getDisplayPosition() {
        const stored = get(positionStore);
        // Quiz : seul le damier suit le coup en cours ; le reste vient de la position.
        const play = get(quizPlayStore);
        let position = play ? { ...stored, board: play.board } : stored;
        // Le coup du Bot en vol : le damier sous ses pions, qui sont dessinés par-dessus.
        const flight = duelFlight();
        if (flight) position = { ...position, board: flight.board };
        // Grammaire d'ADR-0086 : le jet du coup, dans l'ordre que le joueur a choisi (le dé de
        // gauche est celui qu'un clic joue).
        if (play && get(quizPlayValidateStore)) position = { ...position, dice: orderedDice(play.rolled ?? position.dice, !!play.swapped) };
        // La carte des jets : le jet choisi, pas encore joué, posé sur la position d'avant.
        const preview = rollPreview();
        if (preview) position = { ...position, dice: preview.dice };
        return displayIsMirrored(position) ? mirrorPosition(position) : position;
    }

    // Le miroir en vigueur ; le coup en cours n'y entre pas.
    function displayMirrored() {
        return displayIsMirrored(get(positionStore));
    }

    // Points numérotés depuis le camp du joueur 2 ? Distinct du miroir : en
    // transcription le joueur 1 reste en bas, on renumérote sans retourner.
    /** @param {BoardPosition} displayPosition */
    function isPlayer2Perspective(displayPosition) {
        return labelsFlipped(displayPosition);
    }

    // Take/pass decision: the offered cube is drawn mid-board. Signalled by the
    // played cube action (match move, else analysis); in EDIT only for an
    // explicit take/pass search, never from stale analysis.
    /** @param {BoardPosition} position */
    function isOfferedCube(position) {
        if (position.decision_type !== 1) return false;
        if (mode === 'EDIT') return get(searchOfferedCubeStore) === true;
        const matchCtx = get(matchContextStore);
        if (matchCtx && matchCtx.isMatchMode && matchCtx.movePositions.length > 0) {
            const mp = /** @type {{ cube_action?: string } | undefined} */ (matchCtx.movePositions[matchCtx.currentIndex]);
            return !!mp && isResponseCubeAction(mp.cube_action);
        }
        const ana = get(analysisStore);
        /** @type {string[]} */
        const acts = (ana && ana.playedCubeActions) || [];
        return acts.some(isResponseCubeAction);
    }

    // Les dés joués, grisés, pour tout coup armé selon la grammaire d'ADR-0086 (demi-voile d'un
    // double, dés gris d'un coup achevé). Le miroir ne change pas les dés.
    /** @param {BoardPosition} position */
    function playedDice(position) {
        const play = get(quizPlayStore);
        if (play && get(quizPlayValidateStore)) return diceShade(play, position.dice);
        return null;
    }

    // Flèches : la notation est dans la numérotation du camp au trait, donc
    // `flip` (joueur dessiné en haut), pas `mirrored` — ils divergent en transcription.
    // En transcription, ce sont celles de transcriptionArrowsStore — le coup écrit, pas la ligne
    // surlignée de la liste — et le coup saisi au plateau les retire dès son premier pas.
    /**
     * @param {boolean} flipped
     * @returns {{ moves: import('../utils/boardGeometry.js').StepMove[], tone: import('../utils/boardScene.js').ArrowTone }}
     */
    function selectedMoveArrows(flipped) {
        if (mode === 'TRANSCRIBE') {
            if (arrowsHiddenBy(get(quizPlayStore))) return { moves: [], tone: 'record' };
            const arrows = get(transcriptionArrowsStore);
            return { moves: screenMoves(arrows?.moves ?? [], flipped), tone: arrows?.tone ?? 'record' };
        }
        const preview = rollPreview();
        if (preview) return { moves: screenMoves(parseMoveNotation(preview.move), flipped), tone: 'candidate' };
        return { moves: screenMoves(parseMoveNotation(selectedMove), flipped), tone: 'candidate' };
    }

    // Le rejeu du Bot n'existe que sur le plateau d'un Duel.
    function duelFlight() {
        return mode === 'DUEL' ? get(duelFlightStore) : null;
    }

    /**
     * Les pions du Bot en vol, placés à l'écran le long de leur saut ; le miroir change leurs
     * points et leurs couleurs. Un pion frappé vole plus bas : il ne passe pas au-dessus du jeu.
     * @param {BoardMetrics} geom
     * @param {boolean} mirrored
     */
    function flyingCheckers(geom, mirrored) {
        const flight = duelFlight();
        if (!flight) return [];
        /** @param {{ point: number, slot: number }} spot */
        const screen = (spot) => ({ point: spot.point < 0 ? spot.point : screenOfModelPoint(spot.point, mirrored), slot: spot.slot });
        return flight.movers.flatMap((mover) => {
            const color = mirrored ? 1 - mover.color : mover.color;
            const a = flightSpot(geom, boardCfg, screen(mover.from), color);
            const b = flightSpot(geom, boardCfg, screen(mover.to), color);
            if (!a || !b) return [];
            const lift = geom.checkerSize * (mover.hit ? 0.3 : 0.7);
            return [{ color, at: arcPoint(a, b, mover.progress, lift, geom.originY) }];
        });
    }

    // Le jet de la carte des jets n'existe que sur le plateau de l'évaluation.
    function rollPreview() {
        return mode === 'EVAL' ? get(rollPreviewStore) : null;
    }

    // Les doutes ne survivent pas à EDIT : la lecture n'y est qu'une proposition.
    $effect(() => {
        if ($statusBarModeStore !== 'EDIT' && get(captureDoubtsStore).length > 0) captureDoubtsStore.set([]);
    });

    // Les doutes d'une lecture de capture : numérotation ABSOLUE, donc `mirrored`.
    /**
     * @param {boolean} mirrored
     * @returns {{ points: number[], cube: boolean } | null}
     */
    function captureDoubts(mirrored) {
        if (mode !== 'EDIT') return null;
        const doubts = get(captureDoubtsStore);
        if (doubts.length === 0) return null;
        const points = doubts.filter((d) => (d.field === 'point' || d.field === 'bar') && d.point !== undefined).map((d) => screenOfModelPoint(d.point ?? 0, mirrored));
        return { points, cube: doubts.some((d) => d.field === 'cube') };
    }

    // Static layer (triangles, labels, bar, outline) is rebuilt only on size,
    // orientation, palette or numbering change; scheduleRedraw() refills only
    // the dynamic group. Board.redraw.test.js counts two.clear() as a static
    // rebuild and two.update() as a paint.
    /** @type {Group | null} */
    let staticLayer = null; // triangles, labels, bar — null = must be rebuilt
    /** @type {Group | null} */
    let dynamicLayer = null; // emptied and refilled on every redraw
    /** @type {boolean | null} */
    let staticFlip = null; // the label side staticLayer was built for
    let staticLabels = ''; // the label kind staticLayer was built for
    let staticSide = ''; // the bearoff side staticLayer was built for

    function invalidateStaticLayer() {
        staticLayer = null;
    }

    /**
     * @param {Two} surface
     * @param {BoardMetrics} geom
     * @param {boolean} flip
     * @returns {Group}
     */
    function rebuildStaticLayers(surface, geom, flip) {
        surface.clear();
        const fixed = surface.makeGroup();
        const dynamic = surface.makeGroup();
        const frameLayer = surface.makeGroup(); // above the checkers so the outline keeps its linewidth
        staticLabels = get(arkidDisplayStore).labels;
        drawStaticScene(layerOf(surface, fixed), geom, boardCfg, flip, staticLabels);
        drawFrame(layerOf(surface, frameLayer), geom, boardCfg);
        staticLayer = fixed;
        dynamicLayer = dynamic;
        staticFlip = flip;
        staticSide = boardCfg.orientation;
        return dynamic;
    }

    /** @type {import('../utils/boardScene.js').SceneText} */
    const sceneText = (key, params) => translate(`board.scene.${key}`, params);

    export function drawBoard() {
        if (!two) return; // Safety check
        // Labels and bearoff tray move with the direction of play, whoever changes it.
        boardCfg.orientation = get(boardOrientationStore);

        const geom = boardMetrics(width, height, boardCfg.widthFactor);
        const position = getDisplayPosition();
        const dx = geom.originX + geom.boardWidth / 4 - width / 2;
        const dy = geom.originY - height / 2;
        if (dx !== promptAnchor.dx || dy !== promptAnchor.dy) promptAnchor = { dx, dy };
        const frame = diceFrame(geom, boardCfg, position.player_on_roll);
        const box = { dx: frame.cx - width / 2, dy: frame.cy - height / 2, w: frame.w, h: frame.h };
        if (box.dx !== diceBox.dx || box.dy !== diceBox.dy || box.w !== diceBox.w || box.h !== diceBox.h) diceBox = box;
        // `mirrored` convertit un point absolu, `flip` un point de notation (boardOrientation.js).
        const flip = isPlayer2Perspective(position);
        logger.log('drawBoard', width, height, 'decision_type:', position.decision_type);

        const dynamic =
            !staticLayer || !dynamicLayer || staticFlip !== flip || staticLabels !== get(arkidDisplayStore).labels || staticSide !== boardCfg.orientation
                ? rebuildStaticLayers(two, geom, flip)
                : dynamicLayer;
        const hovered = get(arkHighlightStore);
        dynamic.remove(dynamic.children);
        cubePosition = drawDynamicScene(layerOf(two, dynamic), geom, boardCfg, position, {
            text: sceneText,
            offeredCube: isOfferedCube(position),
            showPipcount,
            arrows: selectedMoveArrows(flip),
            doubts: captureDoubts(displayIsMirrored(position)),
            diceUsed: playedDice(position),
            highlight: hovered ? arkTarget(hovered, flip) : null
        });
        const mirrored = displayMirrored();
        drawFlyingCheckers(layerOf(two, dynamic), geom, boardCfg, flyingCheckers(geom, mirrored));

        two.update();
    }

    // The Pile marker follows the position on the board, edits of a draft included.
    $effect(() => {
        void $positionStore;
        refreshPileState();
    });
</script>

<div class="canvas-container">
    <div id="backgammon-board" class="full-size-board" role="img" aria-label={boardDescription} title={pointTitle || undefined} onmousemove={onBoardHover} onmouseleave={() => (pointTitle = '')}></div>
    {#if $onPileStore}
        <span class="pile-badge" title={$t('board.onPile')} aria-label={$t('board.onPile')}>
            <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" width="20" height="20" aria-hidden="true">
                <path d="M17.593 3.322c1.1.128 1.907 1.077 1.907 2.185V21L12 17.25 4.5 21V5.507c0-1.108.806-2.057 1.907-2.185a48.507 48.507 0 0 1 11.186 0Z" />
            </svg>
        </span>
    {/if}
    {#if $duelHoldsBoardStore}
        <DuelBoardPrompt anchor={promptAnchor} dice={diceBox} />
    {/if}
    <ElsewhereSwap />
    {#if boardMenu}
        <ContextMenu x={boardMenu.x} y={boardMenu.y} items={boardMenu.items} onClose={() => (boardMenu = null)} />
    {/if}
</div>

<style>
    .pile-badge {
        position: absolute;
        top: 6px;
        right: 6px;
        color: var(--color-primary);
        pointer-events: none;
    }

    .canvas-container {
        position: relative;
        width: 100%;
        height: 100%;
        display: flex;
        justify-content: center;
        align-items: center;
        margin: 0;
        padding: 0;
        overflow: hidden;
    }

    #backgammon-board {
        max-width: 100%;
        max-height: 100%;
        box-sizing: border-box;
        padding: 0;
        margin: 0;
        user-select: none;
    }
</style>
