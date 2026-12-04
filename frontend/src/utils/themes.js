// Les thèmes nommés : des DONNÉES appliquées aux variables CSS de `:root` et à la palette du
// plateau, pour que la liste des jetons ne soit écrite qu'une fois. Un thème propose aussi une
// palette de plateau (une interface sombre autour d'un plateau clair n'est qu'une moitié de
// thème), mais l'onglet Couleurs garde le dernier mot (ADR-0031, ADR-0038). Les jetons sont
// nommés par RÔLE, pas par teinte : un composant demande « le texte discret », jamais « le gris »,
// pour qu'un thème change une teinte sans toucher aux composants.

/** Émis sur `document` quand les jetons d'un thème viennent d'être écrits : ce que lit un canvas. */
export const THEME_EVENT = 'blunderdb:theme';

/** L'identifiant du thème qui suit le système. */
export const THEME_SYSTEM = 'system';

/**
 * Les jetons de couleur de l'interface, EXACTEMENT ceux que `tokens.css` déclare sous `:root`
 * (ADR-0031) : un jeton oublié garderait la valeur du thème précédent.
 */
export const UI_COLOR_TOKENS = [
    '--color-page',
    '--color-chrome',
    '--color-surface',
    '--color-surface-alt',
    '--color-selection',
    '--color-played',
    '--color-cube-row',
    '--color-text',
    '--color-text-muted',
    '--color-icon',
    '--color-border',
    '--color-control-border',
    '--color-primary',
    '--color-on-primary',
    '--color-focus',
    '--color-danger',
    '--color-on-danger',
    '--color-exclude',
    '--color-warning',
    '--color-success',
    '--color-better',
    '--color-worse',
    '--color-player1',
    '--color-player2',
    '--color-series-2',
    '--color-series-3',
    '--grade-1',
    '--grade-2',
    '--grade-3',
    '--grade-4',
    '--grade-5',
    '--grade-6',
    '--color-mark',
    '--color-on-mark',
    '--color-overlay',
    '--shadow-elevated',
    '--map-better',
    '--map-worse',
    '--map-neutral',
    '--map-play-1',
    '--map-play-2',
    '--map-play-3',
    '--map-play-other',
    '--color-on-map',
    '--color-tooltip',
    '--color-tooltip-border',
    '--shadow-tooltip',
    '--group-text',
    ...[1, 2, 3, 4, 5, 6].map((n) => `--group-color-${n}`),
    ...[0, 1, 2, 3, 4, 5].map((n) => `--td-event-${n}`)
];

/**
 * Les flèches d'un coup sur le plateau. Une seule luminance pour toutes (≈ 0,2) : c'est celle qui
 * tient 3:1 à la fois contre un pion noir et contre un pion blanc, et donc sur tous les plateaux,
 * clairs ou sombres. Aucune couleur ne tient 3:1 aussi contre les flèches claires ET sombres du
 * plateau : un liseré (`halo`) de l'encre opposée au plateau leur donne un bord partout. Les teintes
 * sont celles d'Okabe-Ito (vermillon, bleu, gris), distinctes pour un daltonien ; l'illégal est en
 * plus pointillé et cerclé, jamais signalé par sa seule couleur.
 */
const ARROW_TONES = {
    candidate: 'rgba(224, 96, 58, 0.9)',
    record: 'rgba(136, 136, 136, 0.9)',
    engine: 'rgba(74, 136, 224, 0.9)',
    illegal: 'rgba(232, 72, 130, 0.95)'
};
/**
 * Le reste de ce qui se dessine SUR le plateau suit la même règle de luminance et le même liseré :
 * `mark` (le halo des dés à valider, toute surbrillance de sélection, de
 * destination ou de glisser), `doubt` (ce qu'une lecture de capture n'a pas tranché), `exclude`
 * (la case interdite d'une structure « Sauf »). Vert bleuté pour `mark` : ni le bleu de l'analyse
 * ni le vermillon d'un candidat.
 */
/** Sur un plateau clair, le liseré est sombre. */
const MARKS_ON_LIGHT = Object.freeze({ ...ARROW_TONES, halo: '#141414', mark: '#009e73', doubt: '#e69f00', exclude: '#d94fd6' });
/** Sur un plateau sombre, le liseré est clair. */
const MARKS_ON_DARK = Object.freeze({ ...ARROW_TONES, halo: '#ffffff', mark: '#00916a', doubt: '#b87a00', exclude: '#b335b2' });
/**
 * Sur un plateau de luminance moyenne, des flèches de luminance ≈ 0,2 se fondent dans le tapis et
 * ses pointes : leur remplissage passe au foncé opaque (mêmes teintes, ≈ 2:1 et plus contre le
 * tapis) et le liseré au blanc, qui tient 3:1 contre le tapis et 6:1 contre la pointe foncée.
 * L'illégal reste un rose framboise, plus foncé lui aussi, que sa teinte sépare du vermillon du
 * candidat comme du magenta de la case exclue. Les autres marques sont celles du liseré blanc.
 */
const MARKS_ON_MID = Object.freeze({
    ...MARKS_ON_DARK,
    candidate: '#a8381a',
    record: '#3d3d3d',
    engine: '#2c5aa8',
    illegal: '#a3245c'
});

/** Les jeux de marques, par clarté du plateau affiché (`boardTone`). */
const MARK_SETS = Object.freeze({ light: MARKS_ON_LIGHT, mid: MARKS_ON_MID, dark: MARKS_ON_DARK });

/** Les marques exposées aussi en CSS, pour ce qui se pose sur le plateau en HTML (halo des dés). */
const MARK_TOKENS = { '--board-mark': 'mark', '--board-mark-halo': 'halo', '--board-doubt': 'doubt', '--board-exclude': 'exclude' };

/**
 * `scheme` est le `color-scheme` déclaré sous ce thème : c'est lui qui fait peindre les contrôles
 * natifs en clair ou en sombre. Il suit la clarté de `--color-surface` (themes.test.js).
 *
 * @typedef {{candidate: string, record: string, engine: string, illegal: string, halo: string, mark: string, doubt: string, exclude: string}} BoardMarks
 * @typedef {{scheme: 'light' | 'dark', ui: Record<string, string>, board: Record<string, string>, marks: BoardMarks}} Theme
 */

/** @type {Record<string, Theme>} */
export const THEMES = {
    // Référence. L'identifiant `light` est la clé persistée depuis le premier thème : il ne change
    // pas avec le libellé. C'est aussi ce que tokens.css déclare avant tout script.
    light: {
        scheme: 'light',
        ui: {
            '--color-page': '#f7f0e6',
            '--color-chrome': '#f5f5f5',
            '--color-surface': '#ffffff',
            '--color-surface-alt': '#f7f7f7',
            '--color-selection': '#fdf3e1',
            '--color-played': '#d9e8da',
            '--color-cube-row': '#cdc5e6',
            '--color-text': '#333333',
            '--color-text-muted': '#666666',
            '--color-icon': '#444444',
            '--color-border': '#cccccc',
            '--color-control-border': '#8a8a8a',
            '--color-primary': '#1976d2',
            '--color-on-primary': '#ffffff',
            '--color-focus': '#1976d2',
            '--color-danger': '#b3261e',
            '--color-on-danger': '#ffffff',
            '--color-exclude': '#822b81',
            '--color-warning': '#8a5a00',
            '--color-success': '#2e7d32',
            '--color-better': '#1565c0',
            '--color-worse': '#b4500a',
            '--color-player1': '#1565c0',
            '--color-player2': '#b4500a',
            '--color-series-2': '#e65100',
            '--color-series-3': '#2e7d32',
            '--grade-1': '#2e7d32',
            '--grade-2': '#64a032',
            '--grade-3': '#c8a01e',
            '--grade-4': '#e67814',
            '--grade-5': '#c83c1e',
            '--grade-6': '#b71c1c',
            '--color-mark': '#ffd54a',
            '--color-on-mark': '#000000',
            '--color-overlay': 'rgba(0, 0, 0, 0.5)',
            '--shadow-elevated': '0 4px 16px rgba(0, 0, 0, 0.25)',
            '--map-better': '#4f8fd6',
            '--map-worse': '#e08a52',
            '--map-neutral': '#d6d6d6',
            '--map-play-1': '#9ec5f0',
            '--map-play-2': '#f6c48f',
            '--map-play-3': '#a8d8a0',
            '--map-play-other': '#d3b4ea',
            '--color-on-map': '#000000',
            '--color-tooltip': '#ffffff',
            '--color-tooltip-border': '#8a8a8a',
            '--shadow-tooltip': '0 2px 6px rgba(0, 0, 0, 0.15)',
            '--group-text': '#ffffff',
            '--group-color-1': '#3b6ea8',
            '--group-color-2': '#9a5422',
            '--group-color-3': '#2f7349',
            '--group-color-4': '#8a4f9e',
            '--group-color-5': '#a83b5c',
            '--group-color-6': '#6b7a2e',
            '--td-event-0': '#1976d2',
            '--td-event-1': '#c2571a',
            '--td-event-2': '#2e7d32',
            '--td-event-3': '#7b3fa0',
            '--td-event-4': '#b0306a',
            '--td-event-5': '#8a6d00'
        },
        board: {
            background: '#f0f0f0',
            border: '#333333',
            point1: '#d9d9d9',
            point2: '#a6a6a6',
            checker1: '#333333',
            checker2: '#ffffff',
            dice: '#ffffff',
            diceDot: '#000000',
            cube: '#ffffff',
            bar: '#f0f0f0',
            outline: '#333333'
        },
        marks: MARKS_ON_LIGHT
    },

    // Crème léger : la Référence, adoucie ; un plateau presque blanc dans une page crème.
    cream: {
        scheme: 'light',
        ui: {
            '--color-page': '#f8f4ee',
            '--color-chrome': '#f5f5f4',
            '--color-surface': '#ffffff',
            '--color-surface-alt': '#f6f6f6',
            '--color-selection': '#fbf0dc',
            '--color-played': '#d5e5d6',
            '--color-cube-row': '#cbc3e3',
            '--color-text': '#333333',
            '--color-text-muted': '#646464',
            '--color-icon': '#4a4a4a',
            '--color-border': '#dedcd8',
            '--color-control-border': '#8c8984',
            '--color-primary': '#1f6fb5',
            '--color-on-primary': '#ffffff',
            '--color-focus': '#1f6fb5',
            '--color-danger': '#b3261e',
            '--color-on-danger': '#ffffff',
            '--color-exclude': '#822b81',
            '--color-warning': '#8a5a00',
            '--color-success': '#2e7d32',
            '--color-better': '#1565c0',
            '--color-worse': '#b4500a',
            '--color-player1': '#1565c0',
            '--color-player2': '#b4500a',
            '--color-series-2': '#e65100',
            '--color-series-3': '#2e7d32',
            '--grade-1': '#2e7d32',
            '--grade-2': '#64a032',
            '--grade-3': '#c8a01e',
            '--grade-4': '#e67814',
            '--grade-5': '#c83c1e',
            '--grade-6': '#b71c1c',
            '--color-mark': '#ffd54a',
            '--color-on-mark': '#000000',
            '--color-overlay': 'rgba(40, 30, 15, 0.45)',
            '--shadow-elevated': '0 4px 16px rgba(60, 45, 20, 0.22)',
            '--map-better': '#4f8fd6',
            '--map-worse': '#e08a52',
            '--map-neutral': '#dedcd8',
            '--map-play-1': '#b3ddd2',
            '--map-play-2': '#9a8fc9',
            '--map-play-3': '#d6b263',
            '--map-play-other': '#e2e2e2',
            '--color-on-map': '#000000',
            '--color-tooltip': '#ffffff',
            '--color-tooltip-border': '#8c8984',
            '--shadow-tooltip': '0 2px 6px rgba(0, 0, 0, 0.15)',
            '--group-text': '#ffffff',
            '--group-color-1': '#3b6ea8',
            '--group-color-2': '#9a5422',
            '--group-color-3': '#2f7349',
            '--group-color-4': '#8a4f9e',
            '--group-color-5': '#a83b5c',
            '--group-color-6': '#6b7a2e',
            '--td-event-0': '#1976d2',
            '--td-event-1': '#c2571a',
            '--td-event-2': '#2e7d32',
            '--td-event-3': '#7b3fa0',
            '--td-event-4': '#b0306a',
            '--td-event-5': '#8a6d00'
        },
        board: {
            background: '#fdfcfa',
            border: '#333333',
            point1: '#d4d4d4',
            point2: '#a3a3a3',
            checker1: '#333333',
            checker2: '#ffffff',
            dice: '#ffffff',
            diceDot: '#222222',
            cube: '#ffffff',
            bar: '#fdfcfa',
            outline: '#333333'
        },
        marks: MARKS_ON_LIGHT
    },

    // Sobre : des gris bleutés, un seul accent.
    sober: {
        scheme: 'light',
        ui: {
            '--color-page': '#eef2f7',
            '--color-chrome': '#f6f8fb',
            '--color-surface': '#ffffff',
            '--color-surface-alt': '#f4f7fa',
            '--color-selection': '#e3ecf7',
            '--color-played': '#d1dfd6',
            '--color-cube-row': '#cbc1e2',
            '--color-text': '#26303b',
            '--color-text-muted': '#5a6776',
            '--color-icon': '#46525f',
            '--color-border': '#d8dfe8',
            '--color-control-border': '#7d8898',
            '--color-primary': '#2f62a3',
            '--color-on-primary': '#ffffff',
            '--color-focus': '#2f62a3',
            '--color-danger': '#a8322a',
            '--color-on-danger': '#ffffff',
            '--color-exclude': '#822b81',
            '--color-warning': '#7d5a10',
            '--color-success': '#2f6f45',
            '--color-better': '#2f62a3',
            '--color-worse': '#ad5612',
            '--color-player1': '#2f62a3',
            '--color-player2': '#ad5612',
            '--color-series-2': '#ad5612',
            '--color-series-3': '#2f6f45',
            '--grade-1': '#2e7d32',
            '--grade-2': '#64a032',
            '--grade-3': '#c8a01e',
            '--grade-4': '#e67814',
            '--grade-5': '#c83c1e',
            '--grade-6': '#b71c1c',
            '--color-mark': '#f5d77a',
            '--color-on-mark': '#000000',
            '--color-overlay': 'rgba(15, 25, 40, 0.45)',
            '--shadow-elevated': '0 4px 16px rgba(20, 40, 70, 0.2)',
            '--map-better': '#5a86bf',
            '--map-worse': '#d08850',
            '--map-neutral': '#dfe5ec',
            '--map-play-1': '#b0d9d4',
            '--map-play-2': '#998fc6',
            '--map-play-3': '#d3b46e',
            '--map-play-other': '#dfe5ec',
            '--color-on-map': '#000000',
            '--color-tooltip': '#ffffff',
            '--color-tooltip-border': '#7d8898',
            '--shadow-tooltip': '0 2px 6px rgba(0, 0, 0, 0.15)',
            '--group-text': '#ffffff',
            '--group-color-1': '#3b6ea8',
            '--group-color-2': '#9a5422',
            '--group-color-3': '#2f7349',
            '--group-color-4': '#8a4f9e',
            '--group-color-5': '#a83b5c',
            '--group-color-6': '#6b7a2e',
            '--td-event-0': '#1976d2',
            '--td-event-1': '#c2571a',
            '--td-event-2': '#2e7d32',
            '--td-event-3': '#7b3fa0',
            '--td-event-4': '#b0306a',
            '--td-event-5': '#8a6d00'
        },
        board: {
            background: '#fafcfe',
            border: '#2e3946',
            point1: '#d5dce5',
            point2: '#9eaabb',
            checker1: '#2e3946',
            checker2: '#ffffff',
            dice: '#ffffff',
            diceDot: '#26303b',
            cube: '#ffffff',
            bar: '#fafcfe',
            outline: '#2e3946'
        },
        marks: MARKS_ON_LIGHT
    },

    // Graphite. L'identifiant `dark` est la clé persistée du premier thème sombre, et celui que
    // `system` choisit sous un bureau sombre.
    dark: {
        scheme: 'dark',
        ui: {
            '--color-page': '#1f2023',
            '--color-chrome': '#26272b',
            '--color-surface': '#222327',
            '--color-surface-alt': '#292a2f',
            '--color-selection': '#3b3527',
            '--color-played': '#34443b',
            '--color-cube-row': '#5a4a8a',
            '--color-text': '#e4e4e6',
            '--color-text-muted': '#a3a4a9',
            '--color-icon': '#c4c5ca',
            '--color-border': '#3a3c41',
            '--color-control-border': '#75777e',
            '--color-primary': '#7ab8ff',
            '--color-on-primary': '#111111',
            '--color-focus': '#7ab8ff',
            '--color-danger': '#ff8a80',
            '--color-on-danger': '#111111',
            '--color-exclude': '#de9cdd',
            '--color-warning': '#e6b75c',
            '--color-success': '#7cc68a',
            '--color-better': '#7ab8ff',
            '--color-worse': '#ffa35c',
            '--color-player1': '#7ab8ff',
            '--color-player2': '#ffa35c',
            '--color-series-2': '#ffa35c',
            '--color-series-3': '#7cc68a',
            '--grade-1': '#3f9a45',
            '--grade-2': '#78b83e',
            '--grade-3': '#d9b22c',
            '--grade-4': '#f08a2a',
            '--grade-5': '#e0502f',
            '--grade-6': '#d03030',
            '--color-mark': '#ffd54a',
            '--color-on-mark': '#000000',
            '--color-overlay': 'rgba(0, 0, 0, 0.6)',
            '--shadow-elevated': '0 4px 16px rgba(0, 0, 0, 0.5)',
            '--map-better': '#3676c5',
            '--map-worse': '#bd5525',
            '--map-neutral': '#4d4d4d',
            '--map-play-1': '#4d7e74',
            '--map-play-2': '#7468a8',
            '--map-play-3': '#89723f',
            '--map-play-other': '#3a3c41',
            '--color-on-map': '#ffffff',
            '--color-tooltip': '#222327',
            '--color-tooltip-border': '#75777e',
            '--shadow-tooltip': '0 2px 8px rgba(0, 0, 0, 0.5)',
            '--group-text': '#111111',
            '--group-color-1': '#7fb0e8',
            '--group-color-2': '#e0a070',
            '--group-color-3': '#78c08e',
            '--group-color-4': '#c49ae0',
            '--group-color-5': '#e88ea8',
            '--group-color-6': '#b4c06a',
            '--td-event-0': '#64b5f6',
            '--td-event-1': '#ff9a5c',
            '--td-event-2': '#66bb6a',
            '--td-event-3': '#ba8bdc',
            '--td-event-4': '#f06292',
            '--td-event-5': '#d4b13a'
        },
        board: {
            background: '#8c8e92',
            border: '#16171a',
            point1: '#5f6165',
            point2: '#77797d',
            checker1: '#0b0b0d',
            checker2: '#f8f8fa',
            dice: '#f0f0f2',
            diceDot: '#18191c',
            cube: '#f0f0f2',
            bar: '#8c8e92',
            outline: '#434549'
        },
        marks: MARKS_ON_MID
    },

    // Nuit : le sombre bleuté.
    night: {
        scheme: 'dark',
        ui: {
            '--color-page': '#141a24',
            '--color-chrome': '#1a2230',
            '--color-surface': '#172030',
            '--color-surface-alt': '#1c2638',
            '--color-selection': '#273a57',
            '--color-played': '#2f4846',
            '--color-cube-row': '#52428a',
            '--color-text': '#e3e9f2',
            '--color-text-muted': '#9aa8bd',
            '--color-icon': '#c0cbdb',
            '--color-border': '#2c3749',
            '--color-control-border': '#6a7a92',
            '--color-primary': '#7ab8ff',
            '--color-on-primary': '#0f141c',
            '--color-focus': '#7ab8ff',
            '--color-danger': '#ff8a80',
            '--color-on-danger': '#0f141c',
            '--color-exclude': '#de9cdd',
            '--color-warning': '#e6b75c',
            '--color-success': '#7cc68a',
            '--color-better': '#7ab8ff',
            '--color-worse': '#ffa35c',
            '--color-player1': '#7ab8ff',
            '--color-player2': '#ffa35c',
            '--color-series-2': '#ffa35c',
            '--color-series-3': '#7cc68a',
            '--grade-1': '#3f9a45',
            '--grade-2': '#78b83e',
            '--grade-3': '#d9b22c',
            '--grade-4': '#f08a2a',
            '--grade-5': '#e0502f',
            '--grade-6': '#d03030',
            '--color-mark': '#ffd54a',
            '--color-on-mark': '#000000',
            '--color-overlay': 'rgba(0, 5, 15, 0.6)',
            '--shadow-elevated': '0 4px 16px rgba(0, 0, 0, 0.5)',
            '--map-better': '#3676c5',
            '--map-worse': '#bd5525',
            '--map-neutral': '#3a4659',
            '--map-play-1': '#4a7e76',
            '--map-play-2': '#7468a8',
            '--map-play-3': '#897242',
            '--map-play-other': '#2c3749',
            '--color-on-map': '#ffffff',
            '--color-tooltip': '#172030',
            '--color-tooltip-border': '#6a7a92',
            '--shadow-tooltip': '0 2px 8px rgba(0, 0, 0, 0.5)',
            '--group-text': '#111111',
            '--group-color-1': '#7fb0e8',
            '--group-color-2': '#e0a070',
            '--group-color-3': '#78c08e',
            '--group-color-4': '#c49ae0',
            '--group-color-5': '#e88ea8',
            '--group-color-6': '#b4c06a',
            '--td-event-0': '#64b5f6',
            '--td-event-1': '#ff9a5c',
            '--td-event-2': '#66bb6a',
            '--td-event-3': '#ba8bdc',
            '--td-event-4': '#f06292',
            '--td-event-5': '#d4b13a'
        },
        board: {
            background: '#808fa8',
            border: '#0d1219',
            point1: '#53627b',
            point2: '#697891',
            checker1: '#090d13',
            checker2: '#f4f8fd',
            dice: '#eef3fa',
            diceDot: '#0f141c',
            cube: '#eef3fa',
            bar: '#808fa8',
            outline: '#37465f'
        },
        marks: MARKS_ON_MID
    },

    // Monochrome : des gris seulement. Deux exceptions, parce qu'elles portent une information et
    // non une ambiance : le rouge sourd de ce qui détruit, et les flèches du plateau. Le doute et la
    // case exclue passent en gris : leur forme (anneau, hachures) les distingue déjà des autres marques.
    mono: {
        scheme: 'dark',
        ui: {
            '--color-page': '#1c1c1c',
            '--color-chrome': '#232323',
            '--color-surface': '#202020',
            '--color-surface-alt': '#272727',
            '--color-selection': '#3a3a3a',
            '--color-played': '#464646',
            '--color-cube-row': '#5a5a5a',
            '--color-text': '#e6e6e6',
            '--color-text-muted': '#a6a6a6',
            '--color-icon': '#c8c8c8',
            '--color-border': '#3a3a3a',
            '--color-control-border': '#777777',
            '--color-primary': '#bfbfbf',
            '--color-on-primary': '#111111',
            '--color-focus': '#ffffff',
            '--color-danger': '#f0a49c',
            '--color-on-danger': '#111111',
            '--color-exclude': '#f0a8cc',
            '--color-warning': '#bfbfbf',
            '--color-success': '#e0e0e0',
            '--color-better': '#ffffff',
            '--color-worse': '#bdbdbd',
            '--color-player1': '#ffffff',
            '--color-player2': '#bdbdbd',
            '--color-series-2': '#9e9e9e',
            '--color-series-3': '#787878',
            '--grade-1': '#545454',
            '--grade-2': '#707070',
            '--grade-3': '#8c8c8c',
            '--grade-4': '#a8a8a8',
            '--grade-5': '#c4c4c4',
            '--grade-6': '#e0e0e0',
            '--color-mark': '#f0f0f0',
            '--color-on-mark': '#000000',
            '--color-overlay': 'rgba(0, 0, 0, 0.6)',
            '--shadow-elevated': '0 4px 16px rgba(0, 0, 0, 0.5)',
            '--map-better': '#737373',
            '--map-worse': '#262626',
            '--map-neutral': '#444444',
            '--map-play-1': '#606060',
            '--map-play-2': '#505050',
            '--map-play-3': '#3c3c3c',
            '--map-play-other': '#2e2e2e',
            '--color-on-map': '#ffffff',
            '--color-tooltip': '#202020',
            '--color-tooltip-border': '#777777',
            '--shadow-tooltip': '0 2px 8px rgba(0, 0, 0, 0.5)',
            '--group-text': '#000000',
            '--group-color-1': '#777777',
            '--group-color-2': '#8c8c8c',
            '--group-color-3': '#a2a2a2',
            '--group-color-4': '#bababa',
            '--group-color-5': '#d5d5d5',
            '--group-color-6': '#f3f3f3',
            '--td-event-0': '#777777',
            '--td-event-1': '#8c8c8c',
            '--td-event-2': '#a2a2a2',
            '--td-event-3': '#bababa',
            '--td-event-4': '#d5d5d5',
            '--td-event-5': '#f3f3f3'
        },
        board: {
            background: '#8e8e8e',
            border: '#141414',
            point1: '#616161',
            point2: '#797979',
            checker1: '#0b0b0b',
            checker2: '#f8f8f8',
            dice: '#f2f2f2',
            diceDot: '#161616',
            cube: '#f2f2f2',
            bar: '#8e8e8e',
            outline: '#454545'
        },
        marks: { ...MARKS_ON_MID, mark: '#8c8c8c', doubt: '#7a7a7a', exclude: '#666666' }
    },

    // Contraste élevé : du noir sur du blanc, un seul accent, et des frontières qui se voient. Ce
    // n'est pas un thème « clair en plus dur » : c'est celui qu'on choisit quand la nuance ne passe
    // pas. Le texte y tient 7:1 (AAA), les frontières 3:1 et plus.
    contrast: {
        scheme: 'light',
        ui: {
            '--color-page': '#ffffff',
            '--color-chrome': '#e0e0e0',
            '--color-surface': '#ffffff',
            '--color-surface-alt': '#f2f2f2',
            '--color-selection': '#ffe9a8',
            '--color-played': '#cedcd0',
            '--color-cube-row': '#cdc4e6',
            '--color-text': '#000000',
            '--color-text-muted': '#404040',
            '--color-icon': '#000000',
            '--color-border': '#000000',
            '--color-control-border': '#000000',
            '--color-primary': '#0032a0',
            '--color-on-primary': '#ffffff',
            '--color-focus': '#0032a0',
            '--color-danger': '#a80000',
            '--color-on-danger': '#ffffff',
            '--color-exclude': '#632162',
            '--color-warning': '#5c3b00',
            '--color-success': '#0a5214',
            '--color-better': '#0032a0',
            '--color-worse': '#7a3300',
            '--color-player1': '#0032a0',
            '--color-player2': '#7a3300',
            '--color-series-2': '#7a3300',
            '--color-series-3': '#0a5214',
            '--grade-1': '#2e7d32',
            '--grade-2': '#64a032',
            '--grade-3': '#c8a01e',
            '--grade-4': '#e67814',
            '--grade-5': '#c83c1e',
            '--grade-6': '#b71c1c',
            '--color-mark': '#ffd54a',
            '--color-on-mark': '#000000',
            '--color-overlay': 'rgba(0, 0, 0, 0.6)',
            '--shadow-elevated': '0 0 0 2px #000000',
            '--map-better': '#3675d4',
            '--map-worse': '#c85000',
            '--map-neutral': '#d0d0d0',
            '--map-play-1': '#6fa8dc',
            '--map-play-2': '#f0a150',
            '--map-play-3': '#7cc47f',
            '--map-play-other': '#b4a7d6',
            '--color-on-map': '#000000',
            '--color-tooltip': '#ffffff',
            '--color-tooltip-border': '#000000',
            '--shadow-tooltip': '0 0 0 1px #000000',
            '--group-text': '#ffffff',
            '--group-color-1': '#0032a0',
            '--group-color-2': '#8a2c00',
            '--group-color-3': '#006400',
            '--group-color-4': '#5a1e8c',
            '--group-color-5': '#a8004e',
            '--group-color-6': '#4a5a00',
            '--td-event-0': '#0032a0',
            '--td-event-1': '#8a2c00',
            '--td-event-2': '#006400',
            '--td-event-3': '#5a1e8c',
            '--td-event-4': '#a8004e',
            '--td-event-5': '#5c4400'
        },
        board: {
            background: '#ffffff',
            border: '#000000',
            point1: '#ffffff',
            point2: '#b0b0b0',
            checker1: '#000000',
            checker2: '#ffffff',
            dice: '#ffffff',
            diceDot: '#000000',
            cube: '#ffffff',
            bar: '#ffffff',
            outline: '#000000'
        },
        marks: MARKS_ON_LIGHT
    },

    // Imprimable : ce qui reste lisible une fois passé par une imprimante noir et blanc, et ce qui
    // ne gaspille pas d'encre. Le fond est blanc, les aplats sont clairs, et l'accent est sombre
    // plutôt que coloré : partout, c'est la forme (▲▼, lettre, trait) qui porte le sens.
    print: {
        scheme: 'light',
        ui: {
            '--color-page': '#ffffff',
            '--color-chrome': '#ffffff',
            '--color-surface': '#ffffff',
            '--color-surface-alt': '#f2f2f2',
            '--color-selection': '#dcdcdc',
            '--color-played': '#cacaca',
            '--color-cube-row': '#b4b4b4',
            '--color-text': '#111111',
            '--color-text-muted': '#444444',
            '--color-icon': '#333333',
            '--color-border': '#999999',
            '--color-control-border': '#666666',
            '--color-primary': '#333333',
            '--color-on-primary': '#ffffff',
            '--color-focus': '#000000',
            '--color-danger': '#000000',
            '--color-on-danger': '#ffffff',
            '--color-exclude': '#444444',
            '--color-warning': '#333333',
            '--color-success': '#333333',
            '--color-better': '#000000',
            '--color-worse': '#555555',
            '--color-player1': '#000000',
            '--color-player2': '#555555',
            '--color-series-2': '#555555',
            '--color-series-3': '#777777',
            '--grade-1': '#bdbdbd',
            '--grade-2': '#a0a0a0',
            '--grade-3': '#838383',
            '--grade-4': '#666666',
            '--grade-5': '#4a4a4a',
            '--grade-6': '#2e2e2e',
            '--color-mark': '#dddddd',
            '--color-on-mark': '#000000',
            '--color-overlay': 'rgba(0, 0, 0, 0.4)',
            '--shadow-elevated': '0 0 0 1px #666666',
            '--map-better': '#777777',
            '--map-worse': '#bbbbbb',
            '--map-neutral': '#eeeeee',
            '--map-play-1': '#d9d9d9',
            '--map-play-2': '#a6a6a6',
            '--map-play-3': '#7a7a7a',
            '--map-play-other': '#f2f2f2',
            '--color-on-map': '#000000',
            '--color-tooltip': '#ffffff',
            '--color-tooltip-border': '#666666',
            '--shadow-tooltip': 'none',
            '--group-text': '#ffffff',
            '--group-color-1': '#747474',
            '--group-color-2': '#626262',
            '--group-color-3': '#505050',
            '--group-color-4': '#3f3f3f',
            '--group-color-5': '#2d2d2d',
            '--group-color-6': '#161616',
            '--td-event-0': '#747474',
            '--td-event-1': '#626262',
            '--td-event-2': '#505050',
            '--td-event-3': '#3f3f3f',
            '--td-event-4': '#2d2d2d',
            '--td-event-5': '#161616'
        },
        board: {
            background: '#ffffff',
            border: '#000000',
            point1: '#ffffff',
            point2: '#d0d0d0',
            checker1: '#000000',
            checker2: '#ffffff',
            dice: '#ffffff',
            diceDot: '#000000',
            cube: '#ffffff',
            bar: '#ffffff',
            outline: '#000000'
        },
        marks: { ...MARKS_ON_LIGHT, mark: '#808080', doubt: '#808080', exclude: '#777777' }
    }
};

/** Les identifiants proposés, `system` en tête. */
export const THEME_NAMES = [THEME_SYSTEM, ...Object.keys(THEMES)];

/**
 * Le thème à appliquer pour un choix. `system` suit `prefers-color-scheme`, et retombe sur le
 * clair quand la préférence n'est pas exprimée (le cas de la plupart des bureaux).
 * @param {string} name
 */
export function resolveTheme(name) {
    if (name !== THEME_SYSTEM) return THEMES[name] ? name : 'light';
    const prefersDark = typeof window !== 'undefined' && typeof window.matchMedia === 'function' && window.matchMedia('(prefers-color-scheme: dark)').matches;
    return prefersDark ? 'dark' : 'light';
}

/**
 * Écrit les jetons d'un thème sur la racine, déclare son `color-scheme` et pose `data-theme` et
 * `data-scheme` — ce dernier pour les règles qui dépendent de la clarté et non du nom, dont un
 * futur thème sombre hérite sans y penser.
 * @param {string} name
 * @returns {Theme} le thème résolu, pour que l'appelant en tire la palette.
 */
export function applyThemeTokens(name) {
    const resolved = resolveTheme(name);
    const theme = THEMES[resolved];
    const root = document.documentElement;
    for (const token of UI_COLOR_TOKENS) {
        root.style.setProperty(token, theme.ui[token]);
    }
    applyMarkTokens(theme.marks);
    root.style.colorScheme = theme.scheme;
    root.dataset.theme = resolved;
    root.dataset.scheme = theme.scheme;
    document.dispatchEvent(new CustomEvent(THEME_EVENT));
    return theme;
}

/** @param {string} hex #rrggbb */
function relativeLuminance(hex) {
    const channel = (/** @type {number} */ i) => {
        const c = parseInt(hex.slice(i, i + 2), 16) / 255;
        return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    };
    return 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5);
}

/**
 * L'encre, noire ou blanche, la plus lisible sur un fond : posée sur un pion, elle tient au moins
 * 4,5:1 quelle que soit la couleur du pion.
 * @param {string} hex #rrggbb
 */
export function readableInk(hex) {
    if (!/^#[0-9a-f]{6}$/i.test(hex ?? '')) return '#000000';
    const l = relativeLuminance(hex) + 0.05;
    return l / 0.05 > 1.05 / l ? '#000000' : '#ffffff';
}

/**
 * La clarté du plateau réellement affiché. La palette de l'utilisateur peut contredire celle du
 * thème (elle prime au démarrage et quand le bureau bascule) : c'est elle qui décide, par la
 * moyenne des deux flèches et du fond, là où se posent les marques. Sous 0,18 le liseré blanc
 * tient mieux que le sombre ; au-delà de 0,4 le liseré sombre tient 7:1 et le blanc moins de
 * 2,3:1 ; entre les deux, le tapis a la luminance des flèches claires.
 * @param {Record<string, string>} board
 * @returns {'light' | 'mid' | 'dark'}
 */
export function boardTone(board) {
    const keys = ['background', 'point1', 'point2'].filter((k) => /^#[0-9a-f]{6}$/i.test(board?.[k] ?? ''));
    if (keys.length === 0) return 'light';
    const mean = keys.reduce((sum, k) => sum + relativeLuminance(board[k]), 0) / keys.length;
    if (mean <= 0.18) return 'dark';
    return mean > 0.4 ? 'light' : 'mid';
}

/**
 * Les marques du thème, prises dans le jeu de la clarté du plateau affiché : un liseré de même
 * encre que le plateau ne détache plus rien, une flèche de la luminance du tapis non plus.
 * @param {BoardMarks} marks
 * @param {Record<string, string>} board
 * @returns {BoardMarks}
 */
export function marksForBoard(marks, board) {
    const set = MARK_SETS[boardTone(board)];
    // Un ton de base suit le jeu du plateau ; un ton propre au thème (les gris de Monochrome et
    // d'Imprimable) reste.
    const out = /** @type {BoardMarks} */ ({ ...marks, halo: set.halo });
    for (const key of /** @type {const} */ (['candidate', 'record', 'engine', 'illegal', 'mark', 'doubt', 'exclude'])) {
        if (Object.values(MARK_SETS).some((s) => s[key] === marks[key])) out[key] = set[key];
    }
    return Object.keys(out).every((k) => out[/** @type {keyof BoardMarks} */ (k)] === marks[/** @type {keyof BoardMarks} */ (k)]) ? marks : out;
}

/**
 * Expose les marques en CSS, pour ce qui se pose sur le plateau en HTML (halo des dés).
 * @param {BoardMarks} marks
 */
export function applyMarkTokens(marks) {
    const root = document.documentElement;
    for (const [token, key] of Object.entries(MARK_TOKENS)) {
        root.style.setProperty(token, marks[/** @type {keyof BoardMarks} */ (key)]);
    }
}
