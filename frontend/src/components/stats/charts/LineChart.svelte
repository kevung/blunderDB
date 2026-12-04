<script>
    import { loadChart } from './chartjs.js';
    import { chartPalette } from './palette.js';

    /**
     * @typedef {Object} LineChartProps
     * @property {string[]} labels
     * @property {import('chart.js').ChartDataset<'line'>[]} datasets
     * @property {import('chart.js').ChartOptions<'line'>} [options]
     * @property {import('chart.js').Plugin[]} [plugins]    Per-chart plugins (e.g. grade-band backgrounds).
     * @property {(dataIndex: number, datasetIndex: number, nativeEvent: MouseEvent) => void} [onPointClick]
     */

    let { labels, datasets, options = {}, plugins = [], onPointClick = undefined } = $props();

    /** @type {HTMLCanvasElement} */
    let canvas;
    /** @type {import('chart.js').Chart | null} */
    let chart = null;
    /**
     * The chart.js class once its chunk has arrived; the canvas stays blank
     * until then and the drawing effect below waits for it.
     * @type {typeof import('chart.js').Chart | null}
     */
    let Chart = $state.raw(null);

    $effect(() => {
        let cancelled = false;
        loadChart().then((C) => {
            if (!cancelled && C) Chart = C;
        });
        return () => {
            cancelled = true;
        };
    });

    $effect(() => {
        if (!canvas || !Chart) return;

        // Destroy previous instance when reactive inputs change
        if (chart) {
            chart.destroy();
            chart = null;
        }

        // Read inside the effect: a top-level `const` would freeze the first `datasets`.
        const pal = $chartPalette;
        /** @type {import('chart.js').ChartOptions<'line'>} */
        const baseOptions = {
            color: pal.textMuted,
            responsive: true,
            maintainAspectRatio: false,
            plugins: {
                legend: { display: datasets?.length > 1 },
                tooltip: { mode: 'index', intersect: false }
            },
            scales: {
                x: { grid: { color: pal.grid }, ticks: { color: pal.textMuted } },
                y: { grid: { color: pal.grid }, ticks: { color: pal.textMuted }, beginAtZero: false }
            }
        };

        const mergedOptions = deepMerge(baseOptions, options ?? {});

        chart = new Chart(canvas, {
            type: 'line',
            data: { labels: labels ?? [], datasets: datasets ?? [] },
            plugins: plugins ?? [],
            options: {
                ...mergedOptions,
                onClick: onPointClick
                    ? (evt, elements) => {
                          if (elements.length > 0) {
                              const { datasetIndex, index } = elements[0];
                              onPointClick(index, datasetIndex, evt?.native);
                          }
                      }
                    : undefined
            }
        });

        return () => {
            chart?.destroy();
            chart = null;
        };
    });

    /** Shallow-merge two option objects (one level deep). */
    /**
     * @template {Record<string, unknown>} T
     * @param {T} base
     * @param {Record<string, unknown>} override
     * @returns {T}
     */
    function deepMerge(base, override) {
        /** @type {Record<string, unknown>} */
        const result = { ...base };
        for (const key of Object.keys(override)) {
            const over = override[key];
            const under = base[key];
            if (over && typeof over === 'object' && !Array.isArray(over) && under) {
                result[key] = deepMerge(/** @type {Record<string, unknown>} */ (under), /** @type {Record<string, unknown>} */ (over));
            } else {
                result[key] = over;
            }
        }
        return /** @type {T} */ (result);
    }
</script>

<canvas bind:this={canvas}></canvas>
