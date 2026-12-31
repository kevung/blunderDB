/**
 * PanelTable.test.js — the table the list panels share: sortable header
 * cycling through nextSort, row selection, j/k navigation that scrolls the
 * reached row into view, the empty state, and the two pure helpers.
 */
import { must } from './helpers/must.js';
import { describe, test, expect, vi, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick, createRawSnippet } from 'svelte';
import PanelTable, { navigationDelta, stepSelection } from '../components/panels/PanelTable.svelte';

const ROWS = [
    { id: 1, name: 'Ann' },
    { id: 2, name: 'Bob' },
    { id: 3, name: 'Cid' }
];
const COLUMNS = [
    { key: 'name', label: 'Name', sortable: true },
    { key: 'n', label: '#', sortable: true, narrow: true, defaultDir: 'desc' },
    { key: 'actions', actions: true }
];
// A raw snippet renders a single element; one cell is enough to see the rows.
const cells = createRawSnippet(/** @param {() => { name: string }} getRow */ (getRow) => ({ render: () => `<td class="name-cell">${getRow().name}</td>` }));

afterEach(cleanup);

function mount(props = {}) {
    return render(PanelTable, { props: { rows: ROWS, columns: COLUMNS, cells, ...props } });
}

describe('stepSelection', () => {
    const key = (/** @type {{ id: number }} */ r) => r.id;
    test('steps from the selected row and stops at both ends', () => {
        expect(stepSelection(ROWS, key, 1, 1)).toBe(ROWS[1]);
        expect(stepSelection(ROWS, key, 2, -1)).toBe(ROWS[0]);
        expect(stepSelection(ROWS, key, 3, 1)).toBeNull();
        expect(stepSelection(ROWS, key, 1, -1)).toBeNull();
    });
    test('with nothing selected, forward reaches the first row and back reaches nothing', () => {
        expect(stepSelection(ROWS, key, undefined, 1)).toBe(ROWS[0]);
        expect(stepSelection(ROWS, key, null, -1)).toBeNull();
        expect(stepSelection([], key, undefined, 1)).toBeNull();
    });
});

describe('navigationDelta', () => {
    const ev = (/** @type {string} */ key, extra = {}) => new KeyboardEvent('keydown', { key, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, ...extra });
    test('j/ArrowDown step forward, k/ArrowUp back, anything else is not navigation', () => {
        expect(navigationDelta(ev('j'))).toBe(1);
        expect(navigationDelta(ev('ArrowDown'))).toBe(1);
        expect(navigationDelta(ev('k'))).toBe(-1);
        expect(navigationDelta(ev('ArrowUp'))).toBe(-1);
        expect(navigationDelta(ev('x'))).toBe(0);
        expect(navigationDelta(ev('j', { ctrlKey: true }))).toBe(0);
    });
});

describe('PanelTable', () => {
    test('renders one header per column and one row per item through the cells snippet', () => {
        const { container } = mount();
        const ths = Array.from(container.querySelectorAll('th'));
        expect(ths.map((th) => th.textContent.trim())).toEqual(['Name', '#', '']);
        expect(ths[1].classList.contains('narrow-col')).toBe(true);
        expect(ths[2].classList.contains('actions-col')).toBe(true);
        expect(Array.from(container.querySelectorAll('tbody tr td.name-cell')).map((td) => td.textContent)).toEqual(['Ann', 'Bob', 'Cid']);
        expect(container.querySelector('.empty-state')).toBeNull();
    });

    test('shows the empty state under an empty table', () => {
        const { container } = mount({ rows: [], emptyText: 'Nothing here' });
        expect(must(container.querySelector('.empty-state')).textContent.trim()).toBe('Nothing here');
    });

    test('clicking a sortable header cycles the sort: asc, desc, then (tristate) cleared', async () => {
        const { container } = mount({ sortOptions: { tristate: true } });
        const th = container.querySelector('th');
        const btn = must(th).querySelector('.sort-btn');
        const arrow = () => must(th).querySelector('.sort-arrow')?.textContent ?? null;

        expect(must(th).getAttribute('aria-sort')).toBe('none');
        await fireEvent.click(must(btn));
        expect(arrow()).toBe('▲');
        expect(must(th).getAttribute('aria-sort')).toBe('ascending');
        await fireEvent.click(must(btn));
        expect(arrow()).toBe('▼');
        expect(must(th).getAttribute('aria-sort')).toBe('descending');
        await fireEvent.click(must(btn));
        expect(arrow()).toBeNull();
        expect(must(th).getAttribute('aria-sort')).toBe('none');
    });

    test("a column's defaultDir is honoured when it is first picked", async () => {
        const { container } = mount();
        const th = container.querySelectorAll('th')[1];
        await fireEvent.click(must(th.querySelector('.sort-btn')));
        expect(must(th.querySelector('.sort-arrow')).textContent).toBe('▼');
    });

    test('the sort button is reachable from the keyboard (#204)', async () => {
        const { container } = mount();
        const btn = container.querySelector('th .sort-btn');
        expect(must(btn).hasAttribute('tabindex')).toBe(false);
        expect(/** @type {HTMLElement} */ (must(btn)).tabIndex).toBeGreaterThanOrEqual(0);
    });

    test('a non-sortable header ignores clicks', async () => {
        const { container } = mount();
        const th = container.querySelectorAll('th')[2];
        expect(th.querySelector('.sort-btn')).toBeNull();
        await fireEvent.click(th);
        expect(container.querySelector('.sort-arrow')).toBeNull();
    });

    test('the selected row carries the class the keyboard service looks for; click and double-click report the row', async () => {
        const onSelect = vi.fn();
        const onActivate = vi.fn();
        const { container } = mount({ selectedKey: 2, onSelect, onActivate });
        const rows = container.querySelectorAll('tbody tr');
        expect(rows[1].classList.contains('selected')).toBe(true);
        expect(rows[0].classList.contains('selected')).toBe(false);

        await fireEvent.click(rows[2]);
        expect(onSelect).toHaveBeenCalledWith(ROWS[2], 2, expect.any(Object));
        await fireEvent.dblClick(rows[0]);
        expect(onActivate).toHaveBeenCalledWith(ROWS[0], 0, expect.any(Object));
    });

    test('rowClass and rowAttrs decorate the rows', () => {
        const { container } = mount({
            rowClass: (/** @type {{ id: number }} */ r) => (r.id === 1 ? 'editing-row' : ''),
            rowAttrs: (/** @type {{ id: number }} */ r) => ({ title: `row ${r.id}`, tabindex: 0 })
        });
        const rows = container.querySelectorAll('tbody tr');
        expect(rows[0].classList.contains('editing-row')).toBe(true);
        expect(rows[1].classList.contains('editing-row')).toBe(false);
        expect(rows[1].getAttribute('title')).toBe('row 2');
        expect(rows[1].getAttribute('tabindex')).toBe('0');
    });

    test('navigate() selects the next row and scrolls it into view once rendered', async () => {
        const onSelect = vi.fn();
        const { container, component } = mount({ selectedKey: 1, onSelect });
        /** @type {Element[]} */
        const scrolled = [];
        container.querySelectorAll('tbody tr').forEach((tr) => (tr.scrollIntoView = vi.fn(() => scrolled.push(tr))));

        expect(component.navigate(1)).toBe(true);
        expect(onSelect).toHaveBeenCalledWith(ROWS[1], 1);
        await tick();
        await tick();
        expect(scrolled).toEqual([container.querySelectorAll('tbody tr')[1]]);

        expect(component.navigate(-1)).toBe(false); // the first row is selected: nothing before it
        expect(onSelect).toHaveBeenCalledTimes(1);
    });

    test('scrollToSelected() targets the selected row with the requested block', async () => {
        const { container, component } = mount({ selectedKey: 3 });
        const tr = container.querySelectorAll('tbody tr')[2];
        tr.scrollIntoView = vi.fn();
        component.scrollToSelected('center');
        await tick();
        await tick();
        expect(tr.scrollIntoView).toHaveBeenCalledWith({ behavior: 'smooth', block: 'center' });
    });
});

describe('virtualization', () => {
    const BIG = Array.from({ length: 50000 }, (_, i) => ({ id: i + 1, name: `P${i + 1}` }));

    test('50 000 rows render only a window plus buffer', () => {
        const { container } = mount({ rows: BIG });
        const rendered = container.querySelectorAll('tbody tr:not(.spacer)').length;
        expect(rendered).toBeGreaterThan(0);
        expect(rendered).toBeLessThanOrEqual(Math.ceil(600 / 28) + 2 * 10);
        expect(container.querySelector('tr.spacer')).not.toBeNull();
    });

    test('a list of exactly 200 rows is windowed', () => {
        const rows = BIG.slice(0, 200);
        const { container } = mount({ rows });
        expect(container.querySelectorAll('tbody tr:not(.spacer)').length).toBeLessThan(200);
        expect(container.querySelector('tr.spacer')).not.toBeNull();
    });

    test('a list of 199 rows is rendered whole', () => {
        const { container } = mount({ rows: BIG.slice(0, 199) });
        expect(container.querySelectorAll('tbody tr').length).toBe(199);
        expect(container.querySelector('tr.spacer')).toBeNull();
    });

    test('a short list is rendered whole, without spacers', () => {
        const { container } = mount();
        expect(container.querySelectorAll('tbody tr').length).toBe(3);
        expect(container.querySelector('tr.spacer')).toBeNull();
    });

    test('navigation crosses the window and the row is scrolled to', async () => {
        const onSelect = vi.fn();
        const { component, container } = mount({ rows: BIG, selectedKey: 100, onSelect });
        expect(component.navigate(1)).toBe(true);
        expect(onSelect).toHaveBeenCalledWith(BIG[100], 100);
        await tick();
        await tick();
        const scroll = container.querySelector('.scroll');
        expect(must(scroll).scrollTop).toBeGreaterThan(0);
    });

    test('scrolling shifts the window and passes absolute indexes to the cells', async () => {
        const { container } = mount({ rows: BIG });
        const scroll = container.querySelector('.scroll');
        must(scroll).scrollTop = 28 * 20000;
        await fireEvent.scroll(must(scroll));
        const names = [...container.querySelectorAll('.name-cell')].map((e) => e.textContent);
        expect(names).toContain('P20001');
        expect(names).not.toContain('P1');
    });

    test('a drag reorder reports data indexes, not DOM positions, in a scrolled window', async () => {
        const onReorder = vi.fn();
        const { container } = mount({ rows: BIG, onReorder });
        const scroll = container.querySelector('.scroll');
        must(scroll).scrollTop = 28 * 20000;
        await fireEvent.scroll(must(scroll));
        const trs = [...container.querySelectorAll('tbody > tr')];
        // Lay the rendered rows out one under the other, spacers included.
        trs.forEach((tr, i) => {
            tr.getBoundingClientRect = () => ({ top: i * 28, bottom: (i + 1) * 28, left: 0, right: 100, height: 28, width: 100, x: 0, y: i * 28, toJSON: () => ({}) });
        });
        const data = trs.filter((tr) => !tr.classList.contains('spacer'));
        const lead = trs.indexOf(data[0]);
        const down = (/** @type {number} */ y) => new PointerEvent('pointerdown', { bubbles: true, cancelable: true, pointerId: 1, button: 0, clientY: y, clientX: 0 });
        const win = (/** @type {string} */ type, /** @type {number} */ y) => window.dispatchEvent(new PointerEvent(type, { bubbles: true, cancelable: true, pointerId: 1, clientY: y, clientX: 20 }));
        const names = data.map((tr) => tr.textContent);
        const from = 12;
        const to = 15;
        data[from].dispatchEvent(down((lead + from) * 28 + 5));
        win('pointermove', (lead + to) * 28 + 5);
        win('pointerup', (lead + to) * 28 + 5);
        const index = (/** @type {string} */ name) => Number(name.slice(1)) - 1;
        expect(onReorder).toHaveBeenCalledWith(index(names[from]), index(names[to]));
        expect(index(names[from])).toBeGreaterThan(19000);
    });
});

describe('the elastic column', () => {
    const elastic = (/** @type {HTMLElement} */ container) => [...container.querySelectorAll('th')].findIndex((th) => th.classList.contains('elastic-col'));

    test('a table of short columns gives the slack to its last non-action column', () => {
        const { container } = mount({
            columns: [
                { key: 'i', narrow: true },
                { key: 'id', narrow: true },
                { key: 'actions', actions: true }
            ]
        });
        expect(elastic(container)).toBe(1);
    });

    test('a named column wins; a free text column needs no help', () => {
        expect(elastic(mount({ columns: [{ key: 'a' }, { key: 'b', elastic: true }] }).container)).toBe(1);
        cleanup();
        expect(elastic(mount().container)).toBe(-1);
    });
});

describe('a table with a view id (ADR-0090)', () => {
    const VIEW_ROWS = [
        { id: 1, name: 'Ann', n: 5 },
        { id: 2, name: 'Bob', n: 50 },
        { id: 3, name: 'Cid', n: 500 }
    ];
    /** @type {{ key: string, label: string, sortable: boolean, filter: 'text' | 'number', defaultDir?: string }[]} */
    const VIEW_COLUMNS = [
        { key: 'name', label: 'Name', sortable: true, filter: 'text' },
        { key: 'n', label: 'N', sortable: true, filter: 'number', defaultDir: 'desc' }
    ];
    const shown = (/** @type {HTMLElement} */ c) => [...c.querySelectorAll('td.name-cell')].map((td) => td.textContent);

    afterEach(() => {
        delete (/** @type {any} */ (window).go);
    });

    /** @param {Record<string, any>} [stored] */
    async function mountView(stored = {}, viewId = 'test.view') {
        const { resetTableViews } = await import('../stores/tableViewStore.js');
        resetTableViews();
        const save = vi.fn(() => Promise.resolve());
        /** @type {any} */ (window).go = { main: { Config: { GetTableSorts: () => Promise.resolve(stored), SaveTableSort: save } } };
        const r = render(PanelTable, { props: { rows: VIEW_ROWS, columns: VIEW_COLUMNS, cells, viewId } });
        await new Promise((res) => setTimeout(res, 0));
        await tick();
        return { ...r, save };
    }

    test('Shift+click adds a criterion: ranked in the header, applied in order, kept for the next mount', async () => {
        await mountView();
        const rows = [
            { id: 1, name: 'Ann', n: 5 },
            { id: 2, name: 'Bob', n: 5 },
            { id: 3, name: 'Cid', n: 500 }
        ];
        const { container: c } = render(PanelTable, { props: /** @type {any} */ ({ rows, columns: VIEW_COLUMNS, cells, viewId: 'test.multi' }) });
        const [nameTh, nTh] = c.querySelectorAll('thead tr:first-child th');
        await fireEvent.click(must(nTh.querySelector('.sort-btn')));
        await fireEvent.click(must(nameTh.querySelector('.sort-btn')), { shiftKey: true });
        await fireEvent.click(must(nameTh.querySelector('.sort-btn')), { shiftKey: true });
        expect(shown(c)).toEqual(['Cid', 'Bob', 'Ann']);
        expect(must(nTh.querySelector('.sort-rank')).textContent).toBe('1');
        expect(must(nameTh.querySelector('.sort-rank')).textContent).toBe('2');
        expect(nameTh.getAttribute('aria-sort')).toBe('descending');
        await fireEvent.click(must(nameTh.querySelector('.sort-btn')));
        expect(c.querySelector('.sort-rank')).toBeNull();
    });

    test('a filter row under the header narrows the rows, one field per filterable column', async () => {
        const { container, getByLabelText } = await mountView();
        expect(container.querySelectorAll('tr.filter-row input')).toHaveLength(2);
        await fireEvent.input(getByLabelText('N'), { target: { value: '>=50' } });
        expect(shown(container)).toEqual(['Bob', 'Cid']);
        await fireEvent.input(getByLabelText('Name'), { target: { value: 'c' } });
        expect(shown(container)).toEqual(['Cid']);
    });

    test('an unreadable numeric filter is flagged and filters nothing', async () => {
        const { container, getByLabelText } = await mountView();
        const field = getByLabelText('N');
        await fireEvent.input(field, { target: { value: '>>' } });
        expect(field.getAttribute('aria-invalid')).toBe('true');
        expect(shown(container)).toEqual(['Ann', 'Bob', 'Cid']);
    });

    test('filtering everything out offers to clear the filters', async () => {
        const { container, getByLabelText, getByTestId } = await mountView();
        await fireEvent.input(getByLabelText('Name'), { target: { value: 'zzz' } });
        expect(shown(container)).toEqual([]);
        await fireEvent.click(getByTestId('empty-clear'));
        expect(shown(container)).toEqual(['Ann', 'Bob', 'Cid']);
    });

    test('the remembered sort is restored, and a header click is saved', async () => {
        const { container, getAllByRole, save } = await mountView({ 'test.view': { column: 'n', direction: 'desc' } });
        expect(shown(container)).toEqual(['Cid', 'Bob', 'Ann']);
        await fireEvent.click(must(getAllByRole('button').find((b) => b.textContent?.startsWith('Name'))));
        await new Promise((res) => setTimeout(res, 0));
        expect(shown(container)).toEqual(['Ann', 'Bob', 'Cid']);
        expect(save).toHaveBeenCalledWith('test.view', 'name', 'asc');
    });

    test('a remembered column the table no longer has is ignored', async () => {
        const { container } = await mountView({ 'test.view': { column: 'gone', direction: 'desc' } });
        expect(shown(container)).toEqual(['Ann', 'Bob', 'Cid']);
    });

    test('without a view id there is no filter row', () => {
        const { container } = render(PanelTable, { props: { rows: VIEW_ROWS, columns: VIEW_COLUMNS, cells } });
        expect(container.querySelector('tr.filter-row')).toBeNull();
    });
});

describe('the row menu', () => {
    test('is rebuilt once rowMenuSettled resolves', async () => {
        let studied = false;
        /** @type {(v?: unknown) => void} */
        let settle = () => {};
        const settled = new Promise((resolve) => (settle = resolve));
        const rowMenu = vi.fn(() =>
            studied
                ? [{ label: 'Mark', onClick: () => {} }]
                : [
                      { label: 'Mark', onClick: () => {} },
                      { label: 'Unstudied', onClick: () => {} }
                  ]
        );
        const { container, queryByTestId } = mount({ rowMenu, rowMenuSettled: () => settled });

        await fireEvent.contextMenu(must(container.querySelector('tbody tr')));
        expect(must(queryByTestId('row-menu')).querySelectorAll('[role="menuitem"]').length).toBe(2);

        studied = true;
        settle(undefined);
        await settled;
        await tick();
        const labels = Array.from(must(queryByTestId('row-menu')).querySelectorAll('[role="menuitem"]')).map((b) => (b.textContent ?? '').trim());
        expect(labels).toEqual(['Mark']);
    });
});

// The first click opens a detail pane, the list reflows, and the second click
// of the double-click falls on whatever is now under the pointer.
describe('PanelTable — double-click across a reflow', () => {
    /** @param {Element} el @param {number} detail */
    async function press(el, detail) {
        await fireEvent.mouseDown(el, { detail });
        await fireEvent.click(el, { detail });
    }

    function setup() {
        const onSelect = vi.fn();
        const onActivate = vi.fn();
        const { container } = mount({ onSelect, onActivate });
        const rows = () => container.querySelectorAll('tbody tr');
        const selected = () => onSelect.mock.calls.map((c) => c[0].id);
        const activated = () => onActivate.mock.calls.map((c) => c[0].id);
        return { rows, selected, activated };
    }

    test('the second click on another row acts on the first one', async () => {
        const { rows, selected, activated } = setup();
        await press(rows()[0], 1);
        await press(rows()[1], 2);
        await fireEvent.dblClick(rows()[1], { detail: 2 });
        expect(selected()).toEqual([1, 1]);
        expect(activated()).toEqual([1]);
    });

    test('the first row gone from the DOM in between still takes the gesture', async () => {
        const onActivate = vi.fn();
        const { container, rerender } = mount({ onSelect: vi.fn(), onActivate });
        const first = container.querySelector('tbody tr');
        await press(must(first), 1);
        await rerender({ rows: ROWS.slice(1) });
        expect(must(first).isConnected).toBe(false);
        const under = must(container.querySelector('tbody tr'));
        await press(under, 2);
        await fireEvent.dblClick(under, { detail: 2 });
        expect(onActivate.mock.calls.map((c) => c[0].id)).toEqual([1]);
    });

    test('the second click outside the list reaches nothing else', async () => {
        const { rows, activated } = setup();
        const pane = document.body.appendChild(document.createElement('button'));
        const onPane = vi.fn();
        pane.addEventListener('click', onPane);
        pane.addEventListener('dblclick', onPane);
        await press(rows()[0], 1);
        await press(pane, 2);
        await fireEvent.dblClick(pane, { detail: 2 });
        expect(onPane).not.toHaveBeenCalled();
        expect(activated()).toEqual([1]);
        // A fresh click there is its own gesture again.
        await press(pane, 1);
        await press(pane, 2);
        expect(onPane).toHaveBeenCalledTimes(2);
        pane.remove();
    });
});
