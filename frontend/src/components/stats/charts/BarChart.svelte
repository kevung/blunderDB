<script>
    import { loadChart } from './chartjs.js';
    import { chartPalette } from './palette.js';

    /**
     * @typedef {Object} BarChartProps
     * @property {string[]} labels
     * @property {import('chart.js').ChartDataset<'bar'>[]} datasets
     * @property {import('chart.js').ChartOptions<'bar'>} [options]
     * @property {(dataIndex: number, datasetIndex: number) => void} [onBarClick]
     */

    let { labels, datasets, options = {}, onBarClick } = $props();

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

        if (chart) {
            chart.destroy();
            chart = null;
        }

        // Read inside the effect: a top-level `const` would freeze the first `datasets`.
        const pal = $chartPalette;
        /** @type {import('chart.js').ChartOptions<'bar'>} */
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
                y: { grid: { color: pal.grid }, ticks: { color: pal.textMuted }, beginAtZero: true }
            }
        };

        const mergedOptions = deepMerge(baseOptions, options ?? {});

        chart = new Chart(canvas, {
            type: 'bar',
            data: { labels: labels ?? [], datasets: datasets ?? [] },
            options: {
                ...mergedOptions,
                onClick: onBarClick
                    ? (_evt, elements) => {
                          if (elements.length > 0) {
                              const { datasetIndex, index } = elements[0];
                              onBarClick(index, datasetIndex);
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
