/**
 * themes.test.js — les thèmes nommés (#286, fiche I.30, ADR-0038).
 *
 * Ce qui est vérifié : aucun thème n'oublie un jeton. Un jeton absent laisse la
 * valeur du thème précédent, ce qui est la façon la plus sûre de produire du
 * texte illisible — et c'est le genre de défaut qu'un test attrape et qu'un
 * coup d'œil ne rattrape pas.
 */

import { describe, test, expect, afterEach } from 'vitest';
import { THEMES, THEME_NAMES, THEME_SYSTEM, UI_COLOR_TOKENS, resolveTheme, applyThemeTokens, marksForBoard, boardTone, readableInk } from '../utils/themes.js';
import { BOARD_COLOR_KEYS } from '../stores/boardColorsStore.js';
import { BOARD_BACKGROUND, BOARD_PAGE_INK } from '../services/boardSnapshot.js';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const SRC = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

afterEach(() => {
    const root = document.documentElement;
    for (const token of UI_COLOR_TOKENS) root.style.removeProperty(token);
    root.style.removeProperty('color-scheme');
    delete root.dataset.theme;
    delete root.dataset.scheme;
});

describe('les thèmes nommés', () => {
    test('chaque thème définit TOUS les jetons de couleur', () => {
        for (const [name, theme] of Object.entries(THEMES)) {
            for (const token of UI_COLOR_TOKENS) {
                expect(theme.ui[token], `${name} n'a pas ${token}`).toBeTruthy();
            }
        }
    });

    test('chaque thème définit TOUTES les couleurs du plateau', () => {
        for (const [name, theme] of Object.entries(THEMES)) {
            for (const key of BOARD_COLOR_KEYS) {
                expect(theme.board[key], `${name} n'a pas ${key}`).toBeTruthy();
            }
        }
    });

    /** @param {string} hex */
    const lum = (hex) => {
        const c = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
        return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
    };
    /** @param {string} a @param {string} b */
    const ratio = (a, b) => (Math.max(lum(a), lum(b)) + 0.05) / (Math.min(lum(a), lum(b)) + 0.05);

    test('le texte des compteurs tient 4,5:1 contre chaque pion de chaque thème', () => {
        for (const [name, theme] of Object.entries(THEMES)) {
            for (const key of ['checker1', 'checker2']) {
                const ink = readableInk(theme.board[key]);
                expect(ratio(ink, theme.board[key]), `${name} ${key}`).toBeGreaterThanOrEqual(4.5);
            }
        }
    });

    test('les numéros tiennent 4,5:1 contre la page de chaque thème, et contre le fond des exports', () => {
        for (const [name, theme] of Object.entries(THEMES)) {
            expect(ratio(theme.ui['--color-text'], theme.ui['--color-page']), name).toBeGreaterThanOrEqual(4.5);
        }
        expect(ratio(BOARD_PAGE_INK, BOARD_BACKGROUND)).toBeGreaterThanOrEqual(4.5);
    });

    test('la barre suit le fond ; le contour des pions suit la bordure, sauf sur les tapis clairs', () => {
        for (const [name, theme] of Object.entries(THEMES)) {
            expect(theme.board.bar, name).toBe(theme.board.background);
            if (!OWN_OUTLINE.includes(name)) expect(theme.board.outline, name).toBe(theme.board.border);
        }
    });

    test('les huit thèmes attendus sont là, `system` en tête', () => {
        expect(THEME_NAMES).toEqual([THEME_SYSTEM, 'light', 'cream', 'sober', 'dark', 'night', 'mono', 'contrast', 'print']);
    });

    test('tokens.css déclare chaque jeton que les thèmes réécrivent', () => {
        const css = fs.readFileSync(path.join(SRC, 'tokens.css'), 'utf8');
        for (const token of [...UI_COLOR_TOKENS, '--board-mark', '--board-mark-halo', '--board-doubt', '--board-exclude']) {
            expect(css, token).toMatch(new RegExp(`^\\s*${token}:`, 'm'));
        }
    });

    test('chaque thème a un libellé dans les neuf langues', () => {
        for (const lang of ['fr', 'en', 'de', 'es', 'it', 'fi', 'el', 'ru', 'ja']) {
            const config = JSON.parse(fs.readFileSync(path.join(SRC, 'i18n', 'locales', `${lang}.json`), 'utf8')).config;
            for (const name of THEME_NAMES) expect(config[`theme_${name}`], `${lang} theme_${name}`).toBeTruthy();
        }
    });

    // Un nom inconnu — une configuration écrite par une version future, un
    // fichier édité à la main — ne doit pas laisser l'interface sans couleurs.
    test('un nom inconnu retombe sur le thème clair', () => {
        expect(resolveTheme('mauve')).toBe('light');
    });

    test('appliquer un thème écrit ses jetons sur la racine', () => {
        const theme = applyThemeTokens('dark');
        expect(document.documentElement.dataset.theme).toBe('dark');
        for (const token of UI_COLOR_TOKENS) {
            expect(document.documentElement.style.getPropertyValue(token)).toBe(theme.ui[token]);
        }
    });

    // #402 : le schéma déclaré dit au moteur comment peindre ses contrôles
    // natifs. Un thème à surface sombre déclaré `light` garderait des boutons
    // et des cases blancs sur sa surface sombre ; l'inverse, des contrôles
    // sombres sur une surface claire. La clarté de la surface tranche.
    test('le schéma de chaque thème suit la clarté de sa surface', () => {
        const luminance = (/** @type {string} */ hex) => {
            const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
            return 0.2126 * r + 0.7152 * g + 0.0722 * b;
        };
        for (const [name, theme] of Object.entries(THEMES)) {
            const expected = luminance(theme.ui['--color-surface']) < 0.5 ? 'dark' : 'light';
            expect(theme.scheme, `${name}`).toBe(expected);
        }
    });

    test('appliquer un thème déclare son schéma de couleur sur la racine', () => {
        applyThemeTokens('dark');
        expect(document.documentElement.style.colorScheme).toBe('dark');
        expect(document.documentElement.dataset.scheme).toBe('dark');
        applyThemeTokens('print');
        expect(document.documentElement.style.colorScheme).toBe('light');
        expect(document.documentElement.dataset.scheme).toBe('light');
    });

    test('`system` résout vers un thème réel', () => {
        expect(['light', 'dark']).toContain(resolveTheme(THEME_SYSTEM));
    });
});

// WCAG 2.x contrast of two colours, #rrggbb or rgb()/rgba() (alpha ignored: measured opaque).
/** @param {string} colour */
function luminance(colour) {
    const rgb = colour.startsWith('#') ? [0, 1, 2].map((i) => parseInt(colour.slice(1 + 2 * i, 3 + 2 * i), 16)) : (colour.match(/\d+/g) ?? []).slice(0, 3).map(Number);
    const channel = (/** @type {number} */ i) => {
        const c = rgb[i] / 255;
        return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    };
    return 0.2126 * channel(0) + 0.7152 * channel(1) + 0.0722 * channel(2);
}
/**
 * @param {string} a
 * @param {string} b
 */
function contrast(a, b) {
    const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05);
}

/**
 * Distance CIE76 entre deux couleurs #rrggbb.
 * @param {string} a
 * @param {string} b
 */
function deltaE(a, b) {
    /** @param {string} c */
    const lab = (c) => {
        const lin = [0, 1, 2].map((i) => {
            const v = parseInt(c.slice(1 + 2 * i, 3 + 2 * i), 16) / 255;
            return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
        });
        const xyz = [
            (0.4124 * lin[0] + 0.3576 * lin[1] + 0.1805 * lin[2]) / 0.95047,
            0.2126 * lin[0] + 0.7152 * lin[1] + 0.0722 * lin[2],
            (0.0193 * lin[0] + 0.1192 * lin[1] + 0.9505 * lin[2]) / 1.08883
        ].map((t) => (t > 0.008856 ? Math.cbrt(t) : 7.787 * t + 16 / 116));
        return [116 * xyz[1] - 16, 500 * (xyz[0] - xyz[1]), 200 * (xyz[1] - xyz[2])];
    };
    const [p, q] = [lab(a), lab(b)];
    return Math.hypot(p[0] - q[0], p[1] - q[1], p[2] - q[2]);
}

describe('contraste AA des jetons', () => {
    const PAIRS = [
        ['--color-text', '--color-surface'],
        ['--color-text', '--color-surface-alt'],
        ['--color-text', '--color-chrome'],
        ['--color-text', '--color-page'],
        ['--color-text', '--color-selection'],
        ['--color-text-muted', '--color-surface'],
        ['--color-text-muted', '--color-surface-alt'],
        ['--color-text-muted', '--color-chrome'],
        ['--color-primary', '--color-surface'],
        ['--color-on-primary', '--color-primary'],
        ['--color-danger', '--color-surface'],
        ['--color-on-danger', '--color-danger'],
        ['--color-warning', '--color-surface'],
        ['--color-success', '--color-surface'],
        ['--color-better', '--color-surface'],
        ['--color-worse', '--color-surface'],
        ['--color-player1', '--color-surface'],
        ['--color-player2', '--color-surface'],
        ['--color-on-mark', '--color-mark']
    ];
    // Un élément d'interface (pictogramme, bord de contrôle, anneau de focus) doit 3:1.
    const UI_PAIRS = [
        ['--color-icon', '--color-surface'],
        ['--color-icon', '--color-chrome'],
        ['--color-control-border', '--color-surface'],
        ['--color-control-border', '--color-surface-alt'],
        ['--color-focus', '--color-surface'],
        ['--color-focus', '--color-page']
    ];
    for (const [name, theme] of Object.entries(THEMES)) {
        test(`${name} : le texte atteint 4,5:1 sur ses fonds`, () => {
            for (const [fg, bg] of PAIRS) {
                expect(contrast(theme.ui[fg], theme.ui[bg]), `${name} ${fg} sur ${bg}`).toBeGreaterThanOrEqual(4.5);
            }
            for (const [fg, bg] of UI_PAIRS) {
                expect(contrast(theme.ui[fg], theme.ui[bg]), `${name} ${fg} sur ${bg}`).toBeGreaterThanOrEqual(3);
            }
        });

        // Une marque sur le plateau (flèche, halo des dés) se détache de son liseré, et
        // l'un ou l'autre se détache de chaque fond qu'elle peut croiser.
        test(`${name} : les marques du plateau tiennent 3:1 sur tous ses fonds`, () => {
            const { halo, ...tones } = theme.marks;
            for (const [tone, colour] of Object.entries(tones)) {
                expect(contrast(colour, halo), `${name} ${tone} sur son liseré`).toBeGreaterThanOrEqual(3);
                for (const ground of ['background', 'point1', 'point2', 'checker1', 'checker2']) {
                    const best = Math.max(contrast(colour, theme.board[ground]), contrast(halo, theme.board[ground]));
                    expect(best, `${name} ${tone} sur ${ground}`).toBeGreaterThanOrEqual(3);
                }
            }
        });
    }
});

const OWN_OUTLINE = ['dark', 'night', 'mono'];

describe('plateaux : tapis clair des thèmes sombres', () => {
    for (const name of OWN_OUTLINE) {
        const theme = THEMES[name];
        const b = theme.board;
        test(`${name} : pions 3:1 contre fond et pointes, pile distincte par son contour`, () => {
            for (const checker of [b.checker1, b.checker2]) {
                for (const ground of [b.background, b.point1, b.point2]) {
                    expect(contrast(checker, ground), `${name} ${checker} sur ${ground}`).toBeGreaterThanOrEqual(3);
                }
                expect(contrast(b.outline, checker), `${name} contour/${checker}`).toBeGreaterThanOrEqual(2);
            }
        });

        test(`${name} : flèches 1,3:1 contre le fond (par le liseré), marques 3:1 sur leur liseré`, () => {
            const { halo, ...tones } = marksForBoard(theme.marks, b);
            for (const [tone, colour] of Object.entries(tones)) {
                // Les flèches ont une luminance voisine de celle du tapis : c'est le liseré qui les détache.
                expect(Math.max(contrast(colour, b.background), contrast(halo, b.background)), `${name} ${tone}/fond`).toBeGreaterThanOrEqual(1.3);
                expect(contrast(colour, halo), `${name} ${tone}/liseré`).toBeGreaterThanOrEqual(3);
            }
        });
    }
});

describe('marques sur un tapis de luminance moyenne', () => {
    const LIGHT = { background: '#ffffff', point1: '#eeeeee', point2: '#dddddd' };
    const DARK = { background: '#111111', point1: '#222222', point2: '#333333' };
    // Les jeux clair et sombre d'avant le tapis moyen : un plateau clair ou sombre n'en change pas.
    const ON_LIGHT = {
        candidate: 'rgba(224, 96, 58, 0.9)',
        record: 'rgba(136, 136, 136, 0.9)',
        engine: 'rgba(74, 136, 224, 0.9)',
        illegal: 'rgba(232, 72, 130, 0.95)',
        halo: '#141414',
        mark: '#009e73',
        doubt: '#e69f00',
        exclude: '#d94fd6'
    };
    const ON_DARK = { ...ON_LIGHT, halo: '#ffffff', mark: '#00916a', doubt: '#b87a00', exclude: '#b335b2' };

    test('la clarté du plateau : les tapis des thèmes sombres sont moyens, les autres clairs', () => {
        for (const name of OWN_OUTLINE) expect(boardTone(THEMES[name].board), name).toBe('mid');
        for (const name of ['light', 'cream', 'sober', 'contrast', 'print']) expect(boardTone(THEMES[name].board), name).toBe('light');
        expect(boardTone(DARK)).toBe('dark');
        expect(boardTone({})).toBe('light');
    });

    test('un plateau sombre garde les anciens plateaux des thèmes sombres', () => {
        // Les palettes d'avant le tapis moyen, qu'un utilisateur peut avoir gardées.
        for (const board of [
            { background: '#4a4c52', point1: '#6a6d74', point2: '#8e9199' },
            { background: '#3b4a60', point1: '#5d6f8a', point2: '#8395b0' },
            { background: '#4a4a4a', point1: '#6b6b6b', point2: '#909090' }
        ]) {
            expect(boardTone(board)).toBe('dark');
        }
    });

    for (const [name, theme] of Object.entries(THEMES)) {
        test(`${name} : sur un plateau clair ou sombre, les marques de base ne changent pas`, () => {
            const own = (/** @type {Record<string, string>} */ marks) =>
                Object.fromEntries(Object.entries(marks).filter(([k]) => !(name === 'mono' || name === 'print') || !['mark', 'doubt', 'exclude'].includes(k)));
            expect(own(marksForBoard(theme.marks, LIGHT))).toEqual(own(ON_LIGHT));
            expect(own(marksForBoard(theme.marks, DARK))).toEqual(own(ON_DARK));
        });

        test(`${name} : sur un tapis moyen, flèches foncées à liseré blanc`, () => {
            const marks = marksForBoard(theme.marks, { background: '#8c8c8c', point1: '#5f5f5f', point2: '#777777' });
            expect(marks.halo).toBe('#ffffff');
            expect([marks.candidate, marks.record, marks.engine]).toEqual(['#a8381a', '#3d3d3d', '#2c5aa8']);
        });
    }

    for (const name of OWN_OUTLINE) {
        const b = THEMES[name].board;
        test(`${name} : flèches 1,8:1 contre le tapis par leur remplissage, liseré 3:1 contre tapis et pointes`, () => {
            const { halo, ...tones } = marksForBoard(THEMES[name].marks, b);
            for (const tone of ['candidate', 'record', 'engine', 'illegal']) {
                expect(contrast(tones[/** @type {'candidate'} */ (tone)], b.background), `${name} ${tone}/fond`).toBeGreaterThanOrEqual(1.8);
            }
            for (const ground of [b.background, b.point1, b.point2]) {
                expect(contrast(halo, ground), `${name} liseré/${ground}`).toBeGreaterThanOrEqual(3);
            }
        });

        test(`${name} : les tons des flèches se distinguent entre eux (ΔE Lab ≥ 30)`, () => {
            const m = marksForBoard(THEMES[name].marks, b);
            const tones = [m.candidate, m.record, m.engine, m.illegal];
            for (let i = 0; i < tones.length; i++) {
                for (let j = i + 1; j < tones.length; j++) expect(deltaE(tones[i], tones[j]), `${tones[i]}/${tones[j]}`).toBeGreaterThanOrEqual(30);
            }
        });
    }
});

// color-mix(in srgb, a share%, b), as the browser computes it, for #rrggbb inputs.
/**
 * @param {string} a
 * @param {number} share
 * @param {string} b
 */
function mix(a, share, b) {
    const rgb = (/** @type {string} */ c) => [0, 1, 2].map((i) => parseInt(c.slice(1 + 2 * i, 3 + 2 * i), 16));
    const [x, y] = [rgb(a), rgb(b)];
    return `rgb(${x.map((v, i) => Math.round((v * share) / 100 + (y[i] * (100 - share)) / 100)).join(', ')})`;
}

describe('encre des cartes, infobulle et liseré', () => {
    const MAP_TOKENS = UI_COLOR_TOKENS.filter((t) => t.startsWith('--map-'));
    for (const [name, theme] of Object.entries(THEMES)) {
        // Une case mélange sa couleur avec la surface de 12 à 60 % : les deux bornes comptent.
        test(`${name} : l'encre des cartes tient 4,5:1 sur chaque aplat`, () => {
            for (const token of MAP_TOKENS) {
                for (const share of [12, 60]) {
                    const ground = mix(theme.ui[token], share, theme.ui['--color-surface']);
                    expect(contrast(theme.ui['--color-on-map'], ground), `${name} ${token} à ${share} %`).toBeGreaterThanOrEqual(4.5);
                }
            }
        });

        // La carte des jets mélange better/worse jusqu'à 70 % au neutre.
        test(`${name} : l'encre des cartes tient 4,5:1 sur la carte des jets`, () => {
            for (const token of ['--map-better', '--map-worse']) {
                const ground = mix(theme.ui[token], 70, theme.ui['--map-neutral']);
                expect(contrast(theme.ui['--color-on-map'], ground), `${name} ${token}`).toBeGreaterThanOrEqual(4.5);
            }
            expect(contrast(theme.ui['--color-on-map'], theme.ui['--map-neutral'])).toBeGreaterThanOrEqual(4.5);
        });

        // Les lavis des boutons principal et destructif : repos, survol, appui.
        test(`${name} : l'encre des boutons principal et destructif tient 4,5:1 dans les trois états`, () => {
            const dark = theme.scheme === 'dark';
            const states = {
                '--color-primary': dark ? [26, 34, 42] : [14, 22, 30],
                '--color-danger': dark ? [24, 32, 32] : [12, 20, 20]
            };
            /** @type {Record<string, string>} */
            const ink = {
                '--color-primary': theme.ui['--color-text'],
                '--color-danger': dark ? mix(theme.ui['--color-danger'], 50, theme.ui['--color-text']) : theme.ui['--color-danger']
            };
            for (const [token, shares] of Object.entries(states)) {
                for (const share of shares) {
                    const ground = mix(theme.ui[token], share, theme.ui['--color-surface']);
                    expect(contrast(ink[token], ground), `${name} ${token} à ${share} %`).toBeGreaterThanOrEqual(4.5);
                }
            }
        });

        // Le mode « Sauf » : encre sur son lavis (bouton actif 16 %, bandeau d'options 10 %), sur les deux fonds.
        test(`${name} : l'encre « Sauf » tient 4,5:1 sur ses lavis et se distingue du destructif`, () => {
            const ink = theme.ui['--color-exclude'];
            for (const base of ['--color-surface', '--color-surface-alt']) {
                for (const share of [10, 16]) {
                    const ground = mix(ink, share, theme.ui[base]);
                    expect(contrast(ink, ground), `${name} ${base} à ${share} %`).toBeGreaterThanOrEqual(4.5);
                }
            }
            expect(deltaE(ink, theme.ui['--color-danger'])).toBeGreaterThanOrEqual(20);
        });

        test(`${name} : le texte tient 4,5:1 sur l'infobulle`, () => {
            expect(contrast(theme.ui['--color-text'], theme.ui['--color-tooltip'])).toBeGreaterThanOrEqual(4.5);
        });

        test(`${name} : le liseré prend l'encre opposée au plateau affiché`, () => {
            const light = { background: '#ffffff', point1: '#eeeeee', point2: '#dddddd' };
            const dark = { background: '#111111', point1: '#222222', point2: '#333333' };
            expect(marksForBoard(theme.marks, light).halo).toBe('#141414');
            expect(marksForBoard(theme.marks, dark).halo).toBe('#ffffff');
        });
    }

    for (const [name, theme] of Object.entries(THEMES)) {
        test(`${name} : la case exclue se distingue des autres marques (ΔE Lab ≥ 30)`, () => {
            const rgba = (/** @type {string} */ c) =>
                c.startsWith('#')
                    ? c
                    : '#' +
                      (c.match(/\d+/g) ?? [])
                          .slice(0, 3)
                          .map((v) => Number(v).toString(16).padStart(2, '0'))
                          .join('');
            for (const board of [
                { background: '#ffffff', point1: '#eeeeee', point2: '#dddddd' },
                { background: '#8c8c8c', point1: '#5f5f5f', point2: '#777777' },
                { background: '#111111', point1: '#222222', point2: '#333333' }
            ]) {
                const marks = marksForBoard(theme.marks, board);
                // Monochrome et Imprimable : gris propres, sans teinte à distinguer.
                if (/^#(..)\1\1$/.test(marks.exclude)) continue;
                for (const other of ['candidate', 'record', 'engine', 'illegal', 'mark', 'doubt']) {
                    expect(deltaE(rgba(marks.exclude), rgba(marks[/** @type {'candidate'} */ (other)])), `${name} exclude/${other}`).toBeGreaterThanOrEqual(30);
                }
            }
        });
    }

    for (const [name, theme] of Object.entries(THEMES)) {
        test(`${name} : toutes les marques tiennent 3:1 contre leur liseré, plateau clair ou sombre`, () => {
            const boards = {
                clair: { background: '#ffffff', point1: '#eeeeee', point2: '#dddddd' },
                moyen: { background: '#8c8c8c', point1: '#5f5f5f', point2: '#777777' },
                sombre: { background: '#111111', point1: '#222222', point2: '#333333' }
            };
            for (const [tint, board] of Object.entries(boards)) {
                const { halo, ...tones } = marksForBoard(theme.marks, board);
                for (const [tone, colour] of Object.entries(tones)) {
                    expect(contrast(colour, halo), `${name} ${tone} sous plateau ${tint}`).toBeGreaterThanOrEqual(3);
                }
            }
        });
    }

    test('Imprimable : la ligne choisie se distingue du fond alterné (1,2:1)', () => {
        const { ui } = THEMES.print;
        expect(contrast(ui['--color-selection'], ui['--color-surface-alt'])).toBeGreaterThanOrEqual(1.2);
        expect(contrast(ui['--color-text'], ui['--color-selection'])).toBeGreaterThanOrEqual(4.5);
    });
});

describe('texte posé sur un aplat de carte', () => {
    // Tout texte d'une case ou d'une pastille de carte a l'encre `--color-on-map`, la seule dont
    // le contraste est mesuré ci-dessus : un gris (`--color-text-muted`) tomberait sous 4,5:1.
    for (const [file, selectors] of /** @type {[string, string[]][]} */ ([
        ['ScoreMapView.svelte', ['.cell', '.equity', '.glyph', '.chip']],
        ['RollMapView.svelte', ['.cell']]
    ])) {
        test(`${file} : ${selectors.join(', ')} n'ont pas d'autre encre`, () => {
            const css = fs.readFileSync(path.join(SRC, 'components', file), 'utf8');
            for (const sel of selectors) {
                const rule = css.match(new RegExp(`^\\s+${sel.replace('.', '\\.')}\\s*\\{([^}]*)\\}`, 'm'));
                expect(rule, `${file} ${sel}`).not.toBeNull();
                const ink = /** @type {RegExpMatchArray} */ (rule)[1].match(/(?<![-\w])color:\s*([^;]+);/);
                if (ink) expect(ink[1].trim(), `${file} ${sel}`).toBe('var(--color-on-map)');
            }
        });
    }
});

describe("pastilles de régime de l'évaluation et ligne du coup joué", () => {
    for (const [name, theme] of Object.entries(THEMES)) {
        const ui = theme.ui;
        // Miroir de `.badge-*` d'EvalPanel : lavis de 12 % de l'accent, texte à 80 % de l'accent dans l'encre.
        test(`${name} : le texte des pastilles tient 4,5:1 sur son lavis`, () => {
            for (const token of ['--color-success', '--color-warning', '--color-primary']) {
                const ground = mix(ui[token], 12, ui['--color-surface']);
                const ink = mix(ui[token], 80, ui['--color-text']);
                expect(contrast(ink, ground), `${name} ${token}`).toBeGreaterThanOrEqual(4.5);
            }
        });
        test(`${name} : le coup joué se distingue de la sélection, de la ligne alternée et du survol`, () => {
            const played = ui['--color-played'];
            expect(contrast(ui['--color-text'], played)).toBeGreaterThanOrEqual(4.5);
            const hover = mix(ui['--color-primary'], 7, ui['--color-surface']);
            for (const other of [ui['--color-selection'], ui['--color-surface-alt'], ui['--color-surface'], hover]) {
                expect(contrast(played, other), `${name} contre ${other}`).toBeGreaterThanOrEqual(1.15);
            }
        });
    }
});

describe('feuille de match : ligne de videau', () => {
    for (const [name, theme] of Object.entries(THEMES)) {
        const ui = theme.ui;
        // Miroir de `.cube-row` de MatchSheet : le survol mêle 8 % d'encre au lavis.
        test(`${name} : le texte tient 4,5:1 sur la ligne de videau, au repos et au survol`, () => {
            const ground = ui['--color-cube-row'];
            expect(contrast(ui['--color-text'], ground)).toBeGreaterThanOrEqual(4.5);
            expect(contrast(ui['--color-text'], mix(ui['--color-text'], 8, ground))).toBeGreaterThanOrEqual(4.5);
        });
        test(`${name} : la ligne de videau se distingue de la surface, de la sélection, de la ligne alternée, du survol et du coup joué`, () => {
            const cube = ui['--color-cube-row'];
            const hover = mix(ui['--color-primary'], 7, ui['--color-surface']);
            for (const other of [ui['--color-surface'], ui['--color-selection'], ui['--color-surface-alt'], hover, ui['--color-played']]) {
                expect(contrast(cube, other), `${name} contre ${other}`).toBeGreaterThanOrEqual(1.15);
            }
        });
    }
});

describe('graphiques de Stats : séries et paliers de niveau', () => {
    const GRADES = [1, 2, 3, 4, 5, 6].map((i) => `--grade-${i}`);
    for (const [name, theme] of Object.entries(THEMES)) {
        test(`${name} : les séries 2 et 3 tiennent 3:1 sur la surface`, () => {
            for (const token of ['--color-series-2', '--color-series-3']) {
                expect(contrast(theme.ui[token], theme.ui['--color-surface']), `${name} ${token}`).toBeGreaterThanOrEqual(3);
            }
        });

        // Sans teinte (Monochrome, Imprimable), seule la clarté sépare les séries ; ailleurs la teinte et le tireté le font.
        test.runIf(['mono', 'print'].includes(name))(`${name} : les trois séries se distinguent (écart ≥ 1,2:1)`, () => {
            const s = [theme.ui['--color-primary'], theme.ui['--color-series-2'], theme.ui['--color-series-3']];
            for (const [i, j] of [
                [0, 1],
                [0, 2],
                [1, 2]
            ]) {
                expect(contrast(s[i], s[j]), `${name} série ${i + 1}/${j + 1}`).toBeGreaterThanOrEqual(1.2);
            }
        });

        // Une bande est son palier à 10 % sur la surface (le texte des axes passe dessus), une
        // pastille de légende à 25 % (le texte courant passe dessus).
        test(`${name} : le texte tient 4,5:1 sur les bandes et les pastilles de niveau`, () => {
            for (const token of GRADES) {
                expect(contrast(theme.ui['--color-text-muted'], mix(theme.ui[token], 10, theme.ui['--color-surface'])), `${name} ${token} bande`).toBeGreaterThanOrEqual(4.5);
                expect(contrast(theme.ui['--color-text'], mix(theme.ui[token], 25, theme.ui['--color-surface'])), `${name} ${token} pastille`).toBeGreaterThanOrEqual(4.5);
            }
        });
    }
});

describe('direction de tournoi : épreuves, groupes et avertissements', () => {
    const EVENTS = [0, 1, 2, 3, 4, 5].map((i) => `--td-event-${i}`);
    const GROUPS = [1, 2, 3, 4, 5, 6].map((i) => `--group-color-${i}`);
    const GROUND = ['--color-surface', '--color-surface-alt', '--color-page', '--color-chrome'];
    /** @param {string[]} colours @param {number} min @param {string} label */
    const pairwise = (colours, min, label) => {
        for (let i = 0; i < colours.length; i++) {
            for (let j = i + 1; j < colours.length; j++) expect(contrast(colours[i], colours[j]), `${label} ${i}/${j}`).toBeGreaterThanOrEqual(min);
        }
    };
    for (const [name, theme] of Object.entries(THEMES)) {
        test(`${name} : le liseré d'épreuve tient 3:1 et le texte 4,5:1 sur son lavis`, () => {
            for (const token of EVENTS) {
                for (const ground of ['--color-surface', '--color-surface-alt', '--color-page']) {
                    expect(contrast(theme.ui[token], theme.ui[ground]), `${name} ${token} sur ${ground}`).toBeGreaterThanOrEqual(3);
                    expect(contrast(theme.ui['--color-text'], mix(theme.ui[token], 15, theme.ui[ground])), `${name} ${token} lavis sur ${ground}`).toBeGreaterThanOrEqual(4.5);
                }
            }
        });

        test(`${name} : le texte de groupe tient 4,5:1 sur chaque teinte, la teinte 3:1 sur la surface`, () => {
            for (const token of GROUPS) {
                expect(contrast(theme.ui['--group-text'], theme.ui[token]), `${name} ${token}`).toBeGreaterThanOrEqual(4.5);
                expect(contrast(theme.ui[token], theme.ui['--color-surface']), `${name} ${token} sur la surface`).toBeGreaterThanOrEqual(3);
            }
        });

        // Sans teinte, seule la clarté sépare les six couleurs.
        test.runIf(['mono', 'print'].includes(name))(`${name} : épreuves et groupes se distinguent (écart ≥ 1,2:1)`, () => {
            pairwise(
                EVENTS.map((t) => theme.ui[t]),
                1.2,
                `${name} épreuves`
            );
            pairwise(
                GROUPS.map((t) => theme.ui[t]),
                1.2,
                `${name} groupes`
            );
        });

        test(`${name} : l'avertissement tient 4,5:1 sur tous les fonds (le « ! » de l'épreuve est posé en encre, sans aplat)`, () => {
            for (const ground of GROUND) expect(contrast(theme.ui['--color-warning'], theme.ui[ground]), `${name} warning sur ${ground}`).toBeGreaterThanOrEqual(4.5);
        });
    }
});
