// The ArkID bestiary as data: each letter of the notation, the square it names and the animal
// whose initial it is. The glossary (doc/source/glossaire.rst and its English .po) is the text of
// reference; arkBestiary.test.js keeps the two equal. French and English only: every other
// language of the interface reads the English bestiary, whose initials are those of the letters.
//
// A to W are the points 1 to 23, Y is point 24, Z the bar and X the cube. Lowercase letters are
// the checkers of the player on roll, uppercase the opponent's, and each camp numbers the points
// from its own bearing off: f is the player on roll's point 6, F the opponent's point 6.

/** @typedef {{ letter: string, fr: [string, string], en: [string, string] }} BestiaryRow */

/** @type {BestiaryRow[]} the 25 squares in alphabetical order, X left out */
export const SQUARES = [
    { letter: 'A', fr: ['Araignée', 'tapie dans un coin'], en: ['Armadillo', 'curled up in the corner'] },
    { letter: 'B', fr: ["Bernard-l'ermite", 'dans sa coquille, point mort'], en: ['Bat', 'asleep deep in the cave'] },
    { letter: 'C', fr: ['Crocodile', 'en eau basse, happe les pions'], en: ['Crocodile', 'lurking in shallow water'] },
    { letter: 'D', fr: ['Dauphin', 'deuxième meilleur point'], en: ['Dog', 'the watchdog, second-best home point'] },
    { letter: 'E', fr: ['Éléphant', 'très puissant, indéplaçable'], en: ['Eagle', 'golden eagle, golden point'] },
    { letter: 'F', fr: ['Fourmi', 'gros tas, réservoir'], en: ['Flamingo', 'a whole flock, your big stack'] },
    { letter: 'G', fr: ['Gorille', 'le gros bras qui bloque la sortie'], en: ['Gorilla', 'the bouncer blocking the door'] },
    { letter: 'H', fr: ['Hérisson', 'piquant et solide'], en: ['Hippo', 'blocking the river crossing'] },
    { letter: 'I', fr: ['Ibis', 'sur une patte, bâtisseur isolé'], en: ['Iguana', 'a basking builder'] },
    { letter: 'J', fr: ['Jaguar', 'prêt à bondir'], en: ['Jaguar', 'crouched to pounce'] },
    { letter: 'K', fr: ['Kangourou', "traverse l'outfield d'un bond"], en: ['Kangaroo', 'crossing the outfield in bounds'] },
    { letter: 'L', fr: ['Loup', 'dans la bergerie adverse'], en: ['Lion', 'prowling their midpoint'] },
    { letter: 'M', fr: ['Mouton', 'le troupeau du milieu'], en: ['Mule', 'halfway, fully loaded'] },
    { letter: 'N', fr: ['Nasique', 'met le nez dehors'], en: ['Narwhal', 'tusk pointing home'] },
    { letter: 'O', fr: ['Oie', 'en pleine migration pour rentrer'], en: ['Ostrich', 'sprinting for home'] },
    { letter: 'P', fr: ['Papillon', 'fragile, éphémère'], en: ['Penguin', 'waddling in the open'] },
    { letter: 'Q', fr: ['Quetzal', 'oiseau rare, on y est rarement'], en: ['Quail', 'rarely seen here'] },
    { letter: 'R', fr: ['Rhinocéros', 'du très solide'], en: ['Rhino', 'the anchor that blocks their prime'] },
    { letter: 'S', fr: ['Souris', 'dure à attraper'], en: ['Skunk', 'moved into their house'] },
    { letter: 'T', fr: ['Tortue', 'carapace indestructible'], en: ['Tortoise', 'the shell, golden anchor'] },
    { letter: 'U', fr: ['Urubu', 'vautour qui attend la frappe'], en: ['Urchin', 'spines out, stuck to the rock'] },
    { letter: 'V', fr: ['Vipère', "tapie dans l'herbe basse"], en: ['Viper', 'hidden in the low grass'] },
    { letter: 'W', fr: ['Wombat', 'terrier profond'], en: ['Wombat', 'deep burrow, backgame'] },
    { letter: 'Y', fr: ['Yack', 'loin en altitude, lent à redescendre'], en: ['Yak', 'far away, slow to come down'] },
    { letter: 'Z', fr: ['Zèbre', 'derrière les barreaux'], en: ['Zebra', 'stripes like prison bars'] }
];

/** The cube's letter: no animal, a reserved letter. */
export const CUBE_LETTER = 'X';

/**
 * The bestiary's language for an interface language.
 * @param {string} lang
 * @returns {'fr' | 'en'}
 */
export function bestiaryLanguage(lang) {
    return lang === 'fr' ? 'fr' : 'en';
}

/**
 * The point a letter names in the numbering of the camp it belongs to: 1..24, 25 for Z (the
 * bar), 0 for X (the cube), null for anything else. Case does not matter.
 * @param {string} letter
 * @returns {number | null}
 */
export function arkPointOfLetter(letter) {
    const c = String(letter).toUpperCase();
    if (c.length !== 1 || c < 'A' || c > 'Z') return null;
    if (c === 'X') return 0;
    if (c === 'Y') return 24;
    if (c === 'Z') return 25;
    return c.charCodeAt(0) - 64;
}

/**
 * The uppercase letter of a point (1..24) in its camp's own numbering, Z for a bar.
 * @param {number} point
 * @returns {string}
 */
export function arkLetterOfPoint(point) {
    if (point === 24) return 'Y';
    if (point === 25 || point === 0) return 'Z';
    return String.fromCharCode(64 + point);
}

/**
 * A letter's entry in the bestiary: the square and, for a point or the bar, its animal and
 * hint. Null for a character that is no ArkID letter.
 * @param {string} letter
 * @param {string} lang the interface language
 * @returns {{ letter: string, point: number, name: string, hint: string } | null}
 */
export function bestiaryEntry(letter, lang) {
    const point = arkPointOfLetter(letter);
    if (point === null) return null;
    const upper = String(letter).toUpperCase();
    if (point === 0) return { letter: upper, point, name: '', hint: '' };
    const row = /** @type {BestiaryRow} */ (SQUARES.find((r) => r.letter === upper));
    const [name, hint] = row[bestiaryLanguage(lang)];
    return { letter: upper, point, name, hint };
}

/** @typedef {'score' | 'dice' | 'cube' | 'gates' | 'rest'} ArkField */

/**
 * Cuts an ArkID as blunderDB writes it, compact or developed, into its fields in order. Joining
 * the pieces gives the string back. A developed ArkID has two gates-and-rest groups, the player
 * on roll's then the opponent's. The cube piece carries the colon that opens it.
 * @param {string} arkid
 * @returns {{ field: ArkField, text: string }[]}
 */
export function splitArkID(arkid) {
    const m = /^(\[[^\]]*\])(\d\d)?:([xX]\d*\??)?(.*)$/.exec(arkid);
    if (!m) return [];
    /** @type {{ field: ArkField, text: string }[]} */
    const out = [{ field: 'score', text: m[1] }];
    if (m[2]) out.push({ field: 'dice', text: m[2] });
    out.push({ field: 'cube', text: ':' + (m[3] ?? '') });
    for (const part of m[4].matchAll(/(\([^)]*\))?([^(]*)/g)) {
        if (part[1]) out.push({ field: 'gates', text: part[1] });
        if (part[2]) out.push({ field: 'rest', text: part[2] });
    }
    return out;
}

/**
 * What a letter of the position's ArkID designates on the board as drawn: a board index (1..24,
 * 0 or 25 for a bar) or the cube. `flipped` is whether the drawn position is numbered from the
 * second player's side (boardOrientation.labelsFlipped). The lowercase bar is the player on
 * roll's (notation point 25), the uppercase one the opponent's (0); an uppercase point q is the
 * opponent's own, the player on roll's 25-q.
 * @param {string} letter
 * @param {boolean} flipped
 * @returns {{ point: number } | { cube: true } | null}
 */
export function arkTarget(letter, flipped) {
    const point = arkPointOfLetter(letter);
    if (point === null) return null;
    if (point === 0) return { cube: true };
    const upper = letter === letter.toUpperCase();
    const notation = upper ? 25 - point : point;
    return { point: flipped ? 25 - notation : notation };
}

/**
 * The label of the board index `p` (1..24), numbered by the player on roll. A point has one
 * letter per camp; the label gives the player on roll's, lowercase as in the notation, the way
 * the number is the player on roll's: the opponent's letter is that of the point opposite.
 * @param {number} p
 * @param {boolean} flipped
 * @param {string} mode 'numbers', 'letters' or 'both'
 * @returns {string}
 */
export function pointLabel(p, flipped, mode) {
    const n = flipped ? 25 - p : p;
    const letter = arkLetterOfPoint(n).toLowerCase();
    if (mode === 'letters') return letter;
    if (mode === 'both') return letter + n;
    return String(n);
}
