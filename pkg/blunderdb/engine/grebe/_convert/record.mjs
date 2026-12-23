// Records Grebe's own Quick-tier answers on random positions, for the phases
// and the scores its published references leave thin: races, bear-offs, short
// two-sided bear-offs, the Crawford game and what follows it.
//
//   node pkg/blunderdb/engine/grebe/_convert/record.mjs <grebe checkout> | gzip -9n > testdata/recorded.jsonl.gz
//
// A second argument, `smart`, records the Smart tier instead, on the plays it
// searches deeper than Quick:
//
//   node pkg/blunderdb/engine/grebe/_convert/record.mjs <grebe checkout> smart | gzip -9n > testdata/recorded-smart.jsonl.gz
import { resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

const { loadGrebeNode } = await import(pathToFileURL(resolve(process.argv[2], 'js/node.mjs')).href)
const grebe = await loadGrebeNode()
const smart = process.argv[3] === 'smart'

let state = 20261221
const random = () => {
  state = (state + 0x6d2b79f5) | 0
  let t = Math.imul(state ^ (state >>> 15), 1 | state)
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296
}
const pick = list => list[Math.floor(random() * list.length)]
const between = (a, b) => a + Math.floor(random() * (b - a + 1))

// Each side's checkers on its own points lo..hi (25 is the bar).
const SHAPES = {
  contact: () => [between(12, 15), 1, 24, between(12, 15), 1, 24],
  bar: () => [15, 1, 25, 15, 1, 25],
  race: () => [between(13, 15), 1, 12, between(13, 15), 1, 12],
  bearoff: () => [between(7, 15), 1, 6, between(7, 15), 1, 10],
  home: () => [between(7, 14), 1, 6, between(7, 14), 1, 6],
  short: () => [between(1, 6), 1, 6, between(1, 6), 1, 6],
  // Races where the gammon is close: a side that has borne nothing off, home or
  // nearly, against stragglers or a side bearing off.
  straggler: () => sides([between(1, 8), 1, 9], [15, 1, between(6, 8)]),
  gammon: () => sides([between(3, 15), 1, 6], [15, 3, between(7, 14)]),
}

const DEEPER = ['contact', 'bar', 'bearoff', 'home', 'straggler', 'gammon']

function sides (a, b) {
  return random() < 0.5 ? [...a, ...b] : [...b, ...a]
}

function board (shape) {
  const [nx, lx, hx, no, lo, ho] = SHAPES[shape]()
  const slots = new Array(26).fill(0)
  for (let k = 0; k < nx;) {
    const p = between(lx, hx)
    if (slots[p] >= 0) { slots[p]++; k++ }
  }
  for (let k = 0; k < no;) {
    const p = 25 - between(lo, ho)
    if (slots[p] <= 0) { slots[p]--; k++ }
  }
  return slots.map(n => n > 0 ? String.fromCharCode(64 + n) : n < 0 ? String.fromCharCode(96 - n) : '-').join('')
}

function stakes () {
  const kind = pick(['money', 'jacoby', 'match', 'match', 'crawford', 'post'])
  const cube = (most = 2) => { const v = between(0, most); return [v, v === 0 ? 0 : pick([1, -1])] }
  if (kind === 'money' || kind === 'jacoby') return { cube: cube(), score: [0, 0], flag: kind === 'jacoby' ? 1 : 0, length: 0 }
  const length = between(3, 13)
  // The two-sided table stops at the first cube that decides the match for both
  // sides; past it the reference reads outside its table, so no record goes there.
  const top = (a, b) => Math.min(2, Math.ceil(Math.log2(length - Math.min(a, b))))
  if (kind === 'match') {
    const score = [between(0, length - 2), between(0, length - 2)]
    return { cube: cube(top(...score)), score, flag: 0, length }
  }
  const trailer = between(0, length - 2)
  const score = random() < 0.5 ? [length - 1, trailer] : [trailer, length - 1]
  return { cube: kind === 'crawford' ? [0, 0] : cube(top(...score)), score, flag: kind === 'crawford' ? 1 : 0, length }
}

for (const shape of Object.keys(SHAPES)) {
  for (let i = 0; i < 48; i++) {
    const s = stakes()
    const dice = i % 2 ? `${between(1, 6)}${between(1, 6)}` : '00'
    const xgid = `XGID=${board(shape)}:${s.cube[0]}:${s.cube[1]}:${pick([1, -1])}:${dice}:${s.score[0]}:${s.score[1]}:${s.flag}:${s.length}:10`
    if (!smart) console.log(JSON.stringify({ xgid, tier: 'quick', answer: grebe.analyze(xgid) }))
    else if (dice !== '00' && i % 4 === 1 && DEEPER.includes(shape)) console.log(JSON.stringify({ xgid, tier: 'smart', answer: grebe.analyze(xgid, { tier: 'smart' }) }))
  }
}
// The gammon hangs on a side with fifteen checkers home still needing one more
// crossing, the first checker borne off.
const last = 'XGID=--ACAACCC--------aa-----a-:1:1:1:33:3:0:0:5:10'
if (!smart) console.log(JSON.stringify({ xgid: last, tier: 'quick', answer: grebe.analyze(last) }))
grebe.close()
