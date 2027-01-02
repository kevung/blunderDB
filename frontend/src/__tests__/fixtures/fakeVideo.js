/**
 * The clock a test hands the Transcription panel in place of a player: jsdom plays no
 * media, so the instant is set by hand and the seeks and toggles are recorded.
 */
export const fakeVideo = {
    /** @type {number | null} */
    now: null,
    /** @type {number | null} the instant the player was mounted at */
    startMs: null,
    /** @type {number[]} */
    seeks: [],
    toggles: 0,
    playing: false,
    /** @type {number | null} */
    duration: null,
    /** @type {number[]} */
    rateSteps: [],
    /** @type {((c: any) => void) | null} the panel's hand on a calibration being retained */
    oncalibration: null,
    /** @type {((path: string) => void) | null} */
    onrelocate: null,
    /** @type {'mux' | 'muxRepairing' | null} what the pane knows of a file whose seeks fail */
    muxProblem: null,
    reset() {
        this.now = null;
        this.startMs = null;
        this.seeks = [];
        this.toggles = 0;
        this.playing = false;
        this.duration = null;
        this.rateSteps = [];
        this.oncalibration = null;
        this.onrelocate = null;
        this.muxProblem = null;
    }
};
