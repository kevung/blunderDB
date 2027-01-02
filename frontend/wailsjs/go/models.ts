export namespace analyst {
	
	export class Settings {
	    engine: string;
	    level: string;
	    pruneK: number;
	    candidates: number;
	    unchosen?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engine = source["engine"];
	        this.level = source["level"];
	        this.pruneK = source["pruneK"];
	        this.candidates = source["candidates"];
	        this.unchosen = source["unchosen"];
	    }
	}

}

export namespace apkg {
	
	export class Result {
	    name: string;
	    notes: number;
	    total: number;
	    truncated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.notes = source["notes"];
	        this.total = source["total"];
	        this.truncated = source["truncated"];
	    }
	}

}

export namespace assist {
	
	export class Event {
	    t0: number;
	    t1: number;
	
	    static createFrom(source: any = {}) {
	        return new Event(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.t0 = source["t0"];
	        this.t1 = source["t1"];
	    }
	}
	export class Verdict {
	    steps: domain.CheckerStep[];
	    state: string;
	    reason?: string;
	    ms: number;
	    answered: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Verdict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.steps = this.convertValues(source["steps"], domain.CheckerStep);
	        this.state = source["state"];
	        this.reason = source["reason"];
	        this.ms = source["ms"];
	        this.answered = source["answered"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class View {
	    homeRight: boolean;
	    player1Bottom: boolean;
	    player1Light: boolean;
	
	    static createFrom(source: any = {}) {
	        return new View(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.homeRight = source["homeRight"];
	        this.player1Bottom = source["player1Bottom"];
	        this.player1Light = source["player1Light"];
	    }
	}
	export class PlayAnswer {
	    oriented: boolean;
	    view: View;
	    verdict: Verdict;
	
	    static createFrom(source: any = {}) {
	        return new PlayAnswer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.oriented = source["oriented"];
	        this.view = this.convertValues(source["view"], View);
	        this.verdict = this.convertValues(source["verdict"], Verdict);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Reading {
	    ms: number;
	    points: number[];
	    bar: number[];
	    seen: number[];
	    notFound?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Reading(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ms = source["ms"];
	        this.points = source["points"];
	        this.bar = source["bar"];
	        this.seen = source["seen"];
	        this.notFound = source["notFound"];
	    }
	}
	export class PlayRequest {
	    position: domain.Position;
	    view: View;
	    known?: Reading;
	    readings: Reading[];
	
	    static createFrom(source: any = {}) {
	        return new PlayRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.position = this.convertValues(source["position"], domain.Position);
	        this.view = this.convertValues(source["view"], View);
	        this.known = this.convertValues(source["known"], Reading);
	        this.readings = this.convertValues(source["readings"], Reading);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	

}

export namespace assistant {
	
	export class Entry {
	    kind: string;
	    text?: string;
	    tool?: string;
	    args?: string;
	    result?: string;
	    free?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.text = source["text"];
	        this.tool = source["tool"];
	        this.args = source["args"];
	        this.result = source["result"];
	        this.free = source["free"];
	    }
	}
	export class Pending {
	    tool: string;
	    title: string;
	    args: string;
	
	    static createFrom(source: any = {}) {
	        return new Pending(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tool = source["tool"];
	        this.title = source["title"];
	        this.args = source["args"];
	    }
	}
	export class Preset {
	    id: string;
	    name: string;
	    baseURL: string;
	    model: string;
	    remote: boolean;
	    needsKey: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Preset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.baseURL = source["baseURL"];
	        this.model = source["model"];
	        this.remote = source["remote"];
	        this.needsKey = source["needsKey"];
	    }
	}
	export class Turn {
	    entries: Entry[];
	    pending?: Pending;
	
	    static createFrom(source: any = {}) {
	        return new Turn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entries = this.convertValues(source["entries"], Entry);
	        this.pending = this.convertValues(source["pending"], Pending);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace batch {
	
	export class Scope {
	    matches?: number[];
	    tournaments?: number[];
	    positions?: number[];
	    query?: string;
	    cover?: string;
	
	    static createFrom(source: any = {}) {
	        return new Scope(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matches = source["matches"];
	        this.tournaments = source["tournaments"];
	        this.positions = source["positions"];
	        this.query = source["query"];
	        this.cover = source["cover"];
	    }
	}

}

export namespace capture {
	
	export class Doubt {
	    field: string;
	    point: number;
	    reason: string;
	    shape?: string;
	
	    static createFrom(source: any = {}) {
	        return new Doubt(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.field = source["field"];
	        this.point = source["point"];
	        this.reason = source["reason"];
	        this.shape = source["shape"];
	    }
	}
	export class Reading {
	    position: domain.Position;
	    software: string;
	    fit: number;
	    board: image.Rectangle;
	    unread: string[];
	    doubts: Doubt[];
	
	    static createFrom(source: any = {}) {
	        return new Reading(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.position = this.convertValues(source["position"], domain.Position);
	        this.software = source["software"];
	        this.fit = source["fit"];
	        this.board = this.convertValues(source["board"], image.Rectangle);
	        this.unread = source["unread"];
	        this.doubts = this.convertValues(source["doubts"], Doubt);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace compare {
	
	export class Bucket {
	    compared: number;
	    sameBest: number;
	    costMean: number;
	
	    static createFrom(source: any = {}) {
	        return new Bucket(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.compared = source["compared"];
	        this.sameBest = source["sameBest"];
	        this.costMean = source["costMean"];
	    }
	}
	export class Disagreement {
	    positionId: number;
	    kind: string;
	    phase: string;
	    stored: string;
	    computed: string;
	    engine: string;
	    cost: number;
	
	    static createFrom(source: any = {}) {
	        return new Disagreement(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.positionId = source["positionId"];
	        this.kind = source["kind"];
	        this.phase = source["phase"];
	        this.stored = source["stored"];
	        this.computed = source["computed"];
	        this.engine = source["engine"];
	        this.cost = source["cost"];
	    }
	}
	export class Report {
	    engine: string;
	    level: string;
	    compared: number;
	    refused: number;
	    failed: number;
	    sameBest: number;
	    checkerCompared: number;
	    checkerSameBest: number;
	    cubeCompared: number;
	    cubeSameBest: number;
	    costMean: number;
	    costP50: number;
	    costP95: number;
	    costMax: number;
	    overThreshold: number;
	    byPhase: Record<string, Bucket>;
	    worst?: Disagreement[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engine = source["engine"];
	        this.level = source["level"];
	        this.compared = source["compared"];
	        this.refused = source["refused"];
	        this.failed = source["failed"];
	        this.sameBest = source["sameBest"];
	        this.checkerCompared = source["checkerCompared"];
	        this.checkerSameBest = source["checkerSameBest"];
	        this.cubeCompared = source["cubeCompared"];
	        this.cubeSameBest = source["cubeSameBest"];
	        this.costMean = source["costMean"];
	        this.costP50 = source["costP50"];
	        this.costP95 = source["costP95"];
	        this.costMax = source["costMax"];
	        this.overThreshold = source["overThreshold"];
	        this.byPhase = this.convertValues(source["byPhase"], Bucket, true);
	        this.worst = this.convertValues(source["worst"], Disagreement);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace database {
	
	export class BlunderEntry {
	    PositionID: number;
	    MatchID: number;
	    TournamentID: number;
	    ErrorMP: number;
	    MWCLoss: number;
	    Description: string;
	    DecisionType: number;
	    MatchDate: string;
	    PlayerNames: string;
	    PlayedMove?: string;
	
	    static createFrom(source: any = {}) {
	        return new BlunderEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.PositionID = source["PositionID"];
	        this.MatchID = source["MatchID"];
	        this.TournamentID = source["TournamentID"];
	        this.ErrorMP = source["ErrorMP"];
	        this.MWCLoss = source["MWCLoss"];
	        this.Description = source["Description"];
	        this.DecisionType = source["DecisionType"];
	        this.MatchDate = source["MatchDate"];
	        this.PlayerNames = source["PlayerNames"];
	        this.PlayedMove = source["PlayedMove"];
	    }
	}
	export class CarriedDocument {
	    releve: string;
	    carried: document.Carried;
	    warning?: string;
	
	    static createFrom(source: any = {}) {
	        return new CarriedDocument(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.releve = source["releve"];
	        this.carried = this.convertValues(source["carried"], document.Carried);
	        this.warning = source["warning"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Collection {
	    id: number;
	    name: string;
	    description: string;
	    sortOrder: number;
	    createdAt: string;
	    updatedAt: string;
	    positionCount: number;
	    filterQuery: string;
	
	    static createFrom(source: any = {}) {
	        return new Collection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.sortOrder = source["sortOrder"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.positionCount = source["positionCount"];
	        this.filterQuery = source["filterQuery"];
	    }
	}
	export class ConstraintViolation {
	    name: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new ConstraintViolation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.count = source["count"];
	    }
	}
	export class CounterDrift {
	    matches_with_wrong_game_count: number;
	    games_with_wrong_move_count: number;
	    worst_game_count_gap: number;
	    worst_move_count_gap: number;
	
	    static createFrom(source: any = {}) {
	        return new CounterDrift(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matches_with_wrong_game_count = source["matches_with_wrong_game_count"];
	        this.games_with_wrong_move_count = source["games_with_wrong_move_count"];
	        this.worst_game_count_gap = source["worst_game_count_gap"];
	        this.worst_move_count_gap = source["worst_move_count_gap"];
	    }
	}
	export class CubeActionStats {
	    Action: string;
	    PR: number;
	    MWC: number;
	    NumDecisions: number;
	    BlunderCount: number;
	
	    static createFrom(source: any = {}) {
	        return new CubeActionStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Action = source["Action"];
	        this.PR = source["PR"];
	        this.MWC = source["MWC"];
	        this.NumDecisions = source["NumDecisions"];
	        this.BlunderCount = source["BlunderCount"];
	    }
	}
	export class CubeAnswerCounts {
	    Right: number;
	    WrongPass: number;
	    WrongPassMP: number;
	    WrongTake: number;
	    WrongTakeMP: number;
	
	    static createFrom(source: any = {}) {
	        return new CubeAnswerCounts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Right = source["Right"];
	        this.WrongPass = source["WrongPass"];
	        this.WrongPassMP = source["WrongPassMP"];
	        this.WrongTake = source["WrongTake"];
	        this.WrongTakeMP = source["WrongTakeMP"];
	    }
	}
	export class CubeOfferCounts {
	    Right: number;
	    Missed: number;
	    MissedMP: number;
	    Premature: number;
	    PrematureMP: number;
	
	    static createFrom(source: any = {}) {
	        return new CubeOfferCounts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Right = source["Right"];
	        this.Missed = source["Missed"];
	        this.MissedMP = source["MissedMP"];
	        this.Premature = source["Premature"];
	        this.PrematureMP = source["PrematureMP"];
	    }
	}
	export class CubeDirections {
	    Offer: CubeOfferCounts;
	    Answer: CubeAnswerCounts;
	
	    static createFrom(source: any = {}) {
	        return new CubeDirections(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Offer = this.convertValues(source["Offer"], CubeOfferCounts);
	        this.Answer = this.convertValues(source["Answer"], CubeAnswerCounts);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Database {
	
	
	    static createFrom(source: any = {}) {
	        return new Database(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	
	    }
	}
	export class DuelOffer {
	    cadences: duel.Cadence[];
	    botLevels: string[];
	
	    static createFrom(source: any = {}) {
	        return new DuelOffer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cadences = this.convertValues(source["cadences"], duel.Cadence);
	        this.botLevels = source["botLevels"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DuelState {
	    state?: duel.State;
	    sheet: transcript.Annotated;
	    conflict: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DuelState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = this.convertValues(source["state"], duel.State);
	        this.sheet = this.convertValues(source["sheet"], transcript.Annotated);
	        this.conflict = source["conflict"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ErrorBucket {
	    MinMP: number;
	    MaxMP: number;
	    Count: number;
	
	    static createFrom(source: any = {}) {
	        return new ErrorBucket(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.MinMP = source["MinMP"];
	        this.MaxMP = source["MaxMP"];
	        this.Count = source["Count"];
	    }
	}
	export class GameTypeStats {
	    GameType: string;
	    PR: number;
	    PRInterval: domain.Interval;
	    NumDecisions: number;
	    BlunderCount: number;
	
	    static createFrom(source: any = {}) {
	        return new GameTypeStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.GameType = source["GameType"];
	        this.PR = source["PR"];
	        this.PRInterval = this.convertValues(source["PRInterval"], domain.Interval);
	        this.NumDecisions = source["NumDecisions"];
	        this.BlunderCount = source["BlunderCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ImportFilesOptions {
	    Workers: number;
	    FilesPerTx: number;
	
	    static createFrom(source: any = {}) {
	        return new ImportFilesOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Workers = source["Workers"];
	        this.FilesPerTx = source["FilesPerTx"];
	    }
	}
	export class IndividualSaveResult {
	    id: number;
	    existed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new IndividualSaveResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.existed = source["existed"];
	    }
	}
	export class MatchPlayerDetailStats {
	    total_decisions: number;
	    total_errors: number;
	    total_blunders: number;
	    total_equity_error: number;
	    pr: number;
	    mwc_loss: number;
	    mwc7: domain.MWC7;
	    checker_decisions: number;
	    checker_errors: number;
	    checker_blunders: number;
	    checker_equity_error: number;
	    pr_checker: number;
	    checker_mwc_loss: number;
	    double_decisions: number;
	    double_errors: number;
	    double_blunders: number;
	    double_equity_error: number;
	    double_mwc_loss: number;
	    take_decisions: number;
	    take_errors: number;
	    take_blunders: number;
	    take_equity_error: number;
	    take_mwc_loss: number;
	    pr_cube: number;
	    cube_mwc_loss: number;
	    snowie_er: number;
	
	    static createFrom(source: any = {}) {
	        return new MatchPlayerDetailStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total_decisions = source["total_decisions"];
	        this.total_errors = source["total_errors"];
	        this.total_blunders = source["total_blunders"];
	        this.total_equity_error = source["total_equity_error"];
	        this.pr = source["pr"];
	        this.mwc_loss = source["mwc_loss"];
	        this.mwc7 = this.convertValues(source["mwc7"], domain.MWC7);
	        this.checker_decisions = source["checker_decisions"];
	        this.checker_errors = source["checker_errors"];
	        this.checker_blunders = source["checker_blunders"];
	        this.checker_equity_error = source["checker_equity_error"];
	        this.pr_checker = source["pr_checker"];
	        this.checker_mwc_loss = source["checker_mwc_loss"];
	        this.double_decisions = source["double_decisions"];
	        this.double_errors = source["double_errors"];
	        this.double_blunders = source["double_blunders"];
	        this.double_equity_error = source["double_equity_error"];
	        this.double_mwc_loss = source["double_mwc_loss"];
	        this.take_decisions = source["take_decisions"];
	        this.take_errors = source["take_errors"];
	        this.take_blunders = source["take_blunders"];
	        this.take_equity_error = source["take_equity_error"];
	        this.take_mwc_loss = source["take_mwc_loss"];
	        this.pr_cube = source["pr_cube"];
	        this.cube_mwc_loss = source["cube_mwc_loss"];
	        this.snowie_er = source["snowie_er"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MatchDetailStats {
	    match_id: number;
	    player1: MatchPlayerDetailStats;
	    player2: MatchPlayerDetailStats;
	
	    static createFrom(source: any = {}) {
	        return new MatchDetailStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.match_id = source["match_id"];
	        this.player1 = this.convertValues(source["player1"], MatchPlayerDetailStats);
	        this.player2 = this.convertValues(source["player2"], MatchPlayerDetailStats);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class MatchRepair {
	    match_id: number;
	    file_path: string;
	    swapped: boolean;
	    before: ingest.RepairCounts;
	    after: ingest.RepairCounts;
	    changed_moves: number;
	    rehomed_comments: number;
	    kept_comments: number;
	    dry_run: boolean;
	    player1_name: string;
	    player2_name: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new MatchRepair(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.match_id = source["match_id"];
	        this.file_path = source["file_path"];
	        this.swapped = source["swapped"];
	        this.before = this.convertValues(source["before"], ingest.RepairCounts);
	        this.after = this.convertValues(source["after"], ingest.RepairCounts);
	        this.changed_moves = source["changed_moves"];
	        this.rehomed_comments = source["rehomed_comments"];
	        this.kept_comments = source["kept_comments"];
	        this.dry_run = source["dry_run"];
	        this.player1_name = source["player1_name"];
	        this.player2_name = source["player2_name"];
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MatchStats {
	    ID: number;
	    Date: string;
	    PlayerName: string;
	    PR: number;
	    MWC: number;
	    NumDecisions: number;
	    MWC7: domain.MWC7;
	
	    static createFrom(source: any = {}) {
	        return new MatchStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.Date = source["Date"];
	        this.PlayerName = source["PlayerName"];
	        this.PR = source["PR"];
	        this.MWC = source["MWC"];
	        this.NumDecisions = source["NumDecisions"];
	        this.MWC7 = this.convertValues(source["MWC7"], domain.MWC7);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class OrphanCounts {
	    games_without_match: number;
	    moves_without_game: number;
	    move_analyses_without_move: number;
	    analyses_without_position: number;
	    reviews_without_deck: number;
	    reviews_without_position: number;
	    training_items_without_session: number;
	
	    static createFrom(source: any = {}) {
	        return new OrphanCounts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.games_without_match = source["games_without_match"];
	        this.moves_without_game = source["moves_without_game"];
	        this.move_analyses_without_move = source["move_analyses_without_move"];
	        this.analyses_without_position = source["analyses_without_position"];
	        this.reviews_without_deck = source["reviews_without_deck"];
	        this.reviews_without_position = source["reviews_without_position"];
	        this.training_items_without_session = source["training_items_without_session"];
	    }
	}
	export class PaperArchiveImport {
	    codes: number;
	    repaired: number;
	    imported: number[];
	    duplicates: number;
	    positions: number;
	    knownPositions: number;
	    missing?: number[];
	    failed?: string[];
	
	    static createFrom(source: any = {}) {
	        return new PaperArchiveImport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.codes = source["codes"];
	        this.repaired = source["repaired"];
	        this.imported = source["imported"];
	        this.duplicates = source["duplicates"];
	        this.positions = source["positions"];
	        this.knownPositions = source["knownPositions"];
	        this.missing = source["missing"];
	        this.failed = source["failed"];
	    }
	}
	export class PhaseStats {
	    Phase: string;
	    PR: number;
	    PRInterval: domain.Interval;
	    NumDecisions: number;
	    BlunderCount: number;
	
	    static createFrom(source: any = {}) {
	        return new PhaseStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Phase = source["Phase"];
	        this.PR = source["PR"];
	        this.PRInterval = this.convertValues(source["PRInterval"], domain.Interval);
	        this.NumDecisions = source["NumDecisions"];
	        this.BlunderCount = source["BlunderCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PlayerFrequency {
	    Name: string;
	    Count: number;
	
	    static createFrom(source: any = {}) {
	        return new PlayerFrequency(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Name = source["Name"];
	        this.Count = source["Count"];
	    }
	}
	export class PlayerRow {
	    name: string;
	    matches: number;
	    wins: number;
	    losses: number;
	    decisions: number;
	    checker_decisions: number;
	    cube_decisions: number;
	    pr: number;
	    pr_checker: number;
	    pr_cube: number;
	    snowie_er: number;
	    errors: number;
	    blunders: number;
	    luck_rate_mp: number;
	    luck_known: boolean;
	    luck_rolls: number;
	    mwc7: domain.MWC7;
	
	    static createFrom(source: any = {}) {
	        return new PlayerRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.matches = source["matches"];
	        this.wins = source["wins"];
	        this.losses = source["losses"];
	        this.decisions = source["decisions"];
	        this.checker_decisions = source["checker_decisions"];
	        this.cube_decisions = source["cube_decisions"];
	        this.pr = source["pr"];
	        this.pr_checker = source["pr_checker"];
	        this.pr_cube = source["pr_cube"];
	        this.snowie_er = source["snowie_er"];
	        this.errors = source["errors"];
	        this.blunders = source["blunders"];
	        this.luck_rate_mp = source["luck_rate_mp"];
	        this.luck_known = source["luck_known"];
	        this.luck_rolls = source["luck_rolls"];
	        this.mwc7 = this.convertValues(source["mwc7"], domain.MWC7);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PositionView {
	    analysis?: domain.PositionAnalysis;
	    comment: string;
	
	    static createFrom(source: any = {}) {
	        return new PositionView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.analysis = this.convertValues(source["analysis"], domain.PositionAnalysis);
	        this.comment = source["comment"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RankedID {
	    id: number;
	    distance: number;
	
	    static createFrom(source: any = {}) {
	        return new RankedID(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.distance = source["distance"];
	    }
	}
	export class ReencodeResult {
	    Rewritten: number;
	
	    static createFrom(source: any = {}) {
	        return new ReencodeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Rewritten = source["Rewritten"];
	    }
	}
	export class RolloutPlan {
	    Positions: domain.Position[];
	
	    static createFrom(source: any = {}) {
	        return new RolloutPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Positions = this.convertValues(source["Positions"], domain.Position);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ScoreCellStats {
	    Money: boolean;
	    MoverAway: number;
	    OpponentAway: number;
	    PR: number;
	    PRInterval: domain.Interval;
	    NumDecisions: number;
	    BlunderCount: number;
	
	    static createFrom(source: any = {}) {
	        return new ScoreCellStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Money = source["Money"];
	        this.MoverAway = source["MoverAway"];
	        this.OpponentAway = source["OpponentAway"];
	        this.PR = source["PR"];
	        this.PRInterval = this.convertValues(source["PRInterval"], domain.Interval);
	        this.NumDecisions = source["NumDecisions"];
	        this.BlunderCount = source["BlunderCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SearchHistory {
	    id: number;
	    command: string;
	    position: string;
	    excludePosition: string;
	    timestamp: number;
	
	    static createFrom(source: any = {}) {
	        return new SearchHistory(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.command = source["command"];
	        this.position = source["position"];
	        this.excludePosition = source["excludePosition"];
	        this.timestamp = source["timestamp"];
	    }
	}
	export class SelectionSpec {
	    Kind: string;
	    CubeAction: string;
	    CubeCell: string;
	    BucketMinMP: number;
	    BucketMaxMP: number;
	    TournamentID: number;
	    MatchID: number;
	    LastN: number;
	    PositionID: number;
	    OnlyWithError: boolean;
	    Breakdown: string;
	    BreakdownKey: string;
	    OnlyBlunders: boolean;
	    Bias: string;
	    BiasScore: string;
	    BiasSide: string;
	    GameType: string;
	    FamilyKind: string;
	    StudiedOn: string;
	    Window: string;
	    Player: string;
	    TimeBucket: number;
	    MatchIDs: number[];
	
	    static createFrom(source: any = {}) {
	        return new SelectionSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Kind = source["Kind"];
	        this.CubeAction = source["CubeAction"];
	        this.CubeCell = source["CubeCell"];
	        this.BucketMinMP = source["BucketMinMP"];
	        this.BucketMaxMP = source["BucketMaxMP"];
	        this.TournamentID = source["TournamentID"];
	        this.MatchID = source["MatchID"];
	        this.LastN = source["LastN"];
	        this.PositionID = source["PositionID"];
	        this.OnlyWithError = source["OnlyWithError"];
	        this.Breakdown = source["Breakdown"];
	        this.BreakdownKey = source["BreakdownKey"];
	        this.OnlyBlunders = source["OnlyBlunders"];
	        this.Bias = source["Bias"];
	        this.BiasScore = source["BiasScore"];
	        this.BiasSide = source["BiasSide"];
	        this.GameType = source["GameType"];
	        this.FamilyKind = source["FamilyKind"];
	        this.StudiedOn = source["StudiedOn"];
	        this.Window = source["Window"];
	        this.Player = source["Player"];
	        this.TimeBucket = source["TimeBucket"];
	        this.MatchIDs = source["MatchIDs"];
	    }
	}
	export class SessionState {
	    lastSearchCommand: string;
	    lastSearchPosition: string;
	    lastPositionIndex: number;
	    lastPositionIds: number[];
	    hasActiveSearch: boolean;
	    viewsJSON: string;
	
	    static createFrom(source: any = {}) {
	        return new SessionState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lastSearchCommand = source["lastSearchCommand"];
	        this.lastSearchPosition = source["lastSearchPosition"];
	        this.lastPositionIndex = source["lastPositionIndex"];
	        this.lastPositionIds = source["lastPositionIds"];
	        this.hasActiveSearch = source["hasActiveSearch"];
	        this.viewsJSON = source["viewsJSON"];
	    }
	}
	export class StatsDateRange {
	    DateFrom: string;
	    DateTo: string;
	
	    static createFrom(source: any = {}) {
	        return new StatsDateRange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.DateFrom = source["DateFrom"];
	        this.DateTo = source["DateTo"];
	    }
	}
	export class StatsFilter {
	    PlayerName: string;
	    PlayerAliases: string[];
	    OpponentName?: string;
	    OpponentAliases?: string[];
	    TournamentIDs: number[];
	    DateFrom: string;
	    DateTo: string;
	    DecisionType: number;
	    MatchLength: number[];
	    AnalysisEngine?: string;
	    MinAnalysisDepth?: number;
	
	    static createFrom(source: any = {}) {
	        return new StatsFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.PlayerName = source["PlayerName"];
	        this.PlayerAliases = source["PlayerAliases"];
	        this.OpponentName = source["OpponentName"];
	        this.OpponentAliases = source["OpponentAliases"];
	        this.TournamentIDs = source["TournamentIDs"];
	        this.DateFrom = source["DateFrom"];
	        this.DateTo = source["DateTo"];
	        this.DecisionType = source["DecisionType"];
	        this.MatchLength = source["MatchLength"];
	        this.AnalysisEngine = source["AnalysisEngine"];
	        this.MinAnalysisDepth = source["MinAnalysisDepth"];
	    }
	}
	export class TagStats {
	    Tag: string;
	    PR: number;
	    PRInterval: domain.Interval;
	    NumDecisions: number;
	    BlunderCount: number;
	
	    static createFrom(source: any = {}) {
	        return new TagStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Tag = source["Tag"];
	        this.PR = source["PR"];
	        this.PRInterval = this.convertValues(source["PRInterval"], domain.Interval);
	        this.NumDecisions = source["NumDecisions"];
	        this.BlunderCount = source["BlunderCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TournamentStats {
	    ID: number;
	    Name: string;
	    Date: string;
	    PR: number;
	    MWC: number;
	    NumDecisions: number;
	    MWC7: domain.MWC7;
	
	    static createFrom(source: any = {}) {
	        return new TournamentStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.Name = source["Name"];
	        this.Date = source["Date"];
	        this.PR = source["PR"];
	        this.MWC = source["MWC"];
	        this.NumDecisions = source["NumDecisions"];
	        this.MWC7 = this.convertValues(source["MWC7"], domain.MWC7);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class StatsTotals {
	    NumPositions: number;
	    NumMatches: number;
	    NumTournaments: number;
	    NumDecisions: number;
	
	    static createFrom(source: any = {}) {
	        return new StatsTotals(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.NumPositions = source["NumPositions"];
	        this.NumMatches = source["NumMatches"];
	        this.NumTournaments = source["NumTournaments"];
	        this.NumDecisions = source["NumDecisions"];
	    }
	}
	export class StatsResult {
	    Totals: StatsTotals;
	    PRGlobal: number;
	    PRInterval: domain.Interval;
	    PRChecker: number;
	    PRCube: number;
	    PRRolling: Record<number, number>;
	    MWCGlobal: number;
	    MWCChecker: number;
	    MWCCube: number;
	    MWCRolling: Record<number, number>;
	    MWCAvailable: boolean;
	    MWC7: domain.MWC7;
	    MWC7Checker: domain.MWC7;
	    MWC7Cube: domain.MWC7;
	    SnowieGlobal: number;
	    PerTournament: TournamentStats[];
	    PerMatch: MatchStats[];
	    CubeActionBreakdown: CubeActionStats[];
	    CubeDirections: CubeDirections;
	    ErrorHistogram: ErrorBucket[];
	    TopBlunders: BlunderEntry[];
	    PerPhase: PhaseStats[];
	    PerTag: TagStats[];
	    PerScore: ScoreCellStats[];
	    PerGameType: GameTypeStats[];
	
	    static createFrom(source: any = {}) {
	        return new StatsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Totals = this.convertValues(source["Totals"], StatsTotals);
	        this.PRGlobal = source["PRGlobal"];
	        this.PRInterval = this.convertValues(source["PRInterval"], domain.Interval);
	        this.PRChecker = source["PRChecker"];
	        this.PRCube = source["PRCube"];
	        this.PRRolling = source["PRRolling"];
	        this.MWCGlobal = source["MWCGlobal"];
	        this.MWCChecker = source["MWCChecker"];
	        this.MWCCube = source["MWCCube"];
	        this.MWCRolling = source["MWCRolling"];
	        this.MWCAvailable = source["MWCAvailable"];
	        this.MWC7 = this.convertValues(source["MWC7"], domain.MWC7);
	        this.MWC7Checker = this.convertValues(source["MWC7Checker"], domain.MWC7);
	        this.MWC7Cube = this.convertValues(source["MWC7Cube"], domain.MWC7);
	        this.SnowieGlobal = source["SnowieGlobal"];
	        this.PerTournament = this.convertValues(source["PerTournament"], TournamentStats);
	        this.PerMatch = this.convertValues(source["PerMatch"], MatchStats);
	        this.CubeActionBreakdown = this.convertValues(source["CubeActionBreakdown"], CubeActionStats);
	        this.CubeDirections = this.convertValues(source["CubeDirections"], CubeDirections);
	        this.ErrorHistogram = this.convertValues(source["ErrorHistogram"], ErrorBucket);
	        this.TopBlunders = this.convertValues(source["TopBlunders"], BlunderEntry);
	        this.PerPhase = this.convertValues(source["PerPhase"], PhaseStats);
	        this.PerTag = this.convertValues(source["PerTag"], TagStats);
	        this.PerScore = this.convertValues(source["PerScore"], ScoreCellStats);
	        this.PerGameType = this.convertValues(source["PerGameType"], GameTypeStats);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class StudyImpactRow {
	    gameType: string;
	    reviewed: number;
	    prBefore: number;
	    decisionsBefore: number;
	    prAfter: number;
	    decisionsAfter: number;
	
	    static createFrom(source: any = {}) {
	        return new StudyImpactRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.gameType = source["gameType"];
	        this.reviewed = source["reviewed"];
	        this.prBefore = source["prBefore"];
	        this.decisionsBefore = source["decisionsBefore"];
	        this.prAfter = source["prAfter"];
	        this.decisionsAfter = source["decisionsAfter"];
	    }
	}
	
	
	export class TranscriptionAnalysisResume {
	    match_id: number;
	    label: string;
	    to_analyze: number;
	
	    static createFrom(source: any = {}) {
	        return new TranscriptionAnalysisResume(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.match_id = source["match_id"];
	        this.label = source["label"];
	        this.to_analyze = source["to_analyze"];
	    }
	}
	export class TranscriptionLosses {
	    match_id: number;
	    imported: boolean;
	    analyses: number;
	    comments: number;
	    draft_id: number;
	
	    static createFrom(source: any = {}) {
	        return new TranscriptionLosses(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.match_id = source["match_id"];
	        this.imported = source["imported"];
	        this.analyses = source["analyses"];
	        this.comments = source["comments"];
	        this.draft_id = source["draft_id"];
	    }
	}
	export class TranscriptionMarksSummary {
	    matches: number;
	    marks: number;
	    url_sources: number;
	    missing?: string[];
	
	    static createFrom(source: any = {}) {
	        return new TranscriptionMarksSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matches = source["matches"];
	        this.marks = source["marks"];
	        this.url_sources = source["url_sources"];
	        this.missing = source["missing"];
	    }
	}
	export class TranscriptionMark {
	    source: string;
	    match_id: number;
	    game: number;
	    move: number;
	    action: number;
	    player: number;
	    kind: string;
	    dice: number[];
	    play?: string;
	    roll_tick_ms?: number;
	    tick_ms?: number;
	    board_before: domain.Board;
	    board_after: domain.Board;
	    inconsistencies?: string[];
	
	    static createFrom(source: any = {}) {
	        return new TranscriptionMark(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.match_id = source["match_id"];
	        this.game = source["game"];
	        this.move = source["move"];
	        this.action = source["action"];
	        this.player = source["player"];
	        this.kind = source["kind"];
	        this.dice = source["dice"];
	        this.play = source["play"];
	        this.roll_tick_ms = source["roll_tick_ms"];
	        this.tick_ms = source["tick_ms"];
	        this.board_before = this.convertValues(source["board_before"], domain.Board);
	        this.board_after = this.convertValues(source["board_after"], domain.Board);
	        this.inconsistencies = source["inconsistencies"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TranscriptionManifest {
	    marks: TranscriptionMark[];
	    summary: TranscriptionMarksSummary;
	
	    static createFrom(source: any = {}) {
	        return new TranscriptionManifest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.marks = this.convertValues(source["marks"], TranscriptionMark);
	        this.summary = this.convertValues(source["summary"], TranscriptionMarksSummary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class TranscriptionState {
	    id: number;
	    revision: number;
	    annotated: transcript.Annotated;
	    can_undo: boolean;
	    can_redo: boolean;
	    moved: string;
	    conflict: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TranscriptionState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.revision = source["revision"];
	        this.annotated = this.convertValues(source["annotated"], transcript.Annotated);
	        this.can_undo = source["can_undo"];
	        this.can_redo = source["can_redo"];
	        this.moved = source["moved"];
	        this.conflict = source["conflict"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TranscriptionSaveResult {
	    match_id: number;
	    replaced: boolean;
	    games: number;
	    moves: number;
	    positions: number;
	    to_analyze: number;
	    inconsistent: boolean;
	    conflict: boolean;
	    state?: TranscriptionState;
	
	    static createFrom(source: any = {}) {
	        return new TranscriptionSaveResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.match_id = source["match_id"];
	        this.replaced = source["replaced"];
	        this.games = source["games"];
	        this.moves = source["moves"];
	        this.positions = source["positions"];
	        this.to_analyze = source["to_analyze"];
	        this.inconsistent = source["inconsistent"];
	        this.conflict = source["conflict"];
	        this.state = this.convertValues(source["state"], TranscriptionState);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class TranscriptionSummary {
	    id: number;
	    created_at: string;
	    updated_at: string;
	    format_version: string;
	    match_id: number;
	    label: string;
	    player1: string;
	    player2: string;
	    match_length: number;
	    action_count: number;
	
	    static createFrom(source: any = {}) {
	        return new TranscriptionSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.created_at = source["created_at"];
	        this.updated_at = source["updated_at"];
	        this.format_version = source["format_version"];
	        this.match_id = source["match_id"];
	        this.label = source["label"];
	        this.player1 = source["player1"];
	        this.player2 = source["player2"];
	        this.match_length = source["match_length"];
	        this.action_count = source["action_count"];
	    }
	}
	export class TransferFamily {
	    key: string;
	    default: boolean;
	    mergeDefault: boolean;
	    carriedBy: string[];
	    withPositions: boolean;
	    rows: string;
	
	    static createFrom(source: any = {}) {
	        return new TransferFamily(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.default = source["default"];
	        this.mergeDefault = source["mergeDefault"];
	        this.carriedBy = source["carriedBy"];
	        this.withPositions = source["withPositions"];
	        this.rows = source["rows"];
	    }
	}
	export class VacuumResult {
	    SizeBefore: number;
	    SizeAfter: number;
	    TrashPurged: number;
	
	    static createFrom(source: any = {}) {
	        return new VacuumResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.SizeBefore = source["SizeBefore"];
	        this.SizeAfter = source["SizeAfter"];
	        this.TrashPurged = source["TrashPurged"];
	    }
	}

}

export namespace direction {
	
	export class Room {
	    tables: number;
	    unavailable: number[];
	    breaks: tournoi.TimeRange[];
	
	    static createFrom(source: any = {}) {
	        return new Room(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tables = source["tables"];
	        this.unavailable = source["unavailable"];
	        this.breaks = this.convertValues(source["breaks"], tournoi.TimeRange);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Seat {
	    event: string;
	    table: number;
	
	    static createFrom(source: any = {}) {
	        return new Seat(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.event = source["event"];
	        this.table = source["table"];
	    }
	}
	export class TablePlan {
	    count: number;
	    unavailable?: number[];
	    settings: domain.TableSetting[];
	    rooms: string[];
	
	    static createFrom(source: any = {}) {
	        return new TablePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.count = source["count"];
	        this.unavailable = source["unavailable"];
	        this.settings = this.convertValues(source["settings"], domain.TableSetting);
	        this.rooms = source["rooms"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace document {
	
	export class Carried {
	    entries: number;
	    reread: number;
	    lost: number[];
	    defaults: boolean;
	    direction: boolean;
	    defaultsChanged: boolean;
	    directionChanged: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Carried(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entries = source["entries"];
	        this.reread = source["reread"];
	        this.lost = source["lost"];
	        this.defaults = source["defaults"];
	        this.direction = source["direction"];
	        this.defaultsChanged = source["defaultsChanged"];
	        this.directionChanged = source["directionChanged"];
	    }
	}
	export class ContextPatch {
	    dice?: string;
	    cube?: string;
	    turn?: string;
	    score?: string;
	
	    static createFrom(source: any = {}) {
	        return new ContextPatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dice = source["dice"];
	        this.cube = source["cube"];
	        this.turn = source["turn"];
	        this.score = source["score"];
	    }
	}
	export class Direction {
	    home: string;
	    description?: string;
	    confirmed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Direction(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.home = source["home"];
	        this.description = source["description"];
	        this.confirmed = source["confirmed"];
	    }
	}
	export class Defaults {
	    context: string;
	    description?: string;
	    printed?: string[];
	    confirmed: boolean;
	    direction?: Direction;
	
	    static createFrom(source: any = {}) {
	        return new Defaults(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.context = source["context"];
	        this.description = source["description"];
	        this.printed = source["printed"];
	        this.confirmed = source["confirmed"];
	        this.direction = this.convertValues(source["direction"], Direction);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class EntryVerdict {
	    rank: number;
	    verdict: string;
	    position?: string;
	
	    static createFrom(source: any = {}) {
	        return new EntryVerdict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rank = source["rank"];
	        this.verdict = source["verdict"];
	        this.position = source["position"];
	    }
	}
	export class ImportResult {
	    collectionId: number;
	    collection: string;
	    createdCollection: boolean;
	    entries: number;
	    positions: number;
	    newPositions: number;
	    added: number;
	    repeated: number;
	    complete: number;
	    fallback: number;
	    forced: number;
	    rejected: number;
	    left: number;
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.collectionId = source["collectionId"];
	        this.collection = source["collection"];
	        this.createdCollection = source["createdCollection"];
	        this.entries = source["entries"];
	        this.positions = source["positions"];
	        this.newPositions = source["newPositions"];
	        this.added = source["added"];
	        this.repeated = source["repeated"];
	        this.complete = source["complete"];
	        this.fallback = source["fallback"];
	        this.forced = source["forced"];
	        this.rejected = source["rejected"];
	        this.left = source["left"];
	    }
	}
	export class Partial {
	    pages: number;
	    of: number;
	    live?: boolean;
	    provisional?: string[];
	
	    static createFrom(source: any = {}) {
	        return new Partial(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pages = source["pages"];
	        this.of = source["of"];
	        this.live = source["live"];
	        this.provisional = source["provisional"];
	    }
	}
	export class Rect {
	    x: number;
	    y: number;
	    w: number;
	    h: number;
	
	    static createFrom(source: any = {}) {
	        return new Rect(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	        this.w = source["w"];
	        this.h = source["h"];
	    }
	}
	export class ReplayValue {
	    field: string;
	    point?: number;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new ReplayValue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.field = source["field"];
	        this.point = source["point"];
	        this.value = source["value"];
	    }
	}
	export class ReplayChange {
	    rank: number;
	    from: string;
	    to: string;
	    fields: string[];
	    source: number;
	    values: ReplayValue[];
	    undo?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ReplayChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rank = source["rank"];
	        this.from = source["from"];
	        this.to = source["to"];
	        this.fields = source["fields"];
	        this.source = source["source"];
	        this.values = this.convertValues(source["values"], ReplayValue);
	        this.undo = source["undo"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ReplayRule {
	    field: string;
	    reason: string;
	    shape: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new ReplayRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.field = source["field"];
	        this.reason = source["reason"];
	        this.shape = source["shape"];
	        this.value = source["value"];
	    }
	}
	export class Replay {
	    rank: number;
	    rules: ReplayRule[];
	    family: number;
	    judged: number;
	    unread: number;
	    changes: ReplayChange[];
	
	    static createFrom(source: any = {}) {
	        return new Replay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rank = source["rank"];
	        this.rules = this.convertValues(source["rules"], ReplayRule);
	        this.family = source["family"];
	        this.judged = source["judged"];
	        this.unread = source["unread"];
	        this.changes = this.convertValues(source["changes"], ReplayChange);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ReplayMark {
	    from: number;
	    values: ReplayValue[];
	
	    static createFrom(source: any = {}) {
	        return new ReplayMark(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.from = source["from"];
	        this.values = this.convertValues(source["values"], ReplayValue);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class ReviewItem {
	    rank: number;
	    reference: string;
	    state: string;
	    checkers: string;
	    context: string;
	    complete: boolean;
	    held: boolean;
	    fallback: boolean;
	    fields: string[];
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new ReviewItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rank = source["rank"];
	        this.reference = source["reference"];
	        this.state = source["state"];
	        this.checkers = source["checkers"];
	        this.context = source["context"];
	        this.complete = source["complete"];
	        this.held = source["held"];
	        this.fallback = source["fallback"];
	        this.fields = source["fields"];
	        this.note = source["note"];
	    }
	}
	export class ReviewResult {
	    items: ReviewItem[];
	    refused: number[];
	    fallbackRanks: number[];
	
	    static createFrom(source: any = {}) {
	        return new ReviewResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], ReviewItem);
	        this.refused = source["refused"];
	        this.fallbackRanks = source["fallbackRanks"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SheetEntry {
	    rank: number;
	    page: number;
	    reference: string;
	    position: string;
	    state: string;
	    verified: boolean;
	    sampled: boolean;
	    rejected: boolean;
	    provisional?: boolean;
	    complete: boolean;
	    fields: string[];
	    reasons?: Record<string, string>;
	    replayed?: ReplayMark[];
	    rect?: Rect;
	
	    static createFrom(source: any = {}) {
	        return new SheetEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rank = source["rank"];
	        this.page = source["page"];
	        this.reference = source["reference"];
	        this.position = source["position"];
	        this.state = source["state"];
	        this.verified = source["verified"];
	        this.sampled = source["sampled"];
	        this.rejected = source["rejected"];
	        this.provisional = source["provisional"];
	        this.complete = source["complete"];
	        this.fields = source["fields"];
	        this.reasons = source["reasons"];
	        this.replayed = this.convertValues(source["replayed"], ReplayMark);
	        this.rect = this.convertValues(source["rect"], Rect);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Summary {
	    title: string;
	    entries: number;
	    sure: number;
	    toVerify: number;
	    uncertain: number;
	    checkersConfirmed: number;
	    complete: number;
	    completeDirectionUnconfirmed: number;
	    contextRead: number;
	    contextDefault: number;
	    contextToVerify: number;
	    defaults?: Defaults;
	    verified: number;
	    sampled: number;
	    rejected: number;
	    unverified: number[];
	    unverifiedComplete: number[];
	    fallback: number[];
	    fallbackComplete: number[];
	    positions: number;
	    repeated: number;
	    partial?: Partial;
	
	    static createFrom(source: any = {}) {
	        return new Summary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.entries = source["entries"];
	        this.sure = source["sure"];
	        this.toVerify = source["toVerify"];
	        this.uncertain = source["uncertain"];
	        this.checkersConfirmed = source["checkersConfirmed"];
	        this.complete = source["complete"];
	        this.completeDirectionUnconfirmed = source["completeDirectionUnconfirmed"];
	        this.contextRead = source["contextRead"];
	        this.contextDefault = source["contextDefault"];
	        this.contextToVerify = source["contextToVerify"];
	        this.defaults = this.convertValues(source["defaults"], Defaults);
	        this.verified = source["verified"];
	        this.sampled = source["sampled"];
	        this.rejected = source["rejected"];
	        this.unverified = source["unverified"];
	        this.unverifiedComplete = source["unverifiedComplete"];
	        this.fallback = source["fallback"];
	        this.fallbackComplete = source["fallbackComplete"];
	        this.positions = source["positions"];
	        this.repeated = source["repeated"];
	        this.partial = this.convertValues(source["partial"], Partial);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace domain {
	
	export class PlayerAlias {
	    alias: string;
	    canonical: string;
	
	    static createFrom(source: any = {}) {
	        return new PlayerAlias(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.alias = source["alias"];
	        this.canonical = source["canonical"];
	    }
	}
	export class AliasPairing {
	    aliases: PlayerAlias[];
	
	    static createFrom(source: any = {}) {
	        return new AliasPairing(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.aliases = this.convertValues(source["aliases"], PlayerAlias);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AnkiCard {
	    id: number;
	    deckId: number;
	    kind: string;
	    key: string;
	    positionId: number;
	    due: string;
	    stability: number;
	    difficulty: number;
	    elapsedDays: number;
	    scheduledDays: number;
	    reps: number;
	    lapses: number;
	    state: number;
	    lastReview: string;
	    suspended: boolean;
	    buriedUntil?: string;
	
	    static createFrom(source: any = {}) {
	        return new AnkiCard(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.deckId = source["deckId"];
	        this.kind = source["kind"];
	        this.key = source["key"];
	        this.positionId = source["positionId"];
	        this.due = source["due"];
	        this.stability = source["stability"];
	        this.difficulty = source["difficulty"];
	        this.elapsedDays = source["elapsedDays"];
	        this.scheduledDays = source["scheduledDays"];
	        this.reps = source["reps"];
	        this.lapses = source["lapses"];
	        this.state = source["state"];
	        this.lastReview = source["lastReview"];
	        this.suspended = source["suspended"];
	        this.buriedUntil = source["buriedUntil"];
	    }
	}
	export class AnkiDeck {
	    id: number;
	    name: string;
	    description: string;
	    sourceType: string;
	    sourceId: number;
	    sourceCommand: string;
	    requestRetention: number;
	    maximumInterval: number;
	    enableFuzz: boolean;
	    sessionLimit?: number;
	    newPerDay?: number;
	    dayStartHour: number;
	    own: string[];
	    cardCount: number;
	    dueCount: number;
	    newCount: number;
	    newAvailable: number;
	    newToday: number;
	    learningCount: number;
	    reviewCount: number;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new AnkiDeck(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.sourceType = source["sourceType"];
	        this.sourceId = source["sourceId"];
	        this.sourceCommand = source["sourceCommand"];
	        this.requestRetention = source["requestRetention"];
	        this.maximumInterval = source["maximumInterval"];
	        this.enableFuzz = source["enableFuzz"];
	        this.sessionLimit = source["sessionLimit"];
	        this.newPerDay = source["newPerDay"];
	        this.dayStartHour = source["dayStartHour"];
	        this.own = source["own"];
	        this.cardCount = source["cardCount"];
	        this.dueCount = source["dueCount"];
	        this.newCount = source["newCount"];
	        this.newAvailable = source["newAvailable"];
	        this.newToday = source["newToday"];
	        this.learningCount = source["learningCount"];
	        this.reviewCount = source["reviewCount"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class AnkiDeckSettings {
	    newPerDay?: number;
	    sessionLimit?: number;
	    dayStartHour: number;
	    requestRetention: number;
	    maximumInterval: number;
	    enableFuzz: boolean;
	    own: string[];
	
	    static createFrom(source: any = {}) {
	        return new AnkiDeckSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.newPerDay = source["newPerDay"];
	        this.sessionLimit = source["sessionLimit"];
	        this.dayStartHour = source["dayStartHour"];
	        this.requestRetention = source["requestRetention"];
	        this.maximumInterval = source["maximumInterval"];
	        this.enableFuzz = source["enableFuzz"];
	        this.own = source["own"];
	    }
	}
	export class AnkiDeckStats {
	    newCount: number;
	    newToday: number;
	    learningCount: number;
	    reviewCount: number;
	    dueCount: number;
	    totalCount: number;
	
	    static createFrom(source: any = {}) {
	        return new AnkiDeckStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.newCount = source["newCount"];
	        this.newToday = source["newToday"];
	        this.learningCount = source["learningCount"];
	        this.reviewCount = source["reviewCount"];
	        this.dueCount = source["dueCount"];
	        this.totalCount = source["totalCount"];
	    }
	}
	export class AnkiForecastDay {
	    day: string;
	    due: number;
	
	    static createFrom(source: any = {}) {
	        return new AnkiForecastDay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.day = source["day"];
	        this.due = source["due"];
	    }
	}
	export class AnkiRetention {
	    sampleSize: number;
	    observedRetention: number;
	    targetRetention: number;
	
	    static createFrom(source: any = {}) {
	        return new AnkiRetention(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sampleSize = source["sampleSize"];
	        this.observedRetention = source["observedRetention"];
	        this.targetRetention = source["targetRetention"];
	    }
	}
	export class Cube {
	    owner: number;
	    value: number;
	
	    static createFrom(source: any = {}) {
	        return new Cube(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.owner = source["owner"];
	        this.value = source["value"];
	    }
	}
	export class Point {
	    checkers: number;
	    color: number;
	
	    static createFrom(source: any = {}) {
	        return new Point(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.checkers = source["checkers"];
	        this.color = source["color"];
	    }
	}
	export class Board {
	    points: Point[];
	    bearoff: number[];
	
	    static createFrom(source: any = {}) {
	        return new Board(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.points = this.convertValues(source["points"], Point);
	        this.bearoff = source["bearoff"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Position {
	    id: number;
	    board: Board;
	    cube: Cube;
	    dice: number[];
	    score: number[];
	    player_on_roll: number;
	    decision_type: number;
	    has_jacoby: number;
	    has_beaver: number;
	    max_cube: number;
	    individually_imported: boolean;
	    flagged: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Position(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.board = this.convertValues(source["board"], Board);
	        this.cube = this.convertValues(source["cube"], Cube);
	        this.dice = source["dice"];
	        this.score = source["score"];
	        this.player_on_roll = source["player_on_roll"];
	        this.decision_type = source["decision_type"];
	        this.has_jacoby = source["has_jacoby"];
	        this.has_beaver = source["has_beaver"];
	        this.max_cube = source["max_cube"];
	        this.individually_imported = source["individually_imported"];
	        this.flagged = source["flagged"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AnkiReviewCard {
	    card: AnkiCard;
	    position: Position;
	
	    static createFrom(source: any = {}) {
	        return new AnkiReviewCard(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.card = this.convertValues(source["card"], AnkiCard);
	        this.position = this.convertValues(source["position"], Position);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AnkiReviewLog {
	    id: number;
	    cardId: number;
	    deckId: number;
	    kind: string;
	    key: string;
	    positionId: number;
	    rating: number;
	    state: number;
	    stability: number;
	    difficulty: number;
	    elapsedDays: number;
	    scheduledDays: number;
	    reviewedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new AnkiReviewLog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.cardId = source["cardId"];
	        this.deckId = source["deckId"];
	        this.kind = source["kind"];
	        this.key = source["key"];
	        this.positionId = source["positionId"];
	        this.rating = source["rating"];
	        this.state = source["state"];
	        this.stability = source["stability"];
	        this.difficulty = source["difficulty"];
	        this.elapsedDays = source["elapsedDays"];
	        this.scheduledDays = source["scheduledDays"];
	        this.reviewedAt = source["reviewedAt"];
	    }
	}
	export class AnkiSettings {
	    newPerDay?: number;
	    sessionLimit?: number;
	    dayStartHour: number;
	    requestRetention: number;
	    maximumInterval: number;
	    enableFuzz: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AnkiSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.newPerDay = source["newPerDay"];
	        this.sessionLimit = source["sessionLimit"];
	        this.dayStartHour = source["dayStartHour"];
	        this.requestRetention = source["requestRetention"];
	        this.maximumInterval = source["maximumInterval"];
	        this.enableFuzz = source["enableFuzz"];
	    }
	}
	
	export class CheckerMove {
	    index: number;
	    analysisDepth: string;
	    analysisEngine?: string;
	    move: string;
	    equity: number;
	    equityError?: number;
	    playerWinChance: number;
	    playerGammonChance: number;
	    playerBackgammonChance: number;
	    opponentWinChance: number;
	    opponentGammonChance: number;
	    opponentBackgammonChance: number;
	
	    static createFrom(source: any = {}) {
	        return new CheckerMove(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.analysisDepth = source["analysisDepth"];
	        this.analysisEngine = source["analysisEngine"];
	        this.move = source["move"];
	        this.equity = source["equity"];
	        this.equityError = source["equityError"];
	        this.playerWinChance = source["playerWinChance"];
	        this.playerGammonChance = source["playerGammonChance"];
	        this.playerBackgammonChance = source["playerBackgammonChance"];
	        this.opponentWinChance = source["opponentWinChance"];
	        this.opponentGammonChance = source["opponentGammonChance"];
	        this.opponentBackgammonChance = source["opponentBackgammonChance"];
	    }
	}
	export class CheckerAnalysis {
	    moves: CheckerMove[];
	
	    static createFrom(source: any = {}) {
	        return new CheckerAnalysis(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.moves = this.convertValues(source["moves"], CheckerMove);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class CheckerSourceAnalysis {
	    analysisEngine: string;
	    analysisDepth: string;
	    moves: CheckerMove[];
	
	    static createFrom(source: any = {}) {
	        return new CheckerSourceAnalysis(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.analysisEngine = source["analysisEngine"];
	        this.analysisDepth = source["analysisDepth"];
	        this.moves = this.convertValues(source["moves"], CheckerMove);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CheckerStep {
	    from: number;
	    to: number;
	    hit: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CheckerStep(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.from = source["from"];
	        this.to = source["to"];
	        this.hit = source["hit"];
	    }
	}
	export class CommentSigner {
	    name: string;
	    fingerprint: string;
	    verified: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CommentSigner(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.fingerprint = source["fingerprint"];
	        this.verified = source["verified"];
	    }
	}
	export class CommentEntry {
	    id: number;
	    positionId: number;
	    text: string;
	    createdAt: string;
	    modifiedAt: string;
	    origin: string;
	    author: string;
	    signature?: string;
	    signer?: CommentSigner;
	
	    static createFrom(source: any = {}) {
	        return new CommentEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.positionId = source["positionId"];
	        this.text = source["text"];
	        this.createdAt = source["createdAt"];
	        this.modifiedAt = source["modifiedAt"];
	        this.origin = source["origin"];
	        this.author = source["author"];
	        this.signature = source["signature"];
	        this.signer = this.convertValues(source["signer"], CommentSigner);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class DoublingCubeAnalysis {
	    analysisDepth: string;
	    analysisEngine?: string;
	    playerWinChances: number;
	    playerGammonChances: number;
	    playerBackgammonChances: number;
	    opponentWinChances: number;
	    opponentGammonChances: number;
	    opponentBackgammonChances: number;
	    cubelessNoDoubleEquity: number;
	    cubelessDoubleEquity: number;
	    cubefulNoDoubleEquity: number;
	    cubefulNoDoubleError: number;
	    cubefulDoubleTakeEquity: number;
	    cubefulDoubleTakeError: number;
	    cubefulDoublePassEquity: number;
	    cubefulDoublePassError: number;
	    bestCubeAction: string;
	    wrongPassPercentage: number;
	    wrongTakePercentage: number;
	
	    static createFrom(source: any = {}) {
	        return new DoublingCubeAnalysis(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.analysisDepth = source["analysisDepth"];
	        this.analysisEngine = source["analysisEngine"];
	        this.playerWinChances = source["playerWinChances"];
	        this.playerGammonChances = source["playerGammonChances"];
	        this.playerBackgammonChances = source["playerBackgammonChances"];
	        this.opponentWinChances = source["opponentWinChances"];
	        this.opponentGammonChances = source["opponentGammonChances"];
	        this.opponentBackgammonChances = source["opponentBackgammonChances"];
	        this.cubelessNoDoubleEquity = source["cubelessNoDoubleEquity"];
	        this.cubelessDoubleEquity = source["cubelessDoubleEquity"];
	        this.cubefulNoDoubleEquity = source["cubefulNoDoubleEquity"];
	        this.cubefulNoDoubleError = source["cubefulNoDoubleError"];
	        this.cubefulDoubleTakeEquity = source["cubefulDoubleTakeEquity"];
	        this.cubefulDoubleTakeError = source["cubefulDoubleTakeError"];
	        this.cubefulDoublePassEquity = source["cubefulDoublePassEquity"];
	        this.cubefulDoublePassError = source["cubefulDoublePassError"];
	        this.bestCubeAction = source["bestCubeAction"];
	        this.wrongPassPercentage = source["wrongPassPercentage"];
	        this.wrongTakePercentage = source["wrongTakePercentage"];
	    }
	}
	export class DuplicateSuspect {
	    kind: string;
	    matchId: number;
	    otherId: number;
	    players: string;
	    otherPlayers: string;
	    pairings?: AliasPairing[];
	
	    static createFrom(source: any = {}) {
	        return new DuplicateSuspect(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.matchId = source["matchId"];
	        this.otherId = source["otherId"];
	        this.players = source["players"];
	        this.otherPlayers = source["otherPlayers"];
	        this.pairings = this.convertValues(source["pairings"], AliasPairing);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ExportOptions {
	    exportPath: string;
	    positions: Position[];
	    positionIDs: number[];
	    search?: string;
	    allPositions: boolean;
	    wholeLibrary: boolean;
	    metadata: Record<string, string>;
	    includeAnalysis: boolean;
	    includeComments: boolean;
	    includeFilterLibrary: boolean;
	    includePlayedMoves: boolean;
	    includeMatches: boolean;
	    includeTranscriptions: boolean;
	    includeAliases: boolean;
	    includeCollections: boolean;
	    collectionIDs: number[];
	    includeCollectionPositions: boolean;
	    matchIDs: number[];
	    tournamentIDs: number[];
	    includeTournaments: boolean;
	    includeAnkiDecks: boolean;
	    includeLessons: boolean;
	    lessonIDs: number[];
	    deckIDs: number[];
	    includeAnkiHistory: boolean;
	    omitProvenance: boolean;
	    incremental: boolean;
	    syncCursor: string;
	    watermark: string;
	    watermarkNote: string;
	    password: string;
	
	    static createFrom(source: any = {}) {
	        return new ExportOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.exportPath = source["exportPath"];
	        this.positions = this.convertValues(source["positions"], Position);
	        this.positionIDs = source["positionIDs"];
	        this.search = source["search"];
	        this.allPositions = source["allPositions"];
	        this.wholeLibrary = source["wholeLibrary"];
	        this.metadata = source["metadata"];
	        this.includeAnalysis = source["includeAnalysis"];
	        this.includeComments = source["includeComments"];
	        this.includeFilterLibrary = source["includeFilterLibrary"];
	        this.includePlayedMoves = source["includePlayedMoves"];
	        this.includeMatches = source["includeMatches"];
	        this.includeTranscriptions = source["includeTranscriptions"];
	        this.includeAliases = source["includeAliases"];
	        this.includeCollections = source["includeCollections"];
	        this.collectionIDs = source["collectionIDs"];
	        this.includeCollectionPositions = source["includeCollectionPositions"];
	        this.matchIDs = source["matchIDs"];
	        this.tournamentIDs = source["tournamentIDs"];
	        this.includeTournaments = source["includeTournaments"];
	        this.includeAnkiDecks = source["includeAnkiDecks"];
	        this.includeLessons = source["includeLessons"];
	        this.lessonIDs = source["lessonIDs"];
	        this.deckIDs = source["deckIDs"];
	        this.includeAnkiHistory = source["includeAnkiHistory"];
	        this.omitProvenance = source["omitProvenance"];
	        this.incremental = source["incremental"];
	        this.syncCursor = source["syncCursor"];
	        this.watermark = source["watermark"];
	        this.watermarkNote = source["watermarkNote"];
	        this.password = source["password"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Game {
	    id: number;
	    match_id: number;
	    game_number: number;
	    initial_score: number[];
	    winner: number;
	    points_won: number;
	    move_count: number;
	
	    static createFrom(source: any = {}) {
	        return new Game(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.match_id = source["match_id"];
	        this.game_number = source["game_number"];
	        this.initial_score = source["initial_score"];
	        this.winner = source["winner"];
	        this.points_won = source["points_won"];
	        this.move_count = source["move_count"];
	    }
	}
	export class IdentityFilePick {
	    path: string;
	    needsPassphrase: boolean;
	    cancelled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new IdentityFilePick(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.needsPassphrase = source["needsPassphrase"];
	        this.cancelled = source["cancelled"];
	    }
	}
	export class ImportBlunder {
	    positionId: number;
	    matchId: number;
	    label: string;
	    errorMp: number;
	    isCube: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ImportBlunder(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.positionId = source["positionId"];
	        this.matchId = source["matchId"];
	        this.label = source["label"];
	        this.errorMp = source["errorMp"];
	        this.isCube = source["isCube"];
	    }
	}
	export class ImportFailure {
	    source: string;
	    reason: string;
	    code?: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportFailure(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.reason = source["reason"];
	        this.code = source["code"];
	    }
	}
	export class ImportReport {
	    matchesImported: number;
	    matchesSkipped: number;
	    matchesEnriched: number;
	    matchesDeepened?: number;
	    analysesDeepened?: number;
	    analysesDropped?: number;
	    probableDuplicates?: DuplicateSuspect[];
	    filesFailed: number;
	    failures?: ImportFailure[];
	    positionsSaved: number;
	    positionsFlagged: number;
	    positionsWithoutAnalysis: number;
	    decisions: number;
	    pr: number;
	    player?: string;
	    worstDecisions?: ImportBlunder[];
	
	    static createFrom(source: any = {}) {
	        return new ImportReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matchesImported = source["matchesImported"];
	        this.matchesSkipped = source["matchesSkipped"];
	        this.matchesEnriched = source["matchesEnriched"];
	        this.matchesDeepened = source["matchesDeepened"];
	        this.analysesDeepened = source["analysesDeepened"];
	        this.analysesDropped = source["analysesDropped"];
	        this.probableDuplicates = this.convertValues(source["probableDuplicates"], DuplicateSuspect);
	        this.filesFailed = source["filesFailed"];
	        this.failures = this.convertValues(source["failures"], ImportFailure);
	        this.positionsSaved = source["positionsSaved"];
	        this.positionsFlagged = source["positionsFlagged"];
	        this.positionsWithoutAnalysis = source["positionsWithoutAnalysis"];
	        this.decisions = source["decisions"];
	        this.pr = source["pr"];
	        this.player = source["player"];
	        this.worstDecisions = this.convertValues(source["worstDecisions"], ImportBlunder);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ImportBatch {
	    id: number;
	    startedAt: string;
	    finishedAt: string;
	    source: string;
	    format: string;
	    report: ImportReport;
	
	    static createFrom(source: any = {}) {
	        return new ImportBatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.startedAt = source["startedAt"];
	        this.finishedAt = source["finishedAt"];
	        this.source = source["source"];
	        this.format = source["format"];
	        this.report = this.convertValues(source["report"], ImportReport);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class ImportFileEntry {
	    path: string;
	    size: number;
	    mtime?: string;
	    sha256?: string;
	    outcome: string;
	    matchId?: number;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportFileEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.size = source["size"];
	        this.mtime = source["mtime"];
	        this.sha256 = source["sha256"];
	        this.outcome = source["outcome"];
	        this.matchId = source["matchId"];
	        this.error = source["error"];
	    }
	}
	
	export class Interval {
	    available: boolean;
	    low: number;
	    high: number;
	    units: number;
	
	    static createFrom(source: any = {}) {
	        return new Interval(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.low = source["low"];
	        this.high = source["high"];
	        this.units = source["units"];
	    }
	}
	export class WatermarkInfo {
	    origin: string;
	    issuerName: string;
	    issuerFingerprint: string;
	    note?: string;
	    issuedAt: string;
	    signatureValid: boolean;
	    issuedByYou: boolean;
	
	    static createFrom(source: any = {}) {
	        return new WatermarkInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.origin = source["origin"];
	        this.issuerName = source["issuerName"];
	        this.issuerFingerprint = source["issuerFingerprint"];
	        this.note = source["note"];
	        this.issuedAt = source["issuedAt"];
	        this.signatureValid = source["signatureValid"];
	        this.issuedByYou = source["issuedByYou"];
	    }
	}
	export class IssuanceInfo {
	    watermarked: boolean;
	    watermark?: WatermarkInfo;
	    issuerFingerprint?: string;
	    issuerName?: string;
	
	    static createFrom(source: any = {}) {
	        return new IssuanceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.watermarked = source["watermarked"];
	        this.watermark = this.convertValues(source["watermark"], WatermarkInfo);
	        this.issuerFingerprint = source["issuerFingerprint"];
	        this.issuerName = source["issuerName"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class IssuerIdentityInfo {
	    present: boolean;
	    name: string;
	    fingerprint: string;
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new IssuerIdentityInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.present = source["present"];
	        this.name = source["name"];
	        this.fingerprint = source["fingerprint"];
	        this.path = source["path"];
	    }
	}
	export class LegalPlay {
	    steps: CheckerStep[];
	    result: Position;
	    notation: string;
	
	    static createFrom(source: any = {}) {
	        return new LegalPlay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.steps = this.convertValues(source["steps"], CheckerStep);
	        this.result = this.convertValues(source["result"], Position);
	        this.notation = source["notation"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LessonStep {
	    id: number;
	    lessonId: number;
	    title: string;
	    text: string;
	    collectionId: number;
	    positionId: number;
	
	    static createFrom(source: any = {}) {
	        return new LessonStep(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.lessonId = source["lessonId"];
	        this.title = source["title"];
	        this.text = source["text"];
	        this.collectionId = source["collectionId"];
	        this.positionId = source["positionId"];
	    }
	}
	export class Lesson {
	    id: number;
	    name: string;
	    description: string;
	    createdAt: string;
	    updatedAt: string;
	    stepCount: number;
	    steps: LessonStep[];
	
	    static createFrom(source: any = {}) {
	        return new Lesson(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.stepCount = source["stepCount"];
	        this.steps = this.convertValues(source["steps"], LessonStep);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class MWC7 {
	    available: boolean;
	    loss: number;
	    has_interval: boolean;
	    low: number;
	    high: number;
	    elo: number;
	    elo_low: number;
	    elo_high: number;
	    elo_floored: boolean;
	    matches: number;
	
	    static createFrom(source: any = {}) {
	        return new MWC7(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.loss = source["loss"];
	        this.has_interval = source["has_interval"];
	        this.low = source["low"];
	        this.high = source["high"];
	        this.elo = source["elo"];
	        this.elo_low = source["elo_low"];
	        this.elo_high = source["elo_high"];
	        this.elo_floored = source["elo_floored"];
	        this.matches = source["matches"];
	    }
	}
	export class Match {
	    id: number;
	    player1_name: string;
	    player2_name: string;
	    event: string;
	    location: string;
	    round: string;
	    match_length: number;
	    // Go type: time
	    match_date: any;
	    // Go type: time
	    import_date: any;
	    file_path: string;
	    game_count: number;
	    tournament_id?: number;
	    tournament_name: string;
	    last_visited_position: number;
	    comment: string;
	    comment_author?: string;
	    tournament_sort_order: number;
	    pr: number;
	    mwc_loss: number;
	    pr2: number;
	    mwc_loss2: number;
	    mwc7: MWC7;
	    mwc7_p2: MWC7;
	    match_hash?: string;
	    canonical_hash?: string;
	    dice_hash?: string;
	    import_batch_id?: number;
	    player1_elo?: number;
	    player2_elo?: number;
	    player1_experience?: number;
	    player2_experience?: number;
	    transcriber?: string;
	    has_jacoby?: boolean;
	    has_beaver?: boolean;
	    engine_version?: string;
	    video_source?: string;
	    video_url?: string;
	    video_start_ms?: number;
	    video_end_ms?: number;
	    post_crawford?: boolean;
	    final_score?: number[];
	    winner: number;
	
	    static createFrom(source: any = {}) {
	        return new Match(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.player1_name = source["player1_name"];
	        this.player2_name = source["player2_name"];
	        this.event = source["event"];
	        this.location = source["location"];
	        this.round = source["round"];
	        this.match_length = source["match_length"];
	        this.match_date = this.convertValues(source["match_date"], null);
	        this.import_date = this.convertValues(source["import_date"], null);
	        this.file_path = source["file_path"];
	        this.game_count = source["game_count"];
	        this.tournament_id = source["tournament_id"];
	        this.tournament_name = source["tournament_name"];
	        this.last_visited_position = source["last_visited_position"];
	        this.comment = source["comment"];
	        this.comment_author = source["comment_author"];
	        this.tournament_sort_order = source["tournament_sort_order"];
	        this.pr = source["pr"];
	        this.mwc_loss = source["mwc_loss"];
	        this.pr2 = source["pr2"];
	        this.mwc_loss2 = source["mwc_loss2"];
	        this.mwc7 = this.convertValues(source["mwc7"], MWC7);
	        this.mwc7_p2 = this.convertValues(source["mwc7_p2"], MWC7);
	        this.match_hash = source["match_hash"];
	        this.canonical_hash = source["canonical_hash"];
	        this.dice_hash = source["dice_hash"];
	        this.import_batch_id = source["import_batch_id"];
	        this.player1_elo = source["player1_elo"];
	        this.player2_elo = source["player2_elo"];
	        this.player1_experience = source["player1_experience"];
	        this.player2_experience = source["player2_experience"];
	        this.transcriber = source["transcriber"];
	        this.has_jacoby = source["has_jacoby"];
	        this.has_beaver = source["has_beaver"];
	        this.engine_version = source["engine_version"];
	        this.video_source = source["video_source"];
	        this.video_url = source["video_url"];
	        this.video_start_ms = source["video_start_ms"];
	        this.video_end_ms = source["video_end_ms"];
	        this.post_crawford = source["post_crawford"];
	        this.final_score = source["final_score"];
	        this.winner = source["winner"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MatchEquityTable {
	    id: number;
	    name: string;
	    digest: string;
	    source?: string;
	    current: boolean;
	    created_at?: string;
	    already_held?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MatchEquityTable(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.digest = source["digest"];
	        this.source = source["source"];
	        this.current = source["current"];
	        this.created_at = source["created_at"];
	        this.already_held = source["already_held"];
	    }
	}
	export class MatchMovePosition {
	    position: Position;
	    move_id: number;
	    game_id: number;
	    game_number: number;
	    move_number: number;
	    move_type: string;
	    player_on_roll: number;
	    player1_name: string;
	    player2_name: string;
	    checker_move: string;
	    cube_action: string;
	    decision_ms?: number;
	    cube_decision_ms?: number;
	    roll_tick_ms?: number;
	    tick_ms?: number;
	
	    static createFrom(source: any = {}) {
	        return new MatchMovePosition(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.position = this.convertValues(source["position"], Position);
	        this.move_id = source["move_id"];
	        this.game_id = source["game_id"];
	        this.game_number = source["game_number"];
	        this.move_number = source["move_number"];
	        this.move_type = source["move_type"];
	        this.player_on_roll = source["player_on_roll"];
	        this.player1_name = source["player1_name"];
	        this.player2_name = source["player2_name"];
	        this.checker_move = source["checker_move"];
	        this.cube_action = source["cube_action"];
	        this.decision_ms = source["decision_ms"];
	        this.cube_decision_ms = source["cube_decision_ms"];
	        this.roll_tick_ms = source["roll_tick_ms"];
	        this.tick_ms = source["tick_ms"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MatchVideo {
	    source?: string;
	    url?: string;
	    start_ms?: number;
	    end_ms?: number;
	
	    static createFrom(source: any = {}) {
	        return new MatchVideo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.url = source["url"];
	        this.start_ms = source["start_ms"];
	        this.end_ms = source["end_ms"];
	    }
	}
	export class Move {
	    id: number;
	    game_id: number;
	    move_number: number;
	    move_type: string;
	    position_id: number;
	    player: number;
	    dice: number[];
	    checker_move?: string;
	    cube_action?: string;
	    luck_mp?: number;
	    error_mp?: number;
	    best_move?: string;
	    best_cube_action?: string;
	    decision_ms?: number;
	    cube_decision_ms?: number;
	    roll_tick_ms?: number;
	    tick_ms?: number;
	
	    static createFrom(source: any = {}) {
	        return new Move(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.game_id = source["game_id"];
	        this.move_number = source["move_number"];
	        this.move_type = source["move_type"];
	        this.position_id = source["position_id"];
	        this.player = source["player"];
	        this.dice = source["dice"];
	        this.checker_move = source["checker_move"];
	        this.cube_action = source["cube_action"];
	        this.luck_mp = source["luck_mp"];
	        this.error_mp = source["error_mp"];
	        this.best_move = source["best_move"];
	        this.best_cube_action = source["best_cube_action"];
	        this.decision_ms = source["decision_ms"];
	        this.cube_decision_ms = source["cube_decision_ms"];
	        this.roll_tick_ms = source["roll_tick_ms"];
	        this.tick_ms = source["tick_ms"];
	    }
	}
	
	
	
	export class RolloutCandidate {
	    move: string;
	    equity: number;
	    stdErr: number;
	    ci95: number;
	    games: number;
	    jsd: number;
	    playerWinChance: number;
	    playerGammonChance: number;
	    playerBackgammonChance: number;
	    opponentWinChance: number;
	    opponentGammonChance: number;
	    opponentBackgammonChance: number;
	
	    static createFrom(source: any = {}) {
	        return new RolloutCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.move = source["move"];
	        this.equity = source["equity"];
	        this.stdErr = source["stdErr"];
	        this.ci95 = source["ci95"];
	        this.games = source["games"];
	        this.jsd = source["jsd"];
	        this.playerWinChance = source["playerWinChance"];
	        this.playerGammonChance = source["playerGammonChance"];
	        this.playerBackgammonChance = source["playerBackgammonChance"];
	        this.opponentWinChance = source["opponentWinChance"];
	        this.opponentGammonChance = source["opponentGammonChance"];
	        this.opponentBackgammonChance = source["opponentBackgammonChance"];
	    }
	}
	export class RolloutSettings {
	    truncation: number;
	    minGames: number;
	    maxGames: number;
	    jsdLimit: number;
	    ply: number;
	    candidates: number;
	    seed: number;
	
	    static createFrom(source: any = {}) {
	        return new RolloutSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.truncation = source["truncation"];
	        this.minGames = source["minGames"];
	        this.maxGames = source["maxGames"];
	        this.jsdLimit = source["jsdLimit"];
	        this.ply = source["ply"];
	        this.candidates = source["candidates"];
	        this.seed = source["seed"];
	    }
	}
	export class RolloutAnalysis {
	    analysisEngine: string;
	    analysisDepth: string;
	    signature: string;
	    kind: string;
	    settings: RolloutSettings;
	    games: number;
	    stop: string;
	    cubefulBias: boolean;
	    exactBearoff: boolean;
	    candidates: RolloutCandidate[];
	    bestCubeAction?: string;
	    jsdDouble?: number;
	    jsdTake?: number;
	    // Go type: time
	    date: any;
	
	    static createFrom(source: any = {}) {
	        return new RolloutAnalysis(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.analysisEngine = source["analysisEngine"];
	        this.analysisDepth = source["analysisDepth"];
	        this.signature = source["signature"];
	        this.kind = source["kind"];
	        this.settings = this.convertValues(source["settings"], RolloutSettings);
	        this.games = source["games"];
	        this.stop = source["stop"];
	        this.cubefulBias = source["cubefulBias"];
	        this.exactBearoff = source["exactBearoff"];
	        this.candidates = this.convertValues(source["candidates"], RolloutCandidate);
	        this.bestCubeAction = source["bestCubeAction"];
	        this.jsdDouble = source["jsdDouble"];
	        this.jsdTake = source["jsdTake"];
	        this.date = this.convertValues(source["date"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PositionAnalysis {
	    positionId: number;
	    xgid: string;
	    player1: string;
	    player2: string;
	    analysisType: string;
	    analysisEngineVersion: string;
	    doublingCubeAnalysis?: DoublingCubeAnalysis;
	    allCubeAnalyses?: DoublingCubeAnalysis[];
	    checkerAnalysis?: CheckerAnalysis;
	    allCheckerAnalyses?: CheckerSourceAnalysis[];
	    playedMove?: string;
	    playedCubeAction?: string;
	    playedMoves?: string[];
	    playedCubeActions?: string[];
	    rollouts?: RolloutAnalysis[];
	    // Go type: time
	    creationDate: any;
	    // Go type: time
	    lastModifiedDate: any;
	
	    static createFrom(source: any = {}) {
	        return new PositionAnalysis(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.positionId = source["positionId"];
	        this.xgid = source["xgid"];
	        this.player1 = source["player1"];
	        this.player2 = source["player2"];
	        this.analysisType = source["analysisType"];
	        this.analysisEngineVersion = source["analysisEngineVersion"];
	        this.doublingCubeAnalysis = this.convertValues(source["doublingCubeAnalysis"], DoublingCubeAnalysis);
	        this.allCubeAnalyses = this.convertValues(source["allCubeAnalyses"], DoublingCubeAnalysis);
	        this.checkerAnalysis = this.convertValues(source["checkerAnalysis"], CheckerAnalysis);
	        this.allCheckerAnalyses = this.convertValues(source["allCheckerAnalyses"], CheckerSourceAnalysis);
	        this.playedMove = source["playedMove"];
	        this.playedCubeAction = source["playedCubeAction"];
	        this.playedMoves = source["playedMoves"];
	        this.playedCubeActions = source["playedCubeActions"];
	        this.rollouts = this.convertValues(source["rollouts"], RolloutAnalysis);
	        this.creationDate = this.convertValues(source["creationDate"], null);
	        this.lastModifiedDate = this.convertValues(source["lastModifiedDate"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PositionMove {
	    match_id: number;
	    game_id: number;
	    game_number: number;
	    move_number: number;
	    move_id: number;
	
	    static createFrom(source: any = {}) {
	        return new PositionMove(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.match_id = source["match_id"];
	        this.game_id = source["game_id"];
	        this.game_number = source["game_number"];
	        this.move_number = source["move_number"];
	        this.move_id = source["move_id"];
	    }
	}
	export class ProgressionGoal {
	    target: number;
	    weeks: number;
	    setAt: string;
	
	    static createFrom(source: any = {}) {
	        return new ProgressionGoal(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.weeks = source["weeks"];
	        this.setAt = source["setAt"];
	    }
	}
	
	
	
	export class SearchFilters {
	    filter: Position;
	    excludeFilter: Position;
	    includeCube: boolean;
	    includeScore: boolean;
	    pipCountFilter: string;
	    winRateFilter: string;
	    gammonRateFilter: string;
	    backgammonRateFilter: string;
	    player2WinRateFilter: string;
	    player2GammonRateFilter: string;
	    player2BackgammonRateFilter: string;
	    player1CheckerOffFilter: string;
	    player2CheckerOffFilter: string;
	    player1BackCheckerFilter: string;
	    player2BackCheckerFilter: string;
	    player1CheckerInZoneFilter: string;
	    player2CheckerInZoneFilter: string;
	    searchText: string;
	    commentFilter: string;
	    commentOriginFilter: string;
	    commentAuthorFilter: string;
	    tagFilter: string;
	    gamePhaseFilter: string;
	    gameTypeFilter: string;
	    encounterFilter: string;
	    likeFilter: boolean;
	    likeTargetId: number;
	    likeTargetBoard: Position;
	    likeMaxDistance: number;
	    player1AbsolutePipCountFilter: string;
	    equityFilter: string;
	    decisionTypeFilter: boolean;
	    cubeResponseFilter: string;
	    diceRollFilter: boolean;
	    diceRollMode: string;
	    exceptDiceFilter: string;
	    movePatternFilter: string;
	    dateFilter: string;
	    player1OutfieldBlotFilter: string;
	    player2OutfieldBlotFilter: string;
	    player1JanBlotFilter: string;
	    player2JanBlotFilter: string;
	    noContactFilter: boolean;
	    mirrorFilter: boolean;
	    individuallyImportedFilter: boolean;
	    flaggedFilter: boolean;
	    moveErrorFilter: string;
	    marginFilter: string;
	    decisionTimeFilter: string;
	    matchIDsFilter: string;
	    tournamentIDsFilter: string;
	    playerFilter: string;
	    opponentFilter: string;
	    tournamentNameFilter: string;
	    roundFilter: string;
	    matchLengthFilter: string;
	    awayFilter: string;
	    opponentAwayFilter: string;
	    crawfordFilter: string;
	    matchDateFilter: string;
	    playerPRFilter: string;
	    analysisProvenanceFilter: string;
	    positionIDsFilter: string;
	    restrictToPositionIDs: string;
	    excludePositionIDs?: string;
	    sort: string;
	
	    static createFrom(source: any = {}) {
	        return new SearchFilters(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.filter = this.convertValues(source["filter"], Position);
	        this.excludeFilter = this.convertValues(source["excludeFilter"], Position);
	        this.includeCube = source["includeCube"];
	        this.includeScore = source["includeScore"];
	        this.pipCountFilter = source["pipCountFilter"];
	        this.winRateFilter = source["winRateFilter"];
	        this.gammonRateFilter = source["gammonRateFilter"];
	        this.backgammonRateFilter = source["backgammonRateFilter"];
	        this.player2WinRateFilter = source["player2WinRateFilter"];
	        this.player2GammonRateFilter = source["player2GammonRateFilter"];
	        this.player2BackgammonRateFilter = source["player2BackgammonRateFilter"];
	        this.player1CheckerOffFilter = source["player1CheckerOffFilter"];
	        this.player2CheckerOffFilter = source["player2CheckerOffFilter"];
	        this.player1BackCheckerFilter = source["player1BackCheckerFilter"];
	        this.player2BackCheckerFilter = source["player2BackCheckerFilter"];
	        this.player1CheckerInZoneFilter = source["player1CheckerInZoneFilter"];
	        this.player2CheckerInZoneFilter = source["player2CheckerInZoneFilter"];
	        this.searchText = source["searchText"];
	        this.commentFilter = source["commentFilter"];
	        this.commentOriginFilter = source["commentOriginFilter"];
	        this.commentAuthorFilter = source["commentAuthorFilter"];
	        this.tagFilter = source["tagFilter"];
	        this.gamePhaseFilter = source["gamePhaseFilter"];
	        this.gameTypeFilter = source["gameTypeFilter"];
	        this.encounterFilter = source["encounterFilter"];
	        this.likeFilter = source["likeFilter"];
	        this.likeTargetId = source["likeTargetId"];
	        this.likeTargetBoard = this.convertValues(source["likeTargetBoard"], Position);
	        this.likeMaxDistance = source["likeMaxDistance"];
	        this.player1AbsolutePipCountFilter = source["player1AbsolutePipCountFilter"];
	        this.equityFilter = source["equityFilter"];
	        this.decisionTypeFilter = source["decisionTypeFilter"];
	        this.cubeResponseFilter = source["cubeResponseFilter"];
	        this.diceRollFilter = source["diceRollFilter"];
	        this.diceRollMode = source["diceRollMode"];
	        this.exceptDiceFilter = source["exceptDiceFilter"];
	        this.movePatternFilter = source["movePatternFilter"];
	        this.dateFilter = source["dateFilter"];
	        this.player1OutfieldBlotFilter = source["player1OutfieldBlotFilter"];
	        this.player2OutfieldBlotFilter = source["player2OutfieldBlotFilter"];
	        this.player1JanBlotFilter = source["player1JanBlotFilter"];
	        this.player2JanBlotFilter = source["player2JanBlotFilter"];
	        this.noContactFilter = source["noContactFilter"];
	        this.mirrorFilter = source["mirrorFilter"];
	        this.individuallyImportedFilter = source["individuallyImportedFilter"];
	        this.flaggedFilter = source["flaggedFilter"];
	        this.moveErrorFilter = source["moveErrorFilter"];
	        this.marginFilter = source["marginFilter"];
	        this.decisionTimeFilter = source["decisionTimeFilter"];
	        this.matchIDsFilter = source["matchIDsFilter"];
	        this.tournamentIDsFilter = source["tournamentIDsFilter"];
	        this.playerFilter = source["playerFilter"];
	        this.opponentFilter = source["opponentFilter"];
	        this.tournamentNameFilter = source["tournamentNameFilter"];
	        this.roundFilter = source["roundFilter"];
	        this.matchLengthFilter = source["matchLengthFilter"];
	        this.awayFilter = source["awayFilter"];
	        this.opponentAwayFilter = source["opponentAwayFilter"];
	        this.crawfordFilter = source["crawfordFilter"];
	        this.matchDateFilter = source["matchDateFilter"];
	        this.playerPRFilter = source["playerPRFilter"];
	        this.analysisProvenanceFilter = source["analysisProvenanceFilter"];
	        this.positionIDsFilter = source["positionIDsFilter"];
	        this.restrictToPositionIDs = source["restrictToPositionIDs"];
	        this.excludePositionIDs = source["excludePositionIDs"];
	        this.sort = source["sort"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class StudyQueueEntry {
	    positionId: number;
	    matchId: number;
	    reason: string;
	    label: string;
	    errorMp: number;
	    isCube: boolean;
	
	    static createFrom(source: any = {}) {
	        return new StudyQueueEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.positionId = source["positionId"];
	        this.matchId = source["matchId"];
	        this.reason = source["reason"];
	        this.label = source["label"];
	        this.errorMp = source["errorMp"];
	        this.isCube = source["isCube"];
	    }
	}
	export class TableSetting {
	    number: number;
	    name: string;
	    room: string;
	    reserved: boolean;
	    assignedTo: string[];
	
	    static createFrom(source: any = {}) {
	        return new TableSetting(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.number = source["number"];
	        this.name = source["name"];
	        this.room = source["room"];
	        this.reserved = source["reserved"];
	        this.assignedTo = source["assignedTo"];
	    }
	}
	export class TagCount {
	    tag: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new TagCount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tag = source["tag"];
	        this.count = source["count"];
	    }
	}
	export class Tournament {
	    id: number;
	    name: string;
	    date: string;
	    effectiveDate: string;
	    location: string;
	    origin: string;
	    sortOrder: number;
	    createdAt: string;
	    updatedAt: string;
	    matchCount: number;
	    comment: string;
	    pr: number;
	    mwc_loss: number;
	    ref_player: string;
	    mwc7: MWC7;
	
	    static createFrom(source: any = {}) {
	        return new Tournament(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.date = source["date"];
	        this.effectiveDate = source["effectiveDate"];
	        this.location = source["location"];
	        this.origin = source["origin"];
	        this.sortOrder = source["sortOrder"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.matchCount = source["matchCount"];
	        this.comment = source["comment"];
	        this.pr = source["pr"];
	        this.mwc_loss = source["mwc_loss"];
	        this.ref_player = source["ref_player"];
	        this.mwc7 = this.convertValues(source["mwc7"], MWC7);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TrashEntry {
	    id: number;
	    kind: string;
	    label: string;
	    deletedAt: string;
	    payload: number[];
	
	    static createFrom(source: any = {}) {
	        return new TrashEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.label = source["label"];
	        this.deletedAt = source["deletedAt"];
	        this.payload = source["payload"];
	    }
	}
	export class TrashWarning {
	    code: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new TrashWarning(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	    }
	}
	export class TrashRestore {
	    id: number;
	    warnings?: TrashWarning[];
	
	    static createFrom(source: any = {}) {
	        return new TrashRestore(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.warnings = this.convertValues(source["warnings"], TrashWarning);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

export namespace duel {
	
	export class Cadence {
	    name?: string;
	    reserve?: number;
	    reservePerPoint?: number;
	    delay: number;
	    timeOut?: string;
	
	    static createFrom(source: any = {}) {
	        return new Cadence(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.reserve = source["reserve"];
	        this.reservePerPoint = source["reservePerPoint"];
	        this.delay = source["delay"];
	        this.timeOut = source["timeOut"];
	    }
	}
	export class ClockState {
	    cadence: Cadence;
	    reserve: number[];
	    turn: number;
	    spent: number;
	    overTime?: number;
	
	    static createFrom(source: any = {}) {
	        return new ClockState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cadence = this.convertValues(source["cadence"], Cadence);
	        this.reserve = source["reserve"];
	        this.turn = source["turn"];
	        this.spent = source["spent"];
	        this.overTime = source["overTime"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Decision {
	    side: number;
	    kind: string;
	    position: domain.Position;
	    // Go type: time
	    since: any;
	    resignPoints: number[];
	
	    static createFrom(source: any = {}) {
	        return new Decision(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.side = source["side"];
	        this.kind = source["kind"];
	        this.position = this.convertValues(source["position"], domain.Position);
	        this.since = this.convertValues(source["since"], null);
	        this.resignPoints = source["resignPoints"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DeclaredBot {
	    configuration: string;
	    engine: string;
	
	    static createFrom(source: any = {}) {
	        return new DeclaredBot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.configuration = source["configuration"];
	        this.engine = source["engine"];
	    }
	}
	export class Ending {
	    matchId: number;
	    diceSeed?: string;
	    discarded?: boolean;
	    forfeited?: number;
	    overTime?: number;
	    winner: number;
	    result?: string;
	    points: number;
	
	    static createFrom(source: any = {}) {
	        return new Ending(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matchId = source["matchId"];
	        this.diceSeed = source["diceSeed"];
	        this.discarded = source["discarded"];
	        this.forfeited = source["forfeited"];
	        this.overTime = source["overTime"];
	        this.winner = source["winner"];
	        this.result = source["result"];
	        this.points = source["points"];
	    }
	}
	export class MatchClock {
	    start: number[];
	    remaining: number[];
	
	    static createFrom(source: any = {}) {
	        return new MatchClock(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.start = source["start"];
	        this.remaining = source["remaining"];
	    }
	}
	export class Origin {
	    match_id: number;
	    start: string;
	    dice_seed: string;
	    stopped_early: boolean;
	    over_time: number;
	    bot_level: string;
	    cadence: string;
	    bot_engine: string;
	    declared_bots?: storage.DeclaredBot[];
	    contributions?: string[];
	    fingerprint: string;
	    cadence_settings?: Cadence;
	    lost_on_time: boolean;
	    clock?: MatchClock;
	    roll_seed?: string;
	
	    static createFrom(source: any = {}) {
	        return new Origin(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.match_id = source["match_id"];
	        this.start = source["start"];
	        this.dice_seed = source["dice_seed"];
	        this.stopped_early = source["stopped_early"];
	        this.over_time = source["over_time"];
	        this.bot_level = source["bot_level"];
	        this.cadence = source["cadence"];
	        this.bot_engine = source["bot_engine"];
	        this.declared_bots = this.convertValues(source["declared_bots"], storage.DeclaredBot);
	        this.contributions = source["contributions"];
	        this.fingerprint = source["fingerprint"];
	        this.cadence_settings = this.convertValues(source["cadence_settings"], Cadence);
	        this.lost_on_time = source["lost_on_time"];
	        this.clock = this.convertValues(source["clock"], MatchClock);
	        this.roll_seed = source["roll_seed"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Play {
	    side: number;
	    kind: string;
	    steps?: domain.CheckerStep[];
	    level?: number;
	
	    static createFrom(source: any = {}) {
	        return new Play(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.side = source["side"];
	        this.kind = source["kind"];
	        this.steps = this.convertValues(source["steps"], domain.CheckerStep);
	        this.level = source["level"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SideSpec {
	    kind: string;
	    name?: string;
	    level?: string;
	    declared?: DeclaredBot;
	
	    static createFrom(source: any = {}) {
	        return new SideSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.level = source["level"];
	        this.declared = this.convertValues(source["declared"], DeclaredBot);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Settings {
	    matchLength: number;
	    jacoby: boolean;
	    start?: domain.Position;
	    away?: number[];
	    reroll?: boolean;
	    afterCube?: boolean;
	    singleGame?: boolean;
	    sides: SideSpec[];
	    discardAtEnd?: boolean;
	    cadence?: Cadence;
	    combinedSeed?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matchLength = source["matchLength"];
	        this.jacoby = source["jacoby"];
	        this.start = this.convertValues(source["start"], domain.Position);
	        this.away = source["away"];
	        this.reroll = source["reroll"];
	        this.afterCube = source["afterCube"];
	        this.singleGame = source["singleGame"];
	        this.sides = this.convertValues(source["sides"], SideSpec);
	        this.discardAtEnd = source["discardAtEnd"];
	        this.cadence = this.convertValues(source["cadence"], Cadence);
	        this.combinedSeed = source["combinedSeed"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class State {
	    id: number;
	    revision: number;
	    header: transcript.Header;
	    start?: domain.Position;
	    singleGame?: boolean;
	    sides: SideSpec[];
	    fingerprint: string;
	    botEngine?: string;
	    actions: transcript.Action[];
	    games: transcript.GameInfo[];
	    score: number[];
	    awaiting?: Decision;
	    clock?: ClockState;
	    combinedSeed?: boolean;
	    contributions: string[];
	    awaitingContribution?: number[];
	    ended?: Ending;
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.revision = source["revision"];
	        this.header = this.convertValues(source["header"], transcript.Header);
	        this.start = this.convertValues(source["start"], domain.Position);
	        this.singleGame = source["singleGame"];
	        this.sides = this.convertValues(source["sides"], SideSpec);
	        this.fingerprint = source["fingerprint"];
	        this.botEngine = source["botEngine"];
	        this.actions = this.convertValues(source["actions"], transcript.Action);
	        this.games = this.convertValues(source["games"], transcript.GameInfo);
	        this.score = source["score"];
	        this.awaiting = this.convertValues(source["awaiting"], Decision);
	        this.clock = this.convertValues(source["clock"], ClockState);
	        this.combinedSeed = source["combinedSeed"];
	        this.contributions = source["contributions"];
	        this.awaitingContribution = source["awaitingContribution"];
	        this.ended = this.convertValues(source["ended"], Ending);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Summary {
	    id: number;
	    label: string;
	    createdAt: string;
	    updatedAt: string;
	    open: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Summary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.open = source["open"];
	    }
	}

}

export namespace engine {
	
	export class EPCResult {
	    epc: number;
	    meanRolls: number;
	    stdDev: number;
	    pipCount: number;
	    wastage: number;
	
	    static createFrom(source: any = {}) {
	        return new EPCResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.epc = source["epc"];
	        this.meanRolls = source["meanRolls"];
	        this.stdDev = source["stdDev"];
	        this.pipCount = source["pipCount"];
	        this.wastage = source["wastage"];
	    }
	}
	export class Explanation {
	    theme: string;
	    costMp: number;
	    blots?: number;
	    bestBlots?: number;
	    gammonPct?: number;
	    points?: number;
	    bestPoints?: number;
	    best: string;
	
	    static createFrom(source: any = {}) {
	        return new Explanation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.costMp = source["costMp"];
	        this.blots = source["blots"];
	        this.bestBlots = source["bestBlots"];
	        this.gammonPct = source["gammonPct"];
	        this.points = source["points"];
	        this.bestPoints = source["bestPoints"];
	        this.best = source["best"];
	    }
	}
	export class QuizVerdict {
	    legal: boolean;
	    matched: boolean;
	    notation: string;
	    best: string;
	    errorMp: number;
	
	    static createFrom(source: any = {}) {
	        return new QuizVerdict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.legal = source["legal"];
	        this.matched = source["matched"];
	        this.notation = source["notation"];
	        this.best = source["best"];
	        this.errorMp = source["errorMp"];
	    }
	}

}

export namespace evalmap {
	
	export class RollMapRow {
	    die1: number;
	    die2: number;
	    weight: number;
	    move?: string;
	    dance?: boolean;
	    equity: number;
	    marketLost?: boolean;
	    ply: number;
	
	    static createFrom(source: any = {}) {
	        return new RollMapRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.die1 = source["die1"];
	        this.die2 = source["die2"];
	        this.weight = source["weight"];
	        this.move = source["move"];
	        this.dance = source["dance"];
	        this.equity = source["equity"];
	        this.marketLost = source["marketLost"];
	        this.ply = source["ply"];
	    }
	}

}

export namespace gui {
	
	export class AnalysisDetail {
	    engine: string;
	    level: string;
	    rollout?: string;
	    cover: string;
	    reach: string;
	    reachCount: number;
	    perSecond: number;
	    secondsLeft: number;
	    caughtUp?: boolean;
	    evaluated: number;
	    builtInMet: number;
	    errors: number;
	    refused: number;
	    refusedRange: number;
	    refusedMixed: number;
	    refusedOther: number;
	    failed: number;
	    noMove: number;
	    failedReason?: string;
	
	    static createFrom(source: any = {}) {
	        return new AnalysisDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engine = source["engine"];
	        this.level = source["level"];
	        this.rollout = source["rollout"];
	        this.cover = source["cover"];
	        this.reach = source["reach"];
	        this.reachCount = source["reachCount"];
	        this.perSecond = source["perSecond"];
	        this.secondsLeft = source["secondsLeft"];
	        this.caughtUp = source["caughtUp"];
	        this.evaluated = source["evaluated"];
	        this.builtInMet = source["builtInMet"];
	        this.errors = source["errors"];
	        this.refused = source["refused"];
	        this.refusedRange = source["refusedRange"];
	        this.refusedMixed = source["refusedMixed"];
	        this.refusedOther = source["refusedOther"];
	        this.failed = source["failed"];
	        this.noMove = source["noMove"];
	        this.failedReason = source["failedReason"];
	    }
	}
	export class AnalysisLevel {
	    name: string;
	    instant: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AnalysisLevel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.instant = source["instant"];
	    }
	}
	export class AnalysisEngine {
	    name: string;
	    version: string;
	    levels: AnalysisLevel[];
	    beavers: boolean;
	    met: boolean;
	    pruning: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AnalysisEngine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.levels = this.convertValues(source["levels"], AnalysisLevel);
	        this.beavers = source["beavers"];
	        this.met = source["met"];
	        this.pruning = source["pruning"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class AnalysisRequest {
	    group: number;
	    scope: batch.Scope;
	    settings: analyst.Settings;
	    label: string;
	    rollout?: string;
	
	    static createFrom(source: any = {}) {
	        return new AnalysisRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.group = source["group"];
	        this.scope = this.convertValues(source["scope"], batch.Scope);
	        this.settings = this.convertValues(source["settings"], analyst.Settings);
	        this.label = source["label"];
	        this.rollout = source["rollout"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AssistantRequest {
	    preset: string;
	    baseURL: string;
	    model: string;
	    write: boolean;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new AssistantRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.preset = source["preset"];
	        this.baseURL = source["baseURL"];
	        this.model = source["model"];
	        this.write = source["write"];
	        this.text = source["text"];
	    }
	}
	export class BearoffCandidate {
	    domain: string;
	    kind: string;
	    points: number;
	    checkers: number;
	    size: number;
	    ram_needed: number;
	    seconds: number;
	    fits: boolean;
	    reason: string;
	    present: boolean;
	    verdict: string;
	    interrupted: boolean;
	    percent: number;
	
	    static createFrom(source: any = {}) {
	        return new BearoffCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.domain = source["domain"];
	        this.kind = source["kind"];
	        this.points = source["points"];
	        this.checkers = source["checkers"];
	        this.size = source["size"];
	        this.ram_needed = source["ram_needed"];
	        this.seconds = source["seconds"];
	        this.fits = source["fits"];
	        this.reason = source["reason"];
	        this.present = source["present"];
	        this.verdict = source["verdict"];
	        this.interrupted = source["interrupted"];
	        this.percent = source["percent"];
	    }
	}
	export class BearoffFile {
	    name: string;
	    domain: string;
	    size: number;
	    verdict: string;
	
	    static createFrom(source: any = {}) {
	        return new BearoffFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.domain = source["domain"];
	        this.size = source["size"];
	        this.verdict = source["verdict"];
	    }
	}
	export class BearoffPlan {
	    cores: number;
	    default_cores: number;
	    ram_available: number;
	    rate_measured: boolean;
	    data_dir: string;
	    files: BearoffFile[];
	    candidates: BearoffCandidate[];
	
	    static createFrom(source: any = {}) {
	        return new BearoffPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cores = source["cores"];
	        this.default_cores = source["default_cores"];
	        this.ram_available = source["ram_available"];
	        this.rate_measured = source["rate_measured"];
	        this.data_dir = source["data_dir"];
	        this.files = this.convertValues(source["files"], BearoffFile);
	        this.candidates = this.convertValues(source["candidates"], BearoffCandidate);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BearoffStatus {
	    ready: boolean;
	    generating: string;
	    missing: string[];
	    data_dir: string;
	    active_domain: number;
	    active_origin: string;
	    external_path: string;
	    one_sided_ready: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BearoffStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ready = source["ready"];
	        this.generating = source["generating"];
	        this.missing = source["missing"];
	        this.data_dir = source["data_dir"];
	        this.active_domain = source["active_domain"];
	        this.active_origin = source["active_origin"];
	        this.external_path = source["external_path"];
	        this.one_sided_ready = source["one_sided_ready"];
	    }
	}
	export class ElsewhereGroupReport {
	    group: number;
	    path: string;
	    positionId: number;
	    analysis?: domain.PositionAnalysis;
	    metName?: string;
	    otherMet: boolean;
	    comments: domain.CommentEntry[];
	    plays: storage.ElsewherePlay[];
	    matchesTotal: number;
	    playsTruncated: boolean;
	    neighbours: storage.ElsewhereNeighbour[];
	
	    static createFrom(source: any = {}) {
	        return new ElsewhereGroupReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.group = source["group"];
	        this.path = source["path"];
	        this.positionId = source["positionId"];
	        this.analysis = this.convertValues(source["analysis"], domain.PositionAnalysis);
	        this.metName = source["metName"];
	        this.otherMet = source["otherMet"];
	        this.comments = this.convertValues(source["comments"], domain.CommentEntry);
	        this.plays = this.convertValues(source["plays"], storage.ElsewherePlay);
	        this.matchesTotal = source["matchesTotal"];
	        this.playsTruncated = source["playsTruncated"];
	        this.neighbours = this.convertValues(source["neighbours"], storage.ElsewhereNeighbour);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ElsewhereObjectGroup {
	    group: number;
	    path: string;
	    id: number;
	    name: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new ElsewhereObjectGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.group = source["group"];
	        this.path = source["path"];
	        this.id = source["id"];
	        this.name = source["name"];
	        this.count = source["count"];
	    }
	}
	export class ElsewhereView {
	    zobrist: number;
	    judge: storage.Judge;
	    groups: ElsewhereGroupReport[];
	
	    static createFrom(source: any = {}) {
	        return new ElsewhereView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.zobrist = source["zobrist"];
	        this.judge = this.convertValues(source["judge"], storage.Judge);
	        this.groups = this.convertValues(source["groups"], ElsewhereGroupReport);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class FileDialogResponse {
	    file_path: string;
	    content: string;
	    error?: string;
	    cancelled?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FileDialogResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file_path = source["file_path"];
	        this.content = source["content"];
	        this.error = source["error"];
	        this.cancelled = source["cancelled"];
	    }
	}
	export class PositionFacts {
	    playerWinChance: number;
	    playerGammonChance: number;
	    playerBackgammonChance: number;
	    opponentWinChance: number;
	    opponentGammonChance: number;
	    opponentBackgammonChance: number;
	    cubelessEquity: number;
	
	    static createFrom(source: any = {}) {
	        return new PositionFacts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.playerWinChance = source["playerWinChance"];
	        this.playerGammonChance = source["playerGammonChance"];
	        this.playerBackgammonChance = source["playerBackgammonChance"];
	        this.opponentWinChance = source["opponentWinChance"];
	        this.opponentGammonChance = source["opponentGammonChance"];
	        this.opponentBackgammonChance = source["opponentBackgammonChance"];
	        this.cubelessEquity = source["cubelessEquity"];
	    }
	}
	export class GammonNetEvalResult {
	    moves?: domain.CheckerMove[];
	    cube?: domain.DoublingCubeAnalysis;
	    race?: race.Eval;
	    preRoll?: PositionFacts;
	    cubeVerdict?: string;
	    refused?: boolean;
	    refusalReason?: string;
	    metId: number;
	    builtInMet?: boolean;
	    level?: string;
	    provisional?: boolean;
	    tag?: number;
	    partial?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new GammonNetEvalResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.moves = this.convertValues(source["moves"], domain.CheckerMove);
	        this.cube = this.convertValues(source["cube"], domain.DoublingCubeAnalysis);
	        this.race = this.convertValues(source["race"], race.Eval);
	        this.preRoll = this.convertValues(source["preRoll"], PositionFacts);
	        this.cubeVerdict = source["cubeVerdict"];
	        this.refused = source["refused"];
	        this.refusalReason = source["refusalReason"];
	        this.metId = source["metId"];
	        this.builtInMet = source["builtInMet"];
	        this.level = source["level"];
	        this.provisional = source["provisional"];
	        this.tag = source["tag"];
	        this.partial = source["partial"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ImportFileError {
	    file: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportFileError(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.message = source["message"];
	    }
	}
	export class ImportFilesSummary {
	    succeeded: number;
	    skipped: number;
	    failed: number;
	    errors: ImportFileError[];
	    hadMatches: boolean;
	    lastPositionID: number;
	    cancelled: boolean;
	    group: number;
	    report?: domain.ImportBatch;
	    journal: domain.ImportFileEntry[];
	    batchClosed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ImportFilesSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.succeeded = source["succeeded"];
	        this.skipped = source["skipped"];
	        this.failed = source["failed"];
	        this.errors = this.convertValues(source["errors"], ImportFileError);
	        this.hadMatches = source["hadMatches"];
	        this.lastPositionID = source["lastPositionID"];
	        this.cancelled = source["cancelled"];
	        this.group = source["group"];
	        this.report = this.convertValues(source["report"], domain.ImportBatch);
	        this.journal = this.convertValues(source["journal"], domain.ImportFileEntry);
	        this.batchClosed = source["batchClosed"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class InterruptedAnalysis {
	    id: number;
	    label: string;
	    detail: AnalysisDetail;
	    left: number;
	
	    static createFrom(source: any = {}) {
	        return new InterruptedAnalysis(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.detail = this.convertValues(source["detail"], AnalysisDetail);
	        this.left = source["left"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class JobCores {
	    used: number;
	    total: number;
	
	    static createFrom(source: any = {}) {
	        return new JobCores(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.used = source["used"];
	        this.total = source["total"];
	    }
	}
	export class LibraryGroup {
	    id: number;
	    path: string;
	    active: boolean;
	    readOnly: boolean;
	    locked: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LibraryGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.path = source["path"];
	        this.active = source["active"];
	        this.readOnly = source["readOnly"];
	        this.locked = source["locked"];
	    }
	}
	export class MCPHostConfig {
	    enabled: boolean;
	    port: number;
	    write: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MCPHostConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.port = source["port"];
	        this.write = source["write"];
	    }
	}
	export class MCPHostStatus {
	    running: boolean;
	    url: string;
	    write: boolean;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new MCPHostStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.url = source["url"];
	        this.write = source["write"];
	        this.error = source["error"];
	    }
	}
	export class MediaSupport {
	    playable: boolean;
	    missing: string[];
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new MediaSupport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.playable = source["playable"];
	        this.missing = source["missing"];
	        this.command = source["command"];
	    }
	}
	
	export class RolloutPreset {
	    name: string;
	    settings: rollout.Settings;
	
	    static createFrom(source: any = {}) {
	        return new RolloutPreset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.settings = this.convertValues(source["settings"], rollout.Settings);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RolloutRequest {
	    positionId: number;
	    position?: domain.Position;
	    settings: rollout.Settings;
	    moves?: string[];
	    store: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RolloutRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.positionId = source["positionId"];
	        this.position = this.convertValues(source["position"], domain.Position);
	        this.settings = this.convertValues(source["settings"], rollout.Settings);
	        this.moves = source["moves"];
	        this.store = source["store"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RolloutStatus {
	    job: number;
	    running: boolean;
	    kind?: string;
	    positionId?: number;
	    done: number;
	    total: number;
	    games: number;
	    maxGames: number;
	
	    static createFrom(source: any = {}) {
	        return new RolloutStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.job = source["job"];
	        this.running = source["running"];
	        this.kind = source["kind"];
	        this.positionId = source["positionId"];
	        this.done = source["done"];
	        this.total = source["total"];
	        this.games = source["games"];
	        this.maxGames = source["maxGames"];
	    }
	}
	export class SyncError {
	    kind: string;
	    message: string;
	    allowance?: syncremote.AllowanceFigures;
	    stateFile?: string;
	
	    static createFrom(source: any = {}) {
	        return new SyncError(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.message = source["message"];
	        this.allowance = this.convertValues(source["allowance"], syncremote.AllowanceFigures);
	        this.stateFile = source["stateFile"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SyncStatus {
	    running: boolean;
	    server: string;
	    hasToken: boolean;
	    lastSuccess: string;
	    error?: SyncError;
	    result?: syncremote.Result;
	    skipped: syncremote.Skip[];
	
	    static createFrom(source: any = {}) {
	        return new SyncStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.server = source["server"];
	        this.hasToken = source["hasToken"];
	        this.lastSuccess = source["lastSuccess"];
	        this.error = this.convertValues(source["error"], SyncError);
	        this.result = this.convertValues(source["result"], syncremote.Result);
	        this.skipped = this.convertValues(source["skipped"], syncremote.Skip);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TournamentDisplayConfig {
	    tournamentId: number;
	    port: number;
	    address: string;
	
	    static createFrom(source: any = {}) {
	        return new TournamentDisplayConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tournamentId = source["tournamentId"];
	        this.port = source["port"];
	        this.address = source["address"];
	    }
	}
	export class TournamentDisplayStatus {
	    running: boolean;
	    tournamentId: number;
	    addresses: string[];
	    publicAddresses: string[];
	    address: string;
	    url: string;
	    localUrl: string;
	    qr: string;
	    error: string;
	    errorPort: number;
	
	    static createFrom(source: any = {}) {
	        return new TournamentDisplayStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.tournamentId = source["tournamentId"];
	        this.addresses = source["addresses"];
	        this.publicAddresses = source["publicAddresses"];
	        this.address = source["address"];
	        this.url = source["url"];
	        this.localUrl = source["localUrl"];
	        this.qr = source["qr"];
	        this.error = source["error"];
	        this.errorPort = source["errorPort"];
	    }
	}
	export class TransferBatch {
	    group: number;
	    whole: boolean;
	    positionIDs: number[];
	    matchIDs: number[];
	    tournamentIDs: number[];
	    collectionIDs: number[];
	    lessonIDs: number[];
	    deckIDs: number[];
	    without: string[];
	
	    static createFrom(source: any = {}) {
	        return new TransferBatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.group = source["group"];
	        this.whole = source["whole"];
	        this.positionIDs = source["positionIDs"];
	        this.matchIDs = source["matchIDs"];
	        this.tournamentIDs = source["tournamentIDs"];
	        this.collectionIDs = source["collectionIDs"];
	        this.lessonIDs = source["lessonIDs"];
	        this.deckIDs = source["deckIDs"];
	        this.without = source["without"];
	    }
	}
	export class TransferPlanGroup {
	    group: number;
	    added: number[];
	    held: number[];
	
	    static createFrom(source: any = {}) {
	        return new TransferPlanGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.group = source["group"];
	        this.added = source["added"];
	        this.held = source["held"];
	    }
	}
	export class TransferPlan {
	    positions: number;
	    added: number;
	    held: number;
	    atMost: boolean;
	    groups: TransferPlanGroup[];
	
	    static createFrom(source: any = {}) {
	        return new TransferPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.positions = source["positions"];
	        this.added = source["added"];
	        this.held = source["held"];
	        this.atMost = source["atMost"];
	        this.groups = this.convertValues(source["groups"], TransferPlanGroup);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class TransferSummary {
	    group: number;
	    positions: number;
	    matches: number;
	    tournaments: number;
	    alreadyHeld: number;
	    collections: number;
	    lessons: number;
	    decks: number;
	    errors: string[];
	    cancelled: boolean;
	    receipt: number;
	
	    static createFrom(source: any = {}) {
	        return new TransferSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.group = source["group"];
	        this.positions = source["positions"];
	        this.matches = source["matches"];
	        this.tournaments = source["tournaments"];
	        this.alreadyHeld = source["alreadyHeld"];
	        this.collections = source["collections"];
	        this.lessons = source["lessons"];
	        this.decks = source["decks"];
	        this.errors = source["errors"];
	        this.cancelled = source["cancelled"];
	        this.receipt = source["receipt"];
	    }
	}
	export class UpdateCheckResult {
	    packageManaged: boolean;
	    latestVersion?: string;
	    htmlUrl?: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateCheckResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.packageManaged = source["packageManaged"];
	        this.latestVersion = source["latestVersion"];
	        this.htmlUrl = source["htmlUrl"];
	    }
	}
	export class VideoMuxReport {
	    checked: boolean;
	    faulty: number[];
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new VideoMuxReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.checked = source["checked"];
	        this.faulty = source["faulty"];
	        this.command = source["command"];
	    }
	}
	export class VideoRepair {
	    path: string;
	    noFFmpeg: boolean;
	    cancelled: boolean;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new VideoRepair(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.noFFmpeg = source["noFFmpeg"];
	        this.cancelled = source["cancelled"];
	        this.reason = source["reason"];
	    }
	}
	export class ViewerEntry {
	    id: number;
	    label: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new ViewerEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.count = source["count"];
	    }
	}
	export class ViewerCatalog {
	    matches: ViewerEntry[];
	    collections: ViewerEntry[];
	
	    static createFrom(source: any = {}) {
	        return new ViewerCatalog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matches = this.convertValues(source["matches"], ViewerEntry);
	        this.collections = this.convertValues(source["collections"], ViewerEntry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ViewerItem {
	    position: domain.Position;
	    analysis?: domain.PositionAnalysis;
	    comment: string;
	
	    static createFrom(source: any = {}) {
	        return new ViewerItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.position = this.convertValues(source["position"], domain.Position);
	        this.analysis = this.convertValues(source["analysis"], domain.PositionAnalysis);
	        this.comment = source["comment"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ViewerSource {
	    kind: string;
	    id: number;
	
	    static createFrom(source: any = {}) {
	        return new ViewerSource(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.id = source["id"];
	    }
	}
	export class ViewerStep {
	    positionId: number;
	    gameNumber?: number;
	    moveNumber?: number;
	    player?: number;
	    played?: string;
	
	    static createFrom(source: any = {}) {
	        return new ViewerStep(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.positionId = source["positionId"];
	        this.gameNumber = source["gameNumber"];
	        this.moveNumber = source["moveNumber"];
	        this.player = source["player"];
	        this.played = source["played"];
	    }
	}
	export class WatchStatus {
	    running: boolean;
	    folder: string;
	    intervalSeconds: number;
	    group: number;
	
	    static createFrom(source: any = {}) {
	        return new WatchStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.folder = source["folder"];
	        this.intervalSeconds = source["intervalSeconds"];
	        this.group = source["group"];
	    }
	}

}

export namespace image {
	
	export class Point {
	    X: number;
	    Y: number;
	
	    static createFrom(source: any = {}) {
	        return new Point(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.X = source["X"];
	        this.Y = source["Y"];
	    }
	}
	export class Rectangle {
	    Min: Point;
	    Max: Point;
	
	    static createFrom(source: any = {}) {
	        return new Rectangle(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Min = this.convertValues(source["Min"], Point);
	        this.Max = this.convertValues(source["Max"], Point);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace ingest {
	
	export class ArchiveSkip {
	    matchId: number;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new ArchiveSkip(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matchId = source["matchId"];
	        this.reason = source["reason"];
	    }
	}
	export class ArchiveExport {
	    matches: number;
	    codes: number;
	    bytes: number;
	    skipped?: ArchiveSkip[];
	
	    static createFrom(source: any = {}) {
	        return new ArchiveExport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matches = source["matches"];
	        this.codes = source["codes"];
	        this.bytes = source["bytes"];
	        this.skipped = this.convertValues(source["skipped"], ArchiveSkip);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class DBAnalysis {
	    sourceVersion: string;
	    positions: number;
	    positionsHeld: number;
	    matches: number;
	    matchesKnown: number;
	    collections: number;
	    lessons: number;
	    decks: number;
	    unreadable?: string[];
	
	    static createFrom(source: any = {}) {
	        return new DBAnalysis(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sourceVersion = source["sourceVersion"];
	        this.positions = source["positions"];
	        this.positionsHeld = source["positionsHeld"];
	        this.matches = source["matches"];
	        this.matchesKnown = source["matchesKnown"];
	        this.collections = source["collections"];
	        this.lessons = source["lessons"];
	        this.decks = source["decks"];
	        this.unreadable = source["unreadable"];
	    }
	}
	export class PlannedRow {
	    id: number;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new PlannedRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	    }
	}
	export class ExportPlan {
	    positions: number;
	    comments: number;
	    matches: number;
	    tournaments: number;
	    directions: number;
	    slots: number;
	    rencontres: number;
	    collections: number;
	    lessons: number;
	    ankiDecks: number;
	    transcriptions: number;
	    aliases: number;
	    filters: number;
	    frozenCollections: PlannedRow[];
	    degradedAnkiDecks: PlannedRow[];
	
	    static createFrom(source: any = {}) {
	        return new ExportPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.positions = source["positions"];
	        this.comments = source["comments"];
	        this.matches = source["matches"];
	        this.tournaments = source["tournaments"];
	        this.directions = source["directions"];
	        this.slots = source["slots"];
	        this.rencontres = source["rencontres"];
	        this.collections = source["collections"];
	        this.lessons = source["lessons"];
	        this.ankiDecks = source["ankiDecks"];
	        this.transcriptions = source["transcriptions"];
	        this.aliases = source["aliases"];
	        this.filters = source["filters"];
	        this.frozenCollections = this.convertValues(source["frozenCollections"], PlannedRow);
	        this.degradedAnkiDecks = this.convertValues(source["degradedAnkiDecks"], PlannedRow);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ExportReport {
	    path: string;
	    positions: number;
	    analyses: number;
	    comments: number;
	    signedComments: number;
	    unsignedOwnComments: number;
	    matches: number;
	    games: number;
	    moves: number;
	    moveAnalyses: number;
	    collections: number;
	    tournaments: number;
	    filters: number;
	    filtersLeft?: number;
	    ankiDecks: number;
	    transcriptions: number;
	    lessons: number;
	    aliases: number;
	    skipped: number;
	    degradedAnkiDecks: number;
	    directions: number;
	    slots: number;
	    rencontres: number;
	    syncHeld?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ExportReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.positions = source["positions"];
	        this.analyses = source["analyses"];
	        this.comments = source["comments"];
	        this.signedComments = source["signedComments"];
	        this.unsignedOwnComments = source["unsignedOwnComments"];
	        this.matches = source["matches"];
	        this.games = source["games"];
	        this.moves = source["moves"];
	        this.moveAnalyses = source["moveAnalyses"];
	        this.collections = source["collections"];
	        this.tournaments = source["tournaments"];
	        this.filters = source["filters"];
	        this.filtersLeft = source["filtersLeft"];
	        this.ankiDecks = source["ankiDecks"];
	        this.transcriptions = source["transcriptions"];
	        this.lessons = source["lessons"];
	        this.aliases = source["aliases"];
	        this.skipped = source["skipped"];
	        this.degradedAnkiDecks = source["degradedAnkiDecks"];
	        this.directions = source["directions"];
	        this.slots = source["slots"];
	        this.rencontres = source["rencontres"];
	        this.syncHeld = source["syncHeld"];
	    }
	}
	export class FileOutcome {
	    index: number;
	    path: string;
	    size: number;
	    mod_time?: string;
	    sha256?: string;
	    status: string;
	    match_id?: number;
	    position_id?: number;
	    positions: number;
	    flags_applied?: number;
	    deepened?: number;
	    dropped_analyses?: number;
	    probable_duplicate?: domain.DuplicateSuspect;
	    player1?: string;
	    player2?: string;
	    games?: number;
	    error?: string;
	    code?: string;
	    duplicate_of: number;
	
	    static createFrom(source: any = {}) {
	        return new FileOutcome(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.path = source["path"];
	        this.size = source["size"];
	        this.mod_time = source["mod_time"];
	        this.sha256 = source["sha256"];
	        this.status = source["status"];
	        this.match_id = source["match_id"];
	        this.position_id = source["position_id"];
	        this.positions = source["positions"];
	        this.flags_applied = source["flags_applied"];
	        this.deepened = source["deepened"];
	        this.dropped_analyses = source["dropped_analyses"];
	        this.probable_duplicate = this.convertValues(source["probable_duplicate"], domain.DuplicateSuspect);
	        this.player1 = source["player1"];
	        this.player2 = source["player2"];
	        this.games = source["games"];
	        this.error = source["error"];
	        this.code = source["code"];
	        this.duplicate_of = source["duplicate_of"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PlannedIDs {
	    family: string;
	    total: number;
	    offset: number;
	    ids: number[];
	
	    static createFrom(source: any = {}) {
	        return new PlannedIDs(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.family = source["family"];
	        this.total = source["total"];
	        this.offset = source["offset"];
	        this.ids = source["ids"];
	    }
	}
	
	export class RepairCounts {
	    moves: number;
	    positioned: number;
	    scored: number;
	
	    static createFrom(source: any = {}) {
	        return new RepairCounts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.moves = source["moves"];
	        this.positioned = source["positioned"];
	        this.scored = source["scored"];
	    }
	}
	export class RepairReport {
	    match_id: number;
	    file_path: string;
	    swapped: boolean;
	    before: RepairCounts;
	    after: RepairCounts;
	    changed_moves: number;
	    rehomed_comments: number;
	    kept_comments: number;
	    dry_run: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RepairReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.match_id = source["match_id"];
	        this.file_path = source["file_path"];
	        this.swapped = source["swapped"];
	        this.before = this.convertValues(source["before"], RepairCounts);
	        this.after = this.convertValues(source["after"], RepairCounts);
	        this.changed_moves = source["changed_moves"];
	        this.rehomed_comments = source["rehomed_comments"];
	        this.kept_comments = source["kept_comments"];
	        this.dry_run = source["dry_run"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Summary {
	    savedPositions: number;
	    listPositions?: number;
	    listPositionsKnown?: number;
	    positionsLeftOut?: number;
	    matchesLeftOut?: number;
	    collectionsLeftOut?: number;
	    lessonsLeftOut?: number;
	    decksLeftOut?: number;
	    skippedDuplicates: number;
	    matches: number;
	    matchId?: number;
	    enriched?: number;
	    collections?: number;
	    livingCollectionsSkipped?: string[];
	    livingCollectionsFrozen?: string[];
	    livingCollectionsOnManual?: string[];
	    tournaments?: number;
	    transcriptions?: number;
	    aliases?: number;
	    directions?: number;
	    rencontres?: number;
	    unreadable?: string[];
	    lessons?: number;
	    decks?: number;
	    filters?: number;
	    mergedPositions?: number;
	    unchangedPositions?: number;
	    filtersLeftInFile?: number;
	    analysesSkipped?: number;
	    flagsApplied?: number;
	    deepened?: number;
	    droppedAnalyses?: number;
	    batchId?: number;
	
	    static createFrom(source: any = {}) {
	        return new Summary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.savedPositions = source["savedPositions"];
	        this.listPositions = source["listPositions"];
	        this.listPositionsKnown = source["listPositionsKnown"];
	        this.positionsLeftOut = source["positionsLeftOut"];
	        this.matchesLeftOut = source["matchesLeftOut"];
	        this.collectionsLeftOut = source["collectionsLeftOut"];
	        this.lessonsLeftOut = source["lessonsLeftOut"];
	        this.decksLeftOut = source["decksLeftOut"];
	        this.skippedDuplicates = source["skippedDuplicates"];
	        this.matches = source["matches"];
	        this.matchId = source["matchId"];
	        this.enriched = source["enriched"];
	        this.collections = source["collections"];
	        this.livingCollectionsSkipped = source["livingCollectionsSkipped"];
	        this.livingCollectionsFrozen = source["livingCollectionsFrozen"];
	        this.livingCollectionsOnManual = source["livingCollectionsOnManual"];
	        this.tournaments = source["tournaments"];
	        this.transcriptions = source["transcriptions"];
	        this.aliases = source["aliases"];
	        this.directions = source["directions"];
	        this.rencontres = source["rencontres"];
	        this.unreadable = source["unreadable"];
	        this.lessons = source["lessons"];
	        this.decks = source["decks"];
	        this.filters = source["filters"];
	        this.mergedPositions = source["mergedPositions"];
	        this.unchangedPositions = source["unchangedPositions"];
	        this.filtersLeftInFile = source["filtersLeftInFile"];
	        this.analysesSkipped = source["analysesSkipped"];
	        this.flagsApplied = source["flagsApplied"];
	        this.deepened = source["deepened"];
	        this.droppedAnalyses = source["droppedAnalyses"];
	        this.batchId = source["batchId"];
	    }
	}
	export class TransferReport {
	    exported: ExportReport;
	    imported: Summary;
	
	    static createFrom(source: any = {}) {
	        return new TransferReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.exported = this.convertValues(source["exported"], ExportReport);
	        this.imported = this.convertValues(source["imported"], Summary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace jobs {
	
	export class Info {
	    id: number;
	    kind: string;
	    label: string;
	    library: number;
	    priority: string;
	    state: string;
	    done: number;
	    total: number;
	    error?: string;
	    position: number;
	    ended: number;
	    yielded: boolean;
	    pausable: boolean;
	    cancelable: boolean;
	    detail?: any;
	
	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.label = source["label"];
	        this.library = source["library"];
	        this.priority = source["priority"];
	        this.state = source["state"];
	        this.done = source["done"];
	        this.total = source["total"];
	        this.error = source["error"];
	        this.position = source["position"];
	        this.ended = source["ended"];
	        this.yielded = source["yielded"];
	        this.pausable = source["pausable"];
	        this.cancelable = source["cancelable"];
	        this.detail = source["detail"];
	    }
	}

}

export namespace main {
	
	export class ArkIDDisplay {
	    bar?: string;
	    form?: string;
	    labels?: string;
	
	    static createFrom(source: any = {}) {
	        return new ArkIDDisplay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bar = source["bar"];
	        this.form = source["form"];
	        this.labels = source["labels"];
	    }
	}
	export class AssistantSettings {
	    on: boolean;
	    preset: string;
	    baseURL: string;
	    model: string;
	    write: boolean;
	    remoteAck: string;
	
	    static createFrom(source: any = {}) {
	        return new AssistantSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.on = source["on"];
	        this.preset = source["preset"];
	        this.baseURL = source["baseURL"];
	        this.model = source["model"];
	        this.write = source["write"];
	        this.remoteAck = source["remoteAck"];
	    }
	}
	export class BoardColors {
	    background: string;
	    border: string;
	    point1: string;
	    point2: string;
	    checker1: string;
	    checker2: string;
	    dice: string;
	    diceDot: string;
	    cube: string;
	    bar?: string;
	    outline?: string;
	    set: string[];
	
	    static createFrom(source: any = {}) {
	        return new BoardColors(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.background = source["background"];
	        this.border = source["border"];
	        this.point1 = source["point1"];
	        this.point2 = source["point2"];
	        this.checker1 = source["checker1"];
	        this.checker2 = source["checker2"];
	        this.dice = source["dice"];
	        this.diceDot = source["diceDot"];
	        this.cube = source["cube"];
	        this.bar = source["bar"];
	        this.outline = source["outline"];
	        this.set = source["set"];
	    }
	}
	export class TableSort {
	    column: string;
	    direction: string;
	
	    static createFrom(source: any = {}) {
	        return new TableSort(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.column = source["column"];
	        this.direction = source["direction"];
	    }
	}
	export class RolloutChoice {
	    preset: string;
	    engine?: string;
	    custom?: rollout.Settings;
	
	    static createFrom(source: any = {}) {
	        return new RolloutChoice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.preset = source["preset"];
	        this.engine = source["engine"];
	        this.custom = this.convertValues(source["custom"], rollout.Settings);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class StatsFilterPersisted {
	    player_name: string;
	    tournament_ids: number[];
	    date_from: string;
	    date_to: string;
	    decision_type?: number;
	    match_length: number[];
	    metric: string;
	    analysis_engine: string;
	    min_analysis_depth: number;
	
	    static createFrom(source: any = {}) {
	        return new StatsFilterPersisted(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.player_name = source["player_name"];
	        this.tournament_ids = source["tournament_ids"];
	        this.date_from = source["date_from"];
	        this.date_to = source["date_to"];
	        this.decision_type = source["decision_type"];
	        this.match_length = source["match_length"];
	        this.metric = source["metric"];
	        this.analysis_engine = source["analysis_engine"];
	        this.min_analysis_depth = source["min_analysis_depth"];
	    }
	}
	export class Config {
	    config_version: number;
	    window_width: number;
	    window_height: number;
	    last_database_path: string;
	    stats_filter?: StatsFilterPersisted;
	    rollout_choice?: RolloutChoice;
	    language?: string;
	    board_colors?: BoardColors;
	    ui_scale?: number;
	    like_limit?: number;
	    comment_author?: string;
	    like_max_distance?: number;
	    panel_position?: string;
	    panel_height?: number;
	    panel_width?: number;
	    panel_heights?: Record<string, number>;
	    page_step?: string;
	    tab_order?: string[];
	    duel_form?: string;
	    duel_animation?: string;
	    duel_click_validate?: boolean;
	    arkid_display: ArkIDDisplay;
	    hidden_tabs?: string[];
	    table_sorts?: Record<string, TableSort>;
	    bearoff_ts_path?: string;
	    bearoff_rate?: number;
	    analysis_rates?: Record<string, number>;
	    bearoff_cores?: number;
	    epc_challenge?: boolean;
	    training_seed_sources?: Record<string, string>;
	    display_engine?: string;
	    display_engine_level?: string;
	    analysis_engine?: string;
	    analysis_engine_level?: string;
	    gammonnet_display_ply?: number;
	    gammonnet_analysis_ply?: number;
	    gammonnet_prune_k?: number;
	    engine_notice_shown?: boolean;
	    gammonnet_transcription_ply?: number;
	    gammonnet_candidates?: number;
	    gammonnet_auto_analyze?: boolean;
	    map_match_length?: number;
	    check_for_updates?: boolean;
	    theme?: string;
	    image_export?: string;
	    paste_orientation?: string;
	    bearoff_side?: string;
	    watch_folder?: boolean;
	    watch_folder_path?: string;
	    watch_folder_interval_seconds?: number;
	    mcp_host?: boolean;
	    mcp_port?: number;
	    mcp_write?: boolean;
	    assistant?: boolean;
	    assistant_preset?: string;
	    assistant_base_url?: string;
	    assistant_model?: string;
	    assistant_write?: boolean;
	    assistant_remote_ack?: string;
	    sync_server?: string;
	    sync_auto?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.config_version = source["config_version"];
	        this.window_width = source["window_width"];
	        this.window_height = source["window_height"];
	        this.last_database_path = source["last_database_path"];
	        this.stats_filter = this.convertValues(source["stats_filter"], StatsFilterPersisted);
	        this.rollout_choice = this.convertValues(source["rollout_choice"], RolloutChoice);
	        this.language = source["language"];
	        this.board_colors = this.convertValues(source["board_colors"], BoardColors);
	        this.ui_scale = source["ui_scale"];
	        this.like_limit = source["like_limit"];
	        this.comment_author = source["comment_author"];
	        this.like_max_distance = source["like_max_distance"];
	        this.panel_position = source["panel_position"];
	        this.panel_height = source["panel_height"];
	        this.panel_width = source["panel_width"];
	        this.panel_heights = source["panel_heights"];
	        this.page_step = source["page_step"];
	        this.tab_order = source["tab_order"];
	        this.duel_form = source["duel_form"];
	        this.duel_animation = source["duel_animation"];
	        this.duel_click_validate = source["duel_click_validate"];
	        this.arkid_display = this.convertValues(source["arkid_display"], ArkIDDisplay);
	        this.hidden_tabs = source["hidden_tabs"];
	        this.table_sorts = this.convertValues(source["table_sorts"], TableSort, true);
	        this.bearoff_ts_path = source["bearoff_ts_path"];
	        this.bearoff_rate = source["bearoff_rate"];
	        this.analysis_rates = source["analysis_rates"];
	        this.bearoff_cores = source["bearoff_cores"];
	        this.epc_challenge = source["epc_challenge"];
	        this.training_seed_sources = source["training_seed_sources"];
	        this.display_engine = source["display_engine"];
	        this.display_engine_level = source["display_engine_level"];
	        this.analysis_engine = source["analysis_engine"];
	        this.analysis_engine_level = source["analysis_engine_level"];
	        this.gammonnet_display_ply = source["gammonnet_display_ply"];
	        this.gammonnet_analysis_ply = source["gammonnet_analysis_ply"];
	        this.gammonnet_prune_k = source["gammonnet_prune_k"];
	        this.engine_notice_shown = source["engine_notice_shown"];
	        this.gammonnet_transcription_ply = source["gammonnet_transcription_ply"];
	        this.gammonnet_candidates = source["gammonnet_candidates"];
	        this.gammonnet_auto_analyze = source["gammonnet_auto_analyze"];
	        this.map_match_length = source["map_match_length"];
	        this.check_for_updates = source["check_for_updates"];
	        this.theme = source["theme"];
	        this.image_export = source["image_export"];
	        this.paste_orientation = source["paste_orientation"];
	        this.bearoff_side = source["bearoff_side"];
	        this.watch_folder = source["watch_folder"];
	        this.watch_folder_path = source["watch_folder_path"];
	        this.watch_folder_interval_seconds = source["watch_folder_interval_seconds"];
	        this.mcp_host = source["mcp_host"];
	        this.mcp_port = source["mcp_port"];
	        this.mcp_write = source["mcp_write"];
	        this.assistant = source["assistant"];
	        this.assistant_preset = source["assistant_preset"];
	        this.assistant_base_url = source["assistant_base_url"];
	        this.assistant_model = source["assistant_model"];
	        this.assistant_write = source["assistant_write"];
	        this.assistant_remote_ack = source["assistant_remote_ack"];
	        this.sync_server = source["sync_server"];
	        this.sync_auto = source["sync_auto"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MCPHostSettings {
	    on: boolean;
	    port: number;
	    write: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MCPHostSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.on = source["on"];
	        this.port = source["port"];
	        this.write = source["write"];
	    }
	}
	
	
	export class SyncSettings {
	    server: string;
	    auto: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SyncSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.server = source["server"];
	        this.auto = source["auto"];
	    }
	}
	
	export class WatchFolderSettings {
	    on: boolean;
	    path: string;
	    intervalSeconds: number;
	
	    static createFrom(source: any = {}) {
	        return new WatchFolderSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.on = source["on"];
	        this.path = source["path"];
	        this.intervalSeconds = source["intervalSeconds"];
	    }
	}

}

export namespace maintenance {
	
	export class Run {
	    kind: string;
	    startedAt: number;
	    finishedAt: number;
	    changed: number;
	    outcome: string;
	
	    static createFrom(source: any = {}) {
	        return new Run(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.startedAt = source["startedAt"];
	        this.finishedAt = source["finishedAt"];
	        this.changed = source["changed"];
	        this.outcome = source["outcome"];
	    }
	}
	export class Line {
	    kind: string;
	    tier: string;
	    count?: number;
	    unit?: string;
	    listable: boolean;
	    runnable: boolean;
	    applicable: boolean;
	    last?: Run;
	
	    static createFrom(source: any = {}) {
	        return new Line(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.tier = source["tier"];
	        this.count = source["count"];
	        this.unit = source["unit"];
	        this.listable = source["listable"];
	        this.runnable = source["runnable"];
	        this.applicable = source["applicable"];
	        this.last = this.convertValues(source["last"], Run);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace mets {
	
	export class Status {
	    name: string;
	    current: string;
	    different: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.current = source["current"];
	        this.different = source["different"];
	    }
	}

}

export namespace openingbook {
	
	export class Answer {
	    opening: string;
	    openingPlay?: string;
	    reply: string;
	    score: string;
	    board?: domain.Board;
	    notation?: string;
	
	    static createFrom(source: any = {}) {
	        return new Answer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.opening = source["opening"];
	        this.openingPlay = source["openingPlay"];
	        this.reply = source["reply"];
	        this.score = source["score"];
	        this.board = this.convertValues(source["board"], domain.Board);
	        this.notation = source["notation"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Question {
	    empty: boolean;
	    roll?: string;
	    opening?: string;
	    openingPlay?: string;
	    reply?: string;
	    score?: string;
	    position: domain.Position;
	    xgid?: string;
	    candidates?: number;
	
	    static createFrom(source: any = {}) {
	        return new Question(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.empty = source["empty"];
	        this.roll = source["roll"];
	        this.opening = source["opening"];
	        this.openingPlay = source["openingPlay"];
	        this.reply = source["reply"];
	        this.score = source["score"];
	        this.position = this.convertValues(source["position"], domain.Position);
	        this.xgid = source["xgid"];
	        this.candidates = source["candidates"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class QuestionRequest {
	    roll?: string;
	    scores?: string[];
	    openings?: string[];
	    replies?: string[];
	    seed?: number;
	
	    static createFrom(source: any = {}) {
	        return new QuestionRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.roll = source["roll"];
	        this.scores = source["scores"];
	        this.openings = source["openings"];
	        this.replies = source["replies"];
	        this.seed = source["seed"];
	    }
	}
	export class Ranked {
	    move: string;
	    equity: number;
	    std_err: number;
	    games: number;
	    jsd: number;
	    gap: number;
	    sigma_diff: number;
	    ci95: number;
	    tied: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Ranked(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.move = source["move"];
	        this.equity = source["equity"];
	        this.std_err = source["std_err"];
	        this.games = source["games"];
	        this.jsd = source["jsd"];
	        this.gap = source["gap"];
	        this.sigma_diff = source["sigma_diff"];
	        this.ci95 = source["ci95"];
	        this.tied = source["tied"];
	    }
	}
	export class Status {
	    lines: number;
	    scores: string[];
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lines = source["lines"];
	        this.scores = source["scores"];
	    }
	}
	export class Verdict {
	    legal: boolean;
	    notation: string;
	    played: number;
	    right: boolean;
	    ranked: Ranked[];
	    signature: string;
	    games: number;
	    exact_bearoff: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Verdict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.legal = source["legal"];
	        this.notation = source["notation"];
	        this.played = source["played"];
	        this.right = source["right"];
	        this.ranked = this.convertValues(source["ranked"], Ranked);
	        this.signature = source["signature"];
	        this.games = source["games"];
	        this.exact_bearoff = source["exact_bearoff"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace parser {
	
	export class Result {
	    position: domain.Position;
	    analysis?: domain.PositionAnalysis;
	    comment: string;
	    format: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.position = this.convertValues(source["position"], domain.Position);
	        this.analysis = this.convertValues(source["analysis"], domain.PositionAnalysis);
	        this.comment = source["comment"];
	        this.format = source["format"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace printsheet {
	
	export class MatchOptions {
	    language?: string;
	    player?: string;
	    opponentBlunders: boolean;
	    analysis: boolean;
	    comments: boolean;
	    expanded: boolean;
	    reimportCode: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MatchOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.language = source["language"];
	        this.player = source["player"];
	        this.opponentBlunders = source["opponentBlunders"];
	        this.analysis = source["analysis"];
	        this.comments = source["comments"];
	        this.expanded = source["expanded"];
	        this.reimportCode = source["reimportCode"];
	    }
	}
	export class PositionSource {
	    ids?: number[];
	    query?: string;
	    collection?: number;
	
	    static createFrom(source: any = {}) {
	        return new PositionSource(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ids = source["ids"];
	        this.query = source["query"];
	        this.collection = source["collection"];
	    }
	}
	export class PositionsOptions {
	    language?: string;
	    title?: string;
	    analysis: boolean;
	    verso: boolean;
	    comments: boolean;
	    expanded: boolean;
	    reimportCode: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PositionsOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.language = source["language"];
	        this.title = source["title"];
	        this.analysis = source["analysis"];
	        this.verso = source["verso"];
	        this.comments = source["comments"];
	        this.expanded = source["expanded"];
	        this.reimportCode = source["reimportCode"];
	    }
	}

}

export namespace race {
	
	export class Side {
	    all_in_home: boolean;
	    checker_count: number;
	    farthest: number;
	    points?: number;
	    epc?: engine.EPCResult;
	
	    static createFrom(source: any = {}) {
	        return new Side(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.all_in_home = source["all_in_home"];
	        this.checker_count = source["checker_count"];
	        this.farthest = source["farthest"];
	        this.points = source["points"];
	        this.epc = this.convertValues(source["epc"], engine.EPCResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EPC {
	    bottom: Side;
	    top: Side;
	
	    static createFrom(source: any = {}) {
	        return new EPC(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bottom = this.convertValues(source["bottom"], Side);
	        this.top = this.convertValues(source["top"], Side);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BearoffQuestion {
	    generated: boolean;
	    refusal?: string;
	    source: string;
	    plies: number;
	    position: domain.Position;
	    epc: EPC;
	
	    static createFrom(source: any = {}) {
	        return new BearoffQuestion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.generated = source["generated"];
	        this.refusal = source["refusal"];
	        this.source = source["source"];
	        this.plies = source["plies"];
	        this.position = this.convertValues(source["position"], domain.Position);
	        this.epc = this.convertValues(source["epc"], EPC);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BearoffRequest {
	    source: string;
	    seed?: domain.Position;
	
	    static createFrom(source: any = {}) {
	        return new BearoffRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.seed = this.convertValues(source["seed"], domain.Position);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CubeVerdict {
	    cube_state: string;
	    cubeless: number;
	    no_double: number;
	    double_take: number;
	    double_pass: number;
	    verdict?: string;
	
	    static createFrom(source: any = {}) {
	        return new CubeVerdict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cube_state = source["cube_state"];
	        this.cubeless = source["cubeless"];
	        this.no_double = source["no_double"];
	        this.double_take = source["double_take"];
	        this.double_pass = source["double_pass"];
	        this.verdict = source["verdict"];
	    }
	}
	
	export class Eval {
	    regime: string;
	    on_roll: number;
	    source_checkers?: number;
	    win_prob: number;
	    win_gammon?: number;
	    win_backgammon?: number;
	    lose_gammon?: number;
	    lose_backgammon?: number;
	    sigma?: number;
	    p99?: number;
	    money?: CubeVerdict;
	    depth?: string;
	
	    static createFrom(source: any = {}) {
	        return new Eval(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.regime = source["regime"];
	        this.on_roll = source["on_roll"];
	        this.source_checkers = source["source_checkers"];
	        this.win_prob = source["win_prob"];
	        this.win_gammon = source["win_gammon"];
	        this.win_backgammon = source["win_backgammon"];
	        this.lose_gammon = source["lose_gammon"];
	        this.lose_backgammon = source["lose_backgammon"];
	        this.sigma = source["sigma"];
	        this.p99 = source["p99"];
	        this.money = this.convertValues(source["money"], CubeVerdict);
	        this.depth = source["depth"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Result {
	    bottom: Side;
	    top: Side;
	    race?: Eval;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bottom = this.convertValues(source["bottom"], Side);
	        this.top = this.convertValues(source["top"], Side);
	        this.race = this.convertValues(source["race"], Eval);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace rollout {
	
	export class Candidate {
	    move: string;
	    equity: number;
	    std_err: number;
	    ci95: number;
	    games: number;
	    jsd: number;
	    chances: number[];
	
	    static createFrom(source: any = {}) {
	        return new Candidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.move = source["move"];
	        this.equity = source["equity"];
	        this.std_err = source["std_err"];
	        this.ci95 = source["ci95"];
	        this.games = source["games"];
	        this.jsd = source["jsd"];
	        this.chances = source["chances"];
	    }
	}
	export class Estimate {
	    equity: number;
	    std_err: number;
	    ci95: number;
	    games: number;
	    jsd: number;
	    chances: number[];
	
	    static createFrom(source: any = {}) {
	        return new Estimate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.equity = source["equity"];
	        this.std_err = source["std_err"];
	        this.ci95 = source["ci95"];
	        this.games = source["games"];
	        this.jsd = source["jsd"];
	        this.chances = source["chances"];
	    }
	}
	export class CubeResult {
	    no_double: Estimate;
	    double_take: Estimate;
	    double_pass: Estimate;
	    action: string;
	    jsd_double: number;
	    jsd_take: number;
	
	    static createFrom(source: any = {}) {
	        return new CubeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.no_double = this.convertValues(source["no_double"], Estimate);
	        this.double_take = this.convertValues(source["double_take"], Estimate);
	        this.double_pass = this.convertValues(source["double_pass"], Estimate);
	        this.action = source["action"];
	        this.jsd_double = source["jsd_double"];
	        this.jsd_take = source["jsd_take"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Settings {
	    engine?: string;
	    truncation: number;
	    min_games: number;
	    max_games: number;
	    jsd_limit: number;
	    ply: number;
	    candidates: number;
	    seed: number;
	    workers: number;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engine = source["engine"];
	        this.truncation = source["truncation"];
	        this.min_games = source["min_games"];
	        this.max_games = source["max_games"];
	        this.jsd_limit = source["jsd_limit"];
	        this.ply = source["ply"];
	        this.candidates = source["candidates"];
	        this.seed = source["seed"];
	        this.workers = source["workers"];
	    }
	}
	export class Result {
	    kind: string;
	    engine_version: string;
	    settings: Settings;
	    signature: string;
	    candidates: Candidate[];
	    cube?: CubeResult;
	    games: number;
	    stop: string;
	    cubeful_bias: boolean;
	    exact_bearoff: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.engine_version = source["engine_version"];
	        this.settings = this.convertValues(source["settings"], Settings);
	        this.signature = source["signature"];
	        this.candidates = this.convertValues(source["candidates"], Candidate);
	        this.cube = this.convertValues(source["cube"], CubeResult);
	        this.games = source["games"];
	        this.stop = source["stop"];
	        this.cubeful_bias = source["cubeful_bias"];
	        this.exact_bearoff = source["exact_bearoff"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace rollouts {
	
	export class Summary {
	    total: number;
	    rolledOut: number;
	    refused: number;
	    failed: number;
	    cancelled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Summary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.rolledOut = source["rolledOut"];
	        this.refused = source["refused"];
	        this.failed = source["failed"];
	        this.cancelled = source["cancelled"];
	    }
	}

}

export namespace service {
	
	export class BracketFeed {
	    side: number;
	    section?: string;
	    key: string;
	    loser?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BracketFeed(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.side = source["side"];
	        this.section = source["section"];
	        this.key = source["key"];
	        this.loser = source["loser"];
	    }
	}
	export class BracketMatch {
	    key: string;
	    label: tournoi.Label;
	    round: number;
	    length: number;
	    a?: string;
	    b?: string;
	    aName?: string;
	    bName?: string;
	    matchId?: string;
	    winner?: string;
	    scoreA?: number;
	    scoreB?: number;
	    done: boolean;
	    running: boolean;
	    walkover?: boolean;
	    skipped?: boolean;
	    flagged?: boolean;
	    feeds?: BracketFeed[];
	
	    static createFrom(source: any = {}) {
	        return new BracketMatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.label = this.convertValues(source["label"], tournoi.Label);
	        this.round = source["round"];
	        this.length = source["length"];
	        this.a = source["a"];
	        this.b = source["b"];
	        this.aName = source["aName"];
	        this.bName = source["bName"];
	        this.matchId = source["matchId"];
	        this.winner = source["winner"];
	        this.scoreA = source["scoreA"];
	        this.scoreB = source["scoreB"];
	        this.done = source["done"];
	        this.running = source["running"];
	        this.walkover = source["walkover"];
	        this.skipped = source["skipped"];
	        this.flagged = source["flagged"];
	        this.feeds = this.convertValues(source["feeds"], BracketFeed);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LivesRow {
	    id: string;
	    name: string;
	    lives: number;
	    wins: number;
	    losses: number;
	    byes: number;
	    opponents?: string[];
	    playing: boolean;
	    out: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LivesRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.lives = source["lives"];
	        this.wins = source["wins"];
	        this.losses = source["losses"];
	        this.byes = source["byes"];
	        this.opponents = source["opponents"];
	        this.playing = source["playing"];
	        this.out = source["out"];
	    }
	}
	export class BracketSection {
	    name: string;
	    kind: string;
	    group?: number;
	    block?: number;
	    rounds: number;
	    matches: BracketMatch[];
	    players?: string[];
	    spots?: number;
	
	    static createFrom(source: any = {}) {
	        return new BracketSection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.group = source["group"];
	        this.block = source["block"];
	        this.rounds = source["rounds"];
	        this.matches = this.convertValues(source["matches"], BracketMatch);
	        this.players = source["players"];
	        this.spots = source["spots"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BracketPhase {
	    index: number;
	    kind: string;
	    name?: string;
	    current: boolean;
	    drawn: boolean;
	    sections: BracketSection[];
	    lives?: LivesRow[];
	    config: tournoi.PhaseConfig;
	
	    static createFrom(source: any = {}) {
	        return new BracketPhase(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.current = source["current"];
	        this.drawn = source["drawn"];
	        this.sections = this.convertValues(source["sections"], BracketSection);
	        this.lives = this.convertValues(source["lives"], LivesRow);
	        this.config = this.convertValues(source["config"], tournoi.PhaseConfig);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ClockView {
	    elapsedSeconds: number;
	    playingSeconds: number;
	    day: number;
	    estimatedEnd?: string;
	    estimatedEndEarly?: string;
	    estimatedEndLate?: string;
	    finished: boolean;
	    played: number;
	    running: number;
	    minutesPerPoint: number;
	    plannedPerPoint: number;
	    slowMatches: number;
	    nextBreak?: string;
	    warnings: number;
	
	    static createFrom(source: any = {}) {
	        return new ClockView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.elapsedSeconds = source["elapsedSeconds"];
	        this.playingSeconds = source["playingSeconds"];
	        this.day = source["day"];
	        this.estimatedEnd = source["estimatedEnd"];
	        this.estimatedEndEarly = source["estimatedEndEarly"];
	        this.estimatedEndLate = source["estimatedEndLate"];
	        this.finished = source["finished"];
	        this.played = source["played"];
	        this.running = source["running"];
	        this.minutesPerPoint = source["minutesPerPoint"];
	        this.plannedPerPoint = source["plannedPerPoint"];
	        this.slowMatches = source["slowMatches"];
	        this.nextBreak = source["nextBreak"];
	        this.warnings = source["warnings"];
	    }
	}
	export class ConfigChange {
	    code: string;
	    phase: number;
	    from?: string;
	    to?: string;
	    reason?: string;
	
	    static createFrom(source: any = {}) {
	        return new ConfigChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.phase = source["phase"];
	        this.from = source["from"];
	        this.to = source["to"];
	        this.reason = source["reason"];
	    }
	}
	export class PhaseLock {
	    phase: number;
	    kind: string;
	    locked: boolean;
	    reason?: string;
	
	    static createFrom(source: any = {}) {
	        return new PhaseLock(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.phase = source["phase"];
	        this.kind = source["kind"];
	        this.locked = source["locked"];
	        this.reason = source["reason"];
	    }
	}
	export class ConfigPreview {
	    changes: ConfigChange[];
	    refusals: ConfigChange[];
	    locks: PhaseLock[];
	    opened: number;
	    current: number;
	    started: boolean;
	    alsoFor?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ConfigPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.changes = this.convertValues(source["changes"], ConfigChange);
	        this.refusals = this.convertValues(source["refusals"], ConfigChange);
	        this.locks = this.convertValues(source["locks"], PhaseLock);
	        this.opened = source["opened"];
	        this.current = source["current"];
	        this.started = source["started"];
	        this.alsoFor = source["alsoFor"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DirectionSummary {
	    tournamentId: number;
	    state: string;
	    engineVersion: string;
	    outputDir: string;
	    updatedAt: string;
	    rencontreName?: string;
	
	    static createFrom(source: any = {}) {
	        return new DirectionSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tournamentId = source["tournamentId"];
	        this.state = source["state"];
	        this.engineVersion = source["engineVersion"];
	        this.outputDir = source["outputDir"];
	        this.updatedAt = source["updatedAt"];
	        this.rencontreName = source["rencontreName"];
	    }
	}
	export class DirectionView {
	    tournamentId: number;
	    state: string;
	    engineVersion: string;
	    outputDir: string;
	    config: tournoi.Config;
	    proposals: tournoi.Action[];
	    warnings: tournoi.Warning[];
	    ranking: tournoi.Rank[];
	    players: tournoi.Player[];
	    infos?: tournoi.Info[];
	    running: tournoi.Match[];
	    phase: number;
	    finished: boolean;
	    eventCount: number;
	    rencontreId: number;
	    busyTables: number[];
	    elsewhere?: Record<string, direction.Seat>;
	    pairs?: Record<string, Array<storage.PairMember>>;
	    tableSettings: domain.TableSetting[];
	    rooms: string[];
	
	    static createFrom(source: any = {}) {
	        return new DirectionView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tournamentId = source["tournamentId"];
	        this.state = source["state"];
	        this.engineVersion = source["engineVersion"];
	        this.outputDir = source["outputDir"];
	        this.config = this.convertValues(source["config"], tournoi.Config);
	        this.proposals = this.convertValues(source["proposals"], tournoi.Action);
	        this.warnings = this.convertValues(source["warnings"], tournoi.Warning);
	        this.ranking = this.convertValues(source["ranking"], tournoi.Rank);
	        this.players = this.convertValues(source["players"], tournoi.Player);
	        this.infos = this.convertValues(source["infos"], tournoi.Info);
	        this.running = this.convertValues(source["running"], tournoi.Match);
	        this.phase = source["phase"];
	        this.finished = source["finished"];
	        this.eventCount = source["eventCount"];
	        this.rencontreId = source["rencontreId"];
	        this.busyTables = source["busyTables"];
	        this.elsewhere = this.convertValues(source["elsewhere"], direction.Seat, true);
	        this.pairs = this.convertValues(source["pairs"], Array<storage.PairMember>, true);
	        this.tableSettings = this.convertValues(source["tableSettings"], domain.TableSetting);
	        this.rooms = source["rooms"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DirectoryCSVError {
	    line: number;
	    code: string;
	    text?: string;
	
	    static createFrom(source: any = {}) {
	        return new DirectoryCSVError(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.code = source["code"];
	        this.text = source["text"];
	    }
	}
	export class DirectoryEntry {
	    name: string;
	    club?: string;
	    rating?: number;
	    entries: number;
	    lastTournamentId?: number;
	    lastTournament?: string;
	    lastDate?: string;
	
	    static createFrom(source: any = {}) {
	        return new DirectoryEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.club = source["club"];
	        this.rating = source["rating"];
	        this.entries = source["entries"];
	        this.lastTournamentId = source["lastTournamentId"];
	        this.lastTournament = source["lastTournament"];
	        this.lastDate = source["lastDate"];
	    }
	}
	export class DirectoryCSVWarning {
	    line: number;
	    code: string;
	    firstLine?: number;
	    row: DirectoryEntry;
	
	    static createFrom(source: any = {}) {
	        return new DirectoryCSVWarning(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.code = source["code"];
	        this.firstLine = source["firstLine"];
	        this.row = this.convertValues(source["row"], DirectoryEntry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class DirectoryImport {
	    rows: DirectoryEntry[];
	    errors: DirectoryCSVError[];
	    skipped: DirectoryCSVError[];
	    warnings: DirectoryCSVWarning[];
	
	    static createFrom(source: any = {}) {
	        return new DirectoryImport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rows = this.convertValues(source["rows"], DirectoryEntry);
	        this.errors = this.convertValues(source["errors"], DirectoryCSVError);
	        this.skipped = this.convertValues(source["skipped"], DirectoryCSVError);
	        this.warnings = this.convertValues(source["warnings"], DirectoryCSVWarning);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DirectorySource {
	    tournamentId: number;
	    name: string;
	    date: string;
	    entrants: number;
	
	    static createFrom(source: any = {}) {
	        return new DirectorySource(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tournamentId = source["tournamentId"];
	        this.name = source["name"];
	        this.date = source["date"];
	        this.entrants = source["entrants"];
	    }
	}
	export class EntrySuggestion {
	    name: string;
	    pr: number;
	    matches: number;
	
	    static createFrom(source: any = {}) {
	        return new EntrySuggestion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.pr = source["pr"];
	        this.matches = source["matches"];
	    }
	}
	export class FreeSlot {
	    phase: number;
	    section: string;
	    key: string;
	    label?: tournoi.Label;
	
	    static createFrom(source: any = {}) {
	        return new FreeSlot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.phase = source["phase"];
	        this.section = source["section"];
	        this.key = source["key"];
	        this.label = this.convertValues(source["label"], tournoi.Label);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HallCell {
	    table: number;
	    name?: string;
	    room?: string;
	    assignedTo?: string[];
	    outsideRooms?: boolean;
	    free: boolean;
	    unavailable: boolean;
	    reserved: boolean;
	    matchId?: string;
	    a?: string;
	    b?: string;
	    aName?: string;
	    bName?: string;
	    length?: number;
	    elapsedSeconds?: number;
	    slow?: boolean;
	    noTable?: boolean;
	    shared?: boolean;
	    elsewhere?: string;
	    aElsewhere?: direction.Seat;
	    bElsewhere?: direction.Seat;
	    tournamentId?: number;
	    event?: string;
	    eventIndex: number;
	
	    static createFrom(source: any = {}) {
	        return new HallCell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.table = source["table"];
	        this.name = source["name"];
	        this.room = source["room"];
	        this.assignedTo = source["assignedTo"];
	        this.outsideRooms = source["outsideRooms"];
	        this.free = source["free"];
	        this.unavailable = source["unavailable"];
	        this.reserved = source["reserved"];
	        this.matchId = source["matchId"];
	        this.a = source["a"];
	        this.b = source["b"];
	        this.aName = source["aName"];
	        this.bName = source["bName"];
	        this.length = source["length"];
	        this.elapsedSeconds = source["elapsedSeconds"];
	        this.slow = source["slow"];
	        this.noTable = source["noTable"];
	        this.shared = source["shared"];
	        this.elsewhere = source["elsewhere"];
	        this.aElsewhere = this.convertValues(source["aElsewhere"], direction.Seat);
	        this.bElsewhere = this.convertValues(source["bElsewhere"], direction.Seat);
	        this.tournamentId = source["tournamentId"];
	        this.event = source["event"];
	        this.eventIndex = source["eventIndex"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HallEvent {
	    tournamentId: number;
	    name: string;
	    index: number;
	    names: Record<string, string>;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new HallEvent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tournamentId = source["tournamentId"];
	        this.name = source["name"];
	        this.index = source["index"];
	        this.names = source["names"];
	        this.error = source["error"];
	    }
	}
	export class HallProposal {
	    tournamentId: number;
	    eventIndex: number;
	    action: tournoi.Action;
	
	    static createFrom(source: any = {}) {
	        return new HallProposal(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tournamentId = source["tournamentId"];
	        this.eventIndex = source["eventIndex"];
	        this.action = this.convertValues(source["action"], tournoi.Action);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HallView {
	    rencontreId: number;
	    name: string;
	    events: HallEvent[];
	    cells: HallCell[];
	    rooms: string[];
	    queue: HallProposal[];
	    held: HallProposal[];
	
	    static createFrom(source: any = {}) {
	        return new HallView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rencontreId = source["rencontreId"];
	        this.name = source["name"];
	        this.events = this.convertValues(source["events"], HallEvent);
	        this.cells = this.convertValues(source["cells"], HallCell);
	        this.rooms = source["rooms"];
	        this.queue = this.convertValues(source["queue"], HallProposal);
	        this.held = this.convertValues(source["held"], HallProposal);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HistoryEntry {
	    seq: number;
	    kind: string;
	    time: string;
	    matchId?: string;
	    label?: tournoi.Label;
	    section?: string;
	    a?: string;
	    b?: string;
	    aName?: string;
	    bName?: string;
	    winner?: string;
	    winnerName?: string;
	    scoreA?: number;
	    scoreB?: number;
	    length?: number;
	    table?: number;
	    forfeit?: boolean;
	    player?: string;
	    playerName?: string;
	    text?: string;
	    correctable?: boolean;
	    cancellable?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new HistoryEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.seq = source["seq"];
	        this.kind = source["kind"];
	        this.time = source["time"];
	        this.matchId = source["matchId"];
	        this.label = this.convertValues(source["label"], tournoi.Label);
	        this.section = source["section"];
	        this.a = source["a"];
	        this.b = source["b"];
	        this.aName = source["aName"];
	        this.bName = source["bName"];
	        this.winner = source["winner"];
	        this.winnerName = source["winnerName"];
	        this.scoreA = source["scoreA"];
	        this.scoreB = source["scoreB"];
	        this.length = source["length"];
	        this.table = source["table"];
	        this.forfeit = source["forfeit"];
	        this.player = source["player"];
	        this.playerName = source["playerName"];
	        this.text = source["text"];
	        this.correctable = source["correctable"];
	        this.cancellable = source["cancellable"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LastDecision {
	    kind: string;
	    seq: number;
	    matchId?: string;
	    a?: string;
	    b?: string;
	    aName?: string;
	    bName?: string;
	    winner?: string;
	    winnerName?: string;
	    scoreA?: number;
	    scoreB?: number;
	    length?: number;
	    table?: number;
	    forfeit?: boolean;
	    correctable: boolean;
	    cancellable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LastDecision(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.seq = source["seq"];
	        this.matchId = source["matchId"];
	        this.a = source["a"];
	        this.b = source["b"];
	        this.aName = source["aName"];
	        this.bName = source["bName"];
	        this.winner = source["winner"];
	        this.winnerName = source["winnerName"];
	        this.scoreA = source["scoreA"];
	        this.scoreB = source["scoreB"];
	        this.length = source["length"];
	        this.table = source["table"];
	        this.forfeit = source["forfeit"];
	        this.correctable = source["correctable"];
	        this.cancellable = source["cancellable"];
	    }
	}
	
	export class MatchSlot {
	    tournamentId: number;
	    tournamentName: string;
	    slotId: string;
	    label: tournoi.Label;
	    phase: number;
	    table?: number;
	    opponent?: string;
	
	    static createFrom(source: any = {}) {
	        return new MatchSlot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tournamentId = source["tournamentId"];
	        this.tournamentName = source["tournamentName"];
	        this.slotId = source["slotId"];
	        this.label = this.convertValues(source["label"], tournoi.Label);
	        this.phase = source["phase"];
	        this.table = source["table"];
	        this.opponent = source["opponent"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ParticipantRow {
	    id: string;
	    name: string;
	    club?: string;
	    rating?: number;
	    wins: number;
	    losses: number;
	    lives: number;
	    byes: number;
	    opponents?: string[];
	    state: string;
	    table?: number;
	    absentUntil?: string;
	    absentRound?: number;
	
	    static createFrom(source: any = {}) {
	        return new ParticipantRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.club = source["club"];
	        this.rating = source["rating"];
	        this.wins = source["wins"];
	        this.losses = source["losses"];
	        this.lives = source["lives"];
	        this.byes = source["byes"];
	        this.opponents = source["opponents"];
	        this.state = source["state"];
	        this.table = source["table"];
	        this.absentUntil = source["absentUntil"];
	        this.absentRound = source["absentRound"];
	    }
	}
	
	export class RencontreMember {
	    tournamentId: number;
	    name: string;
	    state: string;
	
	    static createFrom(source: any = {}) {
	        return new RencontreMember(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tournamentId = source["tournamentId"];
	        this.name = source["name"];
	        this.state = source["state"];
	    }
	}
	export class RencontreView {
	    id: number;
	    name: string;
	    startsOn: string;
	    endsOn: string;
	    tables: number;
	    outputDir: string;
	    createdAt: string;
	    updatedAt: string;
	    tournamentIds: number[];
	    tableSettings: domain.TableSetting[];
	    eventRooms: Record<number, Array<string>>;
	    room: direction.Room;
	    members: RencontreMember[];
	
	    static createFrom(source: any = {}) {
	        return new RencontreView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.startsOn = source["startsOn"];
	        this.endsOn = source["endsOn"];
	        this.tables = source["tables"];
	        this.outputDir = source["outputDir"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.tournamentIds = source["tournamentIds"];
	        this.tableSettings = this.convertValues(source["tableSettings"], domain.TableSetting);
	        this.eventRooms = source["eventRooms"];
	        this.room = this.convertValues(source["room"], direction.Room);
	        this.members = this.convertValues(source["members"], RencontreMember);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SearchEntry {
	    kind: string;
	    tournamentId: number;
	    epreuve?: string;
	    name: string;
	    playerId?: string;
	    club?: string;
	    opponent?: string;
	    state?: string;
	    table?: number;
	    matchId?: string;
	
	    static createFrom(source: any = {}) {
	        return new SearchEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.tournamentId = source["tournamentId"];
	        this.epreuve = source["epreuve"];
	        this.name = source["name"];
	        this.playerId = source["playerId"];
	        this.club = source["club"];
	        this.opponent = source["opponent"];
	        this.state = source["state"];
	        this.table = source["table"];
	        this.matchId = source["matchId"];
	    }
	}
	export class SeasonEvent {
	    tournamentId: number;
	    name: string;
	    date: string;
	    entrants: number;
	    finished: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SeasonEvent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tournamentId = source["tournamentId"];
	        this.name = source["name"];
	        this.date = source["date"];
	        this.entrants = source["entrants"];
	        this.finished = source["finished"];
	    }
	}
	export class SeasonQuery {
	    rencontreId?: number;
	    from?: string;
	    to?: string;
	    points?: number[];
	    participation?: number;
	    elo?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SeasonQuery(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rencontreId = source["rencontreId"];
	        this.from = source["from"];
	        this.to = source["to"];
	        this.points = source["points"];
	        this.participation = source["participation"];
	        this.elo = source["elo"];
	    }
	}
	export class SeasonRow {
	    rank: number;
	    name: string;
	    club?: string;
	    total: number;
	    played: number;
	    best: number;
	    wins: number;
	    losses: number;
	    places: number[];
	    points: number[];
	    elo?: number;
	    matches?: number;
	
	    static createFrom(source: any = {}) {
	        return new SeasonRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rank = source["rank"];
	        this.name = source["name"];
	        this.club = source["club"];
	        this.total = source["total"];
	        this.played = source["played"];
	        this.best = source["best"];
	        this.wins = source["wins"];
	        this.losses = source["losses"];
	        this.places = source["places"];
	        this.points = source["points"];
	        this.elo = source["elo"];
	        this.matches = source["matches"];
	    }
	}
	export class SeasonView {
	    events: SeasonEvent[];
	    rows: SeasonRow[];
	    points: number[];
	    participation: number;
	    elo: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SeasonView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.events = this.convertValues(source["events"], SeasonEvent);
	        this.rows = this.convertValues(source["rows"], SeasonRow);
	        this.points = source["points"];
	        this.participation = source["participation"];
	        this.elo = source["elo"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SlotRow {
	    slotId: string;
	    label: tournoi.Label;
	    phase: number;
	    a: string;
	    b: string;
	    aName: string;
	    bName: string;
	    length: number;
	    table?: number;
	    winner?: string;
	    winnerName?: string;
	    scoreA?: number;
	    scoreB?: number;
	    done: boolean;
	    matchId?: number;
	    draftId?: number;
	    disagreement?: string;
	
	    static createFrom(source: any = {}) {
	        return new SlotRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.slotId = source["slotId"];
	        this.label = this.convertValues(source["label"], tournoi.Label);
	        this.phase = source["phase"];
	        this.a = source["a"];
	        this.b = source["b"];
	        this.aName = source["aName"];
	        this.bName = source["bName"];
	        this.length = source["length"];
	        this.table = source["table"];
	        this.winner = source["winner"];
	        this.winnerName = source["winnerName"];
	        this.scoreA = source["scoreA"];
	        this.scoreB = source["scoreB"];
	        this.done = source["done"];
	        this.matchId = source["matchId"];
	        this.draftId = source["draftId"];
	        this.disagreement = source["disagreement"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SlotSuggestion {
	    matchId: number;
	    player1: string;
	    player2: string;
	    length: number;
	    date?: string;
	    suggestSlot?: string;
	    slotLabel?: string;
	
	    static createFrom(source: any = {}) {
	        return new SlotSuggestion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matchId = source["matchId"];
	        this.player1 = source["player1"];
	        this.player2 = source["player2"];
	        this.length = source["length"];
	        this.date = source["date"];
	        this.suggestSlot = source["suggestSlot"];
	        this.slotLabel = source["slotLabel"];
	    }
	}
	export class StandingRow {
	    rank: number;
	    id: string;
	    name: string;
	    club?: string;
	    note: tournoi.Note;
	    wins: number;
	    losses: number;
	    phase: number;
	    prize?: number;
	    shared?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new StandingRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rank = source["rank"];
	        this.id = source["id"];
	        this.name = source["name"];
	        this.club = source["club"];
	        this.note = this.convertValues(source["note"], tournoi.Note);
	        this.wins = source["wins"];
	        this.losses = source["losses"];
	        this.phase = source["phase"];
	        this.prize = source["prize"];
	        this.shared = source["shared"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class StandingsSection {
	    name: string;
	    kind?: string;
	    rows: StandingRow[];
	
	    static createFrom(source: any = {}) {
	        return new StandingsSection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.rows = this.convertValues(source["rows"], StandingRow);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class StandingsView {
	    finished: boolean;
	    pool: number;
	    retained: number;
	    payable: number;
	    entrants: number;
	    sections: StandingsSection[];
	
	    static createFrom(source: any = {}) {
	        return new StandingsView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.finished = source["finished"];
	        this.pool = source["pool"];
	        this.retained = source["retained"];
	        this.payable = source["payable"];
	        this.entrants = source["entrants"];
	        this.sections = this.convertValues(source["sections"], StandingsSection);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TableCell {
	    table: number;
	    name?: string;
	    room?: string;
	    assignedTo?: string[];
	    outsideRooms?: boolean;
	    free: boolean;
	    unavailable: boolean;
	    reserved: boolean;
	    matchId?: string;
	    a?: string;
	    b?: string;
	    aName?: string;
	    bName?: string;
	    length?: number;
	    elapsedSeconds?: number;
	    slow?: boolean;
	    noTable?: boolean;
	    shared?: boolean;
	    elsewhere?: string;
	    aElsewhere?: direction.Seat;
	    bElsewhere?: direction.Seat;
	
	    static createFrom(source: any = {}) {
	        return new TableCell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.table = source["table"];
	        this.name = source["name"];
	        this.room = source["room"];
	        this.assignedTo = source["assignedTo"];
	        this.outsideRooms = source["outsideRooms"];
	        this.free = source["free"];
	        this.unavailable = source["unavailable"];
	        this.reserved = source["reserved"];
	        this.matchId = source["matchId"];
	        this.a = source["a"];
	        this.b = source["b"];
	        this.aName = source["aName"];
	        this.bName = source["bName"];
	        this.length = source["length"];
	        this.elapsedSeconds = source["elapsedSeconds"];
	        this.slow = source["slow"];
	        this.noTable = source["noTable"];
	        this.shared = source["shared"];
	        this.elsewhere = source["elsewhere"];
	        this.aElsewhere = this.convertValues(source["aElsewhere"], direction.Seat);
	        this.bElsewhere = this.convertValues(source["bElsewhere"], direction.Seat);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace sqlite {
	
	export class SchemaDrift {
	    missing_tables: string[];
	    missing_columns: string[];
	    missing_indexes: string[];
	
	    static createFrom(source: any = {}) {
	        return new SchemaDrift(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.missing_tables = source["missing_tables"];
	        this.missing_columns = source["missing_columns"];
	        this.missing_indexes = source["missing_indexes"];
	    }
	}

}

export namespace storage {
	
	export class Alias {
	    alias: string;
	    canonical: string;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Alias(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.alias = source["alias"];
	        this.canonical = source["canonical"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class AliasSuggestion {
	    canonical: string;
	    aliases: string[];
	
	    static createFrom(source: any = {}) {
	        return new AliasSuggestion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.canonical = source["canonical"];
	        this.aliases = source["aliases"];
	    }
	}
	export class CategoryPrecision {
	    Exact: boolean;
	    Precision: number;
	    Doubtful: number;
	    Judged: number;
	
	    static createFrom(source: any = {}) {
	        return new CategoryPrecision(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Exact = source["Exact"];
	        this.Precision = source["Precision"];
	        this.Doubtful = source["Doubtful"];
	        this.Judged = source["Judged"];
	    }
	}
	export class CategoryGroup {
	    Key: string;
	    Axis: string;
	    Structure?: string;
	    PipBand?: string;
	    Phase?: string;
	    Kind?: string;
	    Theme?: string;
	    Decisions: number;
	    Errors: number;
	    PR: number;
	    Contribution: number;
	    CI: number;
	    BasePR?: number;
	    Excess?: number;
	    Precision: CategoryPrecision;
	    Hidden: string[];
	
	    static createFrom(source: any = {}) {
	        return new CategoryGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Key = source["Key"];
	        this.Axis = source["Axis"];
	        this.Structure = source["Structure"];
	        this.PipBand = source["PipBand"];
	        this.Phase = source["Phase"];
	        this.Kind = source["Kind"];
	        this.Theme = source["Theme"];
	        this.Decisions = source["Decisions"];
	        this.Errors = source["Errors"];
	        this.PR = source["PR"];
	        this.Contribution = source["Contribution"];
	        this.CI = source["CI"];
	        this.BasePR = source["BasePR"];
	        this.Excess = source["Excess"];
	        this.Precision = this.convertValues(source["Precision"], CategoryPrecision);
	        this.Hidden = source["Hidden"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CategoryMatch {
	    MatchID: number;
	    Date: string;
	    Decisions: number;
	    SumErrorMP: number;
	    PR: number;
	    RollingPR: number;
	
	    static createFrom(source: any = {}) {
	        return new CategoryMatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.MatchID = source["MatchID"];
	        this.Date = source["Date"];
	        this.Decisions = source["Decisions"];
	        this.SumErrorMP = source["SumErrorMP"];
	        this.PR = source["PR"];
	        this.RollingPR = source["RollingPR"];
	    }
	}
	export class CategoryPlan {
	    GameType: string;
	    Errors: number;
	    Precision: CategoryPrecision;
	
	    static createFrom(source: any = {}) {
	        return new CategoryPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.GameType = source["GameType"];
	        this.Errors = source["Errors"];
	        this.Precision = this.convertValues(source["Precision"], CategoryPrecision);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class CategoryTrend {
	    SlopePerWeek: number;
	    From: string;
	    To: string;
	    Matches: number;
	
	    static createFrom(source: any = {}) {
	        return new CategoryTrend(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.SlopePerWeek = source["SlopePerWeek"];
	        this.From = source["From"];
	        this.To = source["To"];
	        this.Matches = source["Matches"];
	    }
	}
	export class CategoryStats {
	    NumDecisions: number;
	    ThresholdMP: number;
	    MinErrors: number;
	    MinPrecision: number;
	    PR: number;
	    BasePR: number;
	    BaseDecisions: number;
	    Ratio: number;
	    GameType: string;
	    Groups: CategoryGroup[];
	    Plans: CategoryPlan[];
	    Matches: CategoryMatch[];
	    Trend: CategoryTrend;
	    ReferencePending: boolean;
	    ReferenceProgress: number;
	
	    static createFrom(source: any = {}) {
	        return new CategoryStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.NumDecisions = source["NumDecisions"];
	        this.ThresholdMP = source["ThresholdMP"];
	        this.MinErrors = source["MinErrors"];
	        this.MinPrecision = source["MinPrecision"];
	        this.PR = source["PR"];
	        this.BasePR = source["BasePR"];
	        this.BaseDecisions = source["BaseDecisions"];
	        this.Ratio = source["Ratio"];
	        this.GameType = source["GameType"];
	        this.Groups = this.convertValues(source["Groups"], CategoryGroup);
	        this.Plans = this.convertValues(source["Plans"], CategoryPlan);
	        this.Matches = this.convertValues(source["Matches"], CategoryMatch);
	        this.Trend = this.convertValues(source["Trend"], CategoryTrend);
	        this.ReferencePending = source["ReferencePending"];
	        this.ReferenceProgress = source["ReferenceProgress"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class CollectionCopyResult {
	    id: number;
	    copied: number;
	
	    static createFrom(source: any = {}) {
	        return new CollectionCopyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.copied = source["copied"];
	    }
	}
	export class CollectionEvaluation {
	    collectionId: number;
	    living: boolean;
	    filterQuery: string;
	    positionIds: number[];
	    total: number;
	    cap: number;
	    truncated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CollectionEvaluation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.collectionId = source["collectionId"];
	        this.living = source["living"];
	        this.filterQuery = source["filterQuery"];
	        this.positionIds = source["positionIds"];
	        this.total = source["total"];
	        this.cap = source["cap"];
	        this.truncated = source["truncated"];
	    }
	}
	export class CollectionRef {
	    id: number;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new CollectionRef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	    }
	}
	export class Comparison {
	    verdict: string;
	    delta: number;
	    low: number;
	    high: number;
	
	    static createFrom(source: any = {}) {
	        return new Comparison(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.verdict = source["verdict"];
	        this.delta = source["delta"];
	        this.low = source["low"];
	        this.high = source["high"];
	    }
	}
	export class ContrastPosition {
	    position_id: number;
	    error_mp_a: number;
	    error_mp_b: number;
	    times_a: number;
	    times_b: number;
	    well_played: string;
	
	    static createFrom(source: any = {}) {
	        return new ContrastPosition(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.position_id = source["position_id"];
	        this.error_mp_a = source["error_mp_a"];
	        this.error_mp_b = source["error_mp_b"];
	        this.times_a = source["times_a"];
	        this.times_b = source["times_b"];
	        this.well_played = source["well_played"];
	    }
	}
	export class CrawfordRepair {
	    rehashed: number;
	    signaturesUnverified: number;
	
	    static createFrom(source: any = {}) {
	        return new CrawfordRepair(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rehashed = source["rehashed"];
	        this.signaturesUnverified = source["signaturesUnverified"];
	    }
	}
	export class Cursor {
	    xid?: number;
	    seq: number;
	    epoch?: string;
	    carried?: string;
	    family?: string;
	    read_xid?: number;
	    read_seq?: number;
	    end_xid?: number;
	    end_seq?: number;
	
	    static createFrom(source: any = {}) {
	        return new Cursor(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.xid = source["xid"];
	        this.seq = source["seq"];
	        this.epoch = source["epoch"];
	        this.carried = source["carried"];
	        this.family = source["family"];
	        this.read_xid = source["read_xid"];
	        this.read_seq = source["read_seq"];
	        this.end_xid = source["end_xid"];
	        this.end_seq = source["end_seq"];
	    }
	}
	export class DecisionLoss {
	    move_id: number;
	    game_number: number;
	    move_number: number;
	    player: number;
	    decision_type: string;
	    mwc_loss?: number;
	    difficulty?: number;
	    avoidable: boolean;
	    error_mp?: number;
	    error: boolean;
	    luck?: number;
	    rolled: boolean;
	    duration_ms?: number;
	    away: number[];
	
	    static createFrom(source: any = {}) {
	        return new DecisionLoss(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.move_id = source["move_id"];
	        this.game_number = source["game_number"];
	        this.move_number = source["move_number"];
	        this.player = source["player"];
	        this.decision_type = source["decision_type"];
	        this.mwc_loss = source["mwc_loss"];
	        this.difficulty = source["difficulty"];
	        this.avoidable = source["avoidable"];
	        this.error_mp = source["error_mp"];
	        this.error = source["error"];
	        this.luck = source["luck"];
	        this.rolled = source["rolled"];
	        this.duration_ms = source["duration_ms"];
	        this.away = source["away"];
	    }
	}
	export class DeckRef {
	    id: number;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new DeckRef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	    }
	}
	export class DeckSync {
	    deckId: number;
	    source?: CollectionEvaluation;
	
	    static createFrom(source: any = {}) {
	        return new DeckSync(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deckId = source["deckId"];
	        this.source = this.convertValues(source["source"], CollectionEvaluation);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DeclaredBot {
	    player: number;
	    configuration: string;
	    engine: string;
	
	    static createFrom(source: any = {}) {
	        return new DeclaredBot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.player = source["player"];
	        this.configuration = source["configuration"];
	        this.engine = source["engine"];
	    }
	}
	export class DifficultySummary {
	    decisions: number;
	    loss: number;
	    difficulty: number;
	    excess: number;
	    ratio?: number;
	    avoidable: number;
	
	    static createFrom(source: any = {}) {
	        return new DifficultySummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.decisions = source["decisions"];
	        this.loss = source["loss"];
	        this.difficulty = source["difficulty"];
	        this.excess = source["excess"];
	        this.ratio = source["ratio"];
	        this.avoidable = source["avoidable"];
	    }
	}
	export class ScoreBias {
	    Money: boolean;
	    MoverAway: number;
	    OpponentAway: number;
	    Decisions: number;
	    Plus: number;
	    PlusMP: number;
	    Minus: number;
	    MinusMP: number;
	    Bias: number;
	    Low: number;
	    High: number;
	    Verdict: string;
	    Positions: number;
	    PlusPositions: number;
	    MinusPositions: number;
	
	    static createFrom(source: any = {}) {
	        return new ScoreBias(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Money = source["Money"];
	        this.MoverAway = source["MoverAway"];
	        this.OpponentAway = source["OpponentAway"];
	        this.Decisions = source["Decisions"];
	        this.Plus = source["Plus"];
	        this.PlusMP = source["PlusMP"];
	        this.Minus = source["Minus"];
	        this.MinusMP = source["MinusMP"];
	        this.Bias = source["Bias"];
	        this.Low = source["Low"];
	        this.High = source["High"];
	        this.Verdict = source["Verdict"];
	        this.Positions = source["Positions"];
	        this.PlusPositions = source["PlusPositions"];
	        this.MinusPositions = source["MinusPositions"];
	    }
	}
	export class SignedBias {
	    Decisions: number;
	    Plus: number;
	    PlusMP: number;
	    Minus: number;
	    MinusMP: number;
	    Bias: number;
	    Low: number;
	    High: number;
	    Verdict: string;
	    Positions: number;
	    PlusPositions: number;
	    MinusPositions: number;
	
	    static createFrom(source: any = {}) {
	        return new SignedBias(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Decisions = source["Decisions"];
	        this.Plus = source["Plus"];
	        this.PlusMP = source["PlusMP"];
	        this.Minus = source["Minus"];
	        this.MinusMP = source["MinusMP"];
	        this.Bias = source["Bias"];
	        this.Low = source["Low"];
	        this.High = source["High"];
	        this.Verdict = source["Verdict"];
	        this.Positions = source["Positions"];
	        this.PlusPositions = source["PlusPositions"];
	        this.MinusPositions = source["MinusPositions"];
	    }
	}
	export class DirectionalBiases {
	    MinDecisions: number;
	    TakePass: SignedBias;
	    Doubles: SignedBias;
	    DoublesByScore: ScoreBias[];
	    Blots: SignedBias;
	    BlotsUnread: number;
	
	    static createFrom(source: any = {}) {
	        return new DirectionalBiases(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.MinDecisions = source["MinDecisions"];
	        this.TakePass = this.convertValues(source["TakePass"], SignedBias);
	        this.Doubles = this.convertValues(source["Doubles"], SignedBias);
	        this.DoublesByScore = this.convertValues(source["DoublesByScore"], ScoreBias);
	        this.Blots = this.convertValues(source["Blots"], SignedBias);
	        this.BlotsUnread = source["BlotsUnread"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ElsewhereNeighbour {
	    zobrist: number;
	    distance: number;
	    position: domain.Position;
	
	    static createFrom(source: any = {}) {
	        return new ElsewhereNeighbour(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.zobrist = source["zobrist"];
	        this.distance = source["distance"];
	        this.position = this.convertValues(source["position"], domain.Position);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ElsewherePlay {
	    matchId: number;
	    player1: string;
	    player2: string;
	    event: string;
	    matchLength: number;
	    matchDate?: string;
	    moveNumber: number;
	    player: number;
	    moveType: string;
	    played: string;
	    errorMP?: number;
	    verdict: string;
	    dice: number[];
	
	    static createFrom(source: any = {}) {
	        return new ElsewherePlay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matchId = source["matchId"];
	        this.player1 = source["player1"];
	        this.player2 = source["player2"];
	        this.event = source["event"];
	        this.matchLength = source["matchLength"];
	        this.matchDate = source["matchDate"];
	        this.moveNumber = source["moveNumber"];
	        this.player = source["player"];
	        this.moveType = source["moveType"];
	        this.played = source["played"];
	        this.errorMP = source["errorMP"];
	        this.verdict = source["verdict"];
	        this.dice = source["dice"];
	    }
	}
	export class ErrorPace {
	    hasty: number;
	    deliberate: number;
	    unknown: number;
	    hasty_loss: number;
	    deliberate_loss: number;
	
	    static createFrom(source: any = {}) {
	        return new ErrorPace(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hasty = source["hasty"];
	        this.deliberate = source["deliberate"];
	        this.unknown = source["unknown"];
	        this.hasty_loss = source["hasty_loss"];
	        this.deliberate_loss = source["deliberate_loss"];
	    }
	}
	export class HeadToHeadMatch {
	    id: number;
	    date: string;
	    match_length: number;
	    outcome: number;
	    decisions_a: number;
	    decisions_b: number;
	    pr_a: number;
	    pr_b: number;
	
	    static createFrom(source: any = {}) {
	        return new HeadToHeadMatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.date = source["date"];
	        this.match_length = source["match_length"];
	        this.outcome = source["outcome"];
	        this.decisions_a = source["decisions_a"];
	        this.decisions_b = source["decisions_b"];
	        this.pr_a = source["pr_a"];
	        this.pr_b = source["pr_b"];
	    }
	}
	export class HeadToHead {
	    player_a: string;
	    player_b: string;
	    matches: HeadToHeadMatch[];
	    wins_a: number;
	    wins_b: number;
	    decisions_a: number;
	    decisions_b: number;
	    pr_a: number;
	    pr_b: number;
	
	    static createFrom(source: any = {}) {
	        return new HeadToHead(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.player_a = source["player_a"];
	        this.player_b = source["player_b"];
	        this.matches = this.convertValues(source["matches"], HeadToHeadMatch);
	        this.wins_a = source["wins_a"];
	        this.wins_b = source["wins_b"];
	        this.decisions_a = source["decisions_a"];
	        this.decisions_b = source["decisions_b"];
	        this.pr_a = source["pr_a"];
	        this.pr_b = source["pr_b"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class LibrarySettings {
	    errorThresholdMP: number;
	    blunderThresholdMP: number;
	
	    static createFrom(source: any = {}) {
	        return new LibrarySettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.errorThresholdMP = source["errorThresholdMP"];
	        this.blunderThresholdMP = source["blunderThresholdMP"];
	    }
	}
	export class Judge {
	    settings: LibrarySettings;
	    metDigest: string;
	
	    static createFrom(source: any = {}) {
	        return new Judge(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.settings = this.convertValues(source["settings"], LibrarySettings);
	        this.metDigest = source["metDigest"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ListOpts {
	    Limit: number;
	    Offset: number;
	
	    static createFrom(source: any = {}) {
	        return new ListOpts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Limit = source["Limit"];
	        this.Offset = source["Offset"];
	    }
	}
	export class LuckAdjusted {
	    available: boolean;
	    result: number;
	    luck: number;
	    adjusted: number;
	    error_balance: number;
	    rolls_measured: number;
	    rolls: number;
	
	    static createFrom(source: any = {}) {
	        return new LuckAdjusted(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.result = source["result"];
	        this.luck = source["luck"];
	        this.adjusted = source["adjusted"];
	        this.error_balance = source["error_balance"];
	        this.rolls_measured = source["rolls_measured"];
	        this.rolls = source["rolls"];
	    }
	}
	export class MainPlayerPlan {
	    name: string;
	    swap: number[];
	    refused: number[];
	
	    static createFrom(source: any = {}) {
	        return new MainPlayerPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.swap = source["swap"];
	        this.refused = source["refused"];
	    }
	}
	export class MatchListOpts {
	    PlayerName: string;
	    PlayerSpellings: string[];
	    PlayerNameContains: string;
	    Text: string;
	    Unassigned: boolean;
	    TournamentIDs: number[];
	    IDs: number[];
	    DateFrom: string;
	    DateTo: string;
	    MatchLength: number[];
	    Sort: string;
	    Limit: number;
	    Offset: number;
	
	    static createFrom(source: any = {}) {
	        return new MatchListOpts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.PlayerName = source["PlayerName"];
	        this.PlayerSpellings = source["PlayerSpellings"];
	        this.PlayerNameContains = source["PlayerNameContains"];
	        this.Text = source["Text"];
	        this.Unassigned = source["Unassigned"];
	        this.TournamentIDs = source["TournamentIDs"];
	        this.IDs = source["IDs"];
	        this.DateFrom = source["DateFrom"];
	        this.DateTo = source["DateTo"];
	        this.MatchLength = source["MatchLength"];
	        this.Sort = source["Sort"];
	        this.Limit = source["Limit"];
	        this.Offset = source["Offset"];
	    }
	}
	export class ReviewDecision {
	    move_id: number;
	    game_number: number;
	    move_number: number;
	    decision_type: string;
	    mwc_loss: number;
	    difficulty?: number;
	    avoidable: boolean;
	    avoidable_loss: number;
	
	    static createFrom(source: any = {}) {
	        return new ReviewDecision(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.move_id = source["move_id"];
	        this.game_number = source["game_number"];
	        this.move_number = source["move_number"];
	        this.decision_type = source["decision_type"];
	        this.mwc_loss = source["mwc_loss"];
	        this.difficulty = source["difficulty"];
	        this.avoidable = source["avoidable"];
	        this.avoidable_loss = source["avoidable_loss"];
	    }
	}
	export class PlayerReview {
	    pr: number;
	    pr_interval: domain.Interval;
	    decisions: number;
	    mwc7: domain.MWC7;
	    mwc_loss: number;
	    to_review: ReviewDecision[];
	    pace: ErrorPace;
	    luck: LuckAdjusted;
	    difficulty: DifficultySummary;
	
	    static createFrom(source: any = {}) {
	        return new PlayerReview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pr = source["pr"];
	        this.pr_interval = this.convertValues(source["pr_interval"], domain.Interval);
	        this.decisions = source["decisions"];
	        this.mwc7 = this.convertValues(source["mwc7"], domain.MWC7);
	        this.mwc_loss = source["mwc_loss"];
	        this.to_review = this.convertValues(source["to_review"], ReviewDecision);
	        this.pace = this.convertValues(source["pace"], ErrorPace);
	        this.luck = this.convertValues(source["luck"], LuckAdjusted);
	        this.difficulty = this.convertValues(source["difficulty"], DifficultySummary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MatchReview {
	    match_id: number;
	    players: PlayerReview[];
	
	    static createFrom(source: any = {}) {
	        return new MatchReview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.match_id = source["match_id"];
	        this.players = this.convertValues(source["players"], PlayerReview);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PlayerTimeSummary {
	    total_ms: number;
	    checker_count: number;
	    checker_total_ms: number;
	    cube_count: number;
	    cube_total_ms: number;
	    unknown: number;
	    histogram: number[];
	    over_time: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PlayerTimeSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total_ms = source["total_ms"];
	        this.checker_count = source["checker_count"];
	        this.checker_total_ms = source["checker_total_ms"];
	        this.cube_count = source["cube_count"];
	        this.cube_total_ms = source["cube_total_ms"];
	        this.unknown = source["unknown"];
	        this.histogram = source["histogram"];
	        this.over_time = source["over_time"];
	    }
	}
	export class MatchTimeSummary {
	    has_cadence: boolean;
	    players: PlayerTimeSummary[];
	    histogram_bounds_ms: number[];
	
	    static createFrom(source: any = {}) {
	        return new MatchTimeSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.has_cadence = source["has_cadence"];
	        this.players = this.convertValues(source["players"], PlayerTimeSummary);
	        this.histogram_bounds_ms = source["histogram_bounds_ms"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class WinTracePoint {
	    move_id: number;
	    game_number: number;
	    move_number: number;
	    player: number;
	    decision_type: string;
	    analysed: boolean;
	    mwc_before?: number;
	    mwc_after?: number;
	    mwc_loss?: number;
	    error: boolean;
	
	    static createFrom(source: any = {}) {
	        return new WinTracePoint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.move_id = source["move_id"];
	        this.game_number = source["game_number"];
	        this.move_number = source["move_number"];
	        this.player = source["player"];
	        this.decision_type = source["decision_type"];
	        this.analysed = source["analysed"];
	        this.mwc_before = source["mwc_before"];
	        this.mwc_after = source["mwc_after"];
	        this.mwc_loss = source["mwc_loss"];
	        this.error = source["error"];
	    }
	}
	export class MatchWinTrace {
	    money: boolean;
	    decisions: WinTracePoint[];
	
	    static createFrom(source: any = {}) {
	        return new MatchWinTrace(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.money = source["money"];
	        this.decisions = this.convertValues(source["decisions"], WinTracePoint);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MoveGrade {
	    move_id: number;
	    error_mp: number;
	    grade: string;
	
	    static createFrom(source: any = {}) {
	        return new MoveGrade(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.move_id = source["move_id"];
	        this.error_mp = source["error_mp"];
	        this.grade = source["grade"];
	    }
	}
	export class PageOpts {
	    Limit: number;
	    Offset: number;
	    Cursor: string;
	
	    static createFrom(source: any = {}) {
	        return new PageOpts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Limit = source["Limit"];
	        this.Offset = source["Offset"];
	        this.Cursor = source["Cursor"];
	    }
	}
	export class PairMember {
	    name: string;
	    club?: string;
	    rating?: number;
	
	    static createFrom(source: any = {}) {
	        return new PairMember(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.club = source["club"];
	        this.rating = source["rating"];
	    }
	}
	export class PhaseStats {
	    Phase: string;
	    PR: number;
	    PRInterval: domain.Interval;
	    NumDecisions: number;
	    BlunderCount: number;
	
	    static createFrom(source: any = {}) {
	        return new PhaseStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Phase = source["Phase"];
	        this.PR = source["PR"];
	        this.PRInterval = this.convertValues(source["PRInterval"], domain.Interval);
	        this.NumDecisions = source["NumDecisions"];
	        this.BlunderCount = source["BlunderCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PileToggle {
	    onPile: boolean;
	    positionId: number;
	    collectionId: number;
	    brought: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PileToggle(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.onPile = source["onPile"];
	        this.positionId = source["positionId"];
	        this.collectionId = source["collectionId"];
	        this.brought = source["brought"];
	    }
	}
	export class PlayerContrast {
	    player_a: string;
	    player_b: string;
	    threshold_mp: number;
	    common_positions: number;
	    positions: ContrastPosition[];
	    unscored_moves: number;
	
	    static createFrom(source: any = {}) {
	        return new PlayerContrast(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.player_a = source["player_a"];
	        this.player_b = source["player_b"];
	        this.threshold_mp = source["threshold_mp"];
	        this.common_positions = source["common_positions"];
	        this.positions = this.convertValues(source["positions"], ContrastPosition);
	        this.unscored_moves = source["unscored_moves"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class PositionListFields {
	    positionId: number;
	    analysed: boolean;
	    playedErrorMp?: number;
	    date: string;
	    matchDated: boolean;
	    collections: CollectionRef[];
	    decks: DeckRef[];
	
	    static createFrom(source: any = {}) {
	        return new PositionListFields(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.positionId = source["positionId"];
	        this.analysed = source["analysed"];
	        this.playedErrorMp = source["playedErrorMp"];
	        this.date = source["date"];
	        this.matchDated = source["matchDated"];
	        this.collections = this.convertValues(source["collections"], CollectionRef);
	        this.decks = this.convertValues(source["decks"], DeckRef);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RankedPlayer {
	    rank: number;
	    name: string;
	    matches: number;
	    wins: number;
	    losses: number;
	    decisions: number;
	    checker_decisions: number;
	    cube_decisions: number;
	    pr: number;
	    pr_checker: number;
	    pr_cube: number;
	    snowie_er: number;
	    errors: number;
	    blunders: number;
	    luck_mp_sum: number;
	    luck_rolls: number;
	    mwc7: domain.MWC7;
	
	    static createFrom(source: any = {}) {
	        return new RankedPlayer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rank = source["rank"];
	        this.name = source["name"];
	        this.matches = source["matches"];
	        this.wins = source["wins"];
	        this.losses = source["losses"];
	        this.decisions = source["decisions"];
	        this.checker_decisions = source["checker_decisions"];
	        this.cube_decisions = source["cube_decisions"];
	        this.pr = source["pr"];
	        this.pr_checker = source["pr_checker"];
	        this.pr_cube = source["pr_cube"];
	        this.snowie_er = source["snowie_er"];
	        this.errors = source["errors"];
	        this.blunders = source["blunders"];
	        this.luck_mp_sum = source["luck_mp_sum"];
	        this.luck_rolls = source["luck_rolls"];
	        this.mwc7 = this.convertValues(source["mwc7"], domain.MWC7);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RecurringErrorGroup {
	    GameType: string;
	    Kind: string;
	    Theme: string;
	    Count: number;
	    SumErrorMP: number;
	    PRCost: number;
	    PositionIDs: number[];
	
	    static createFrom(source: any = {}) {
	        return new RecurringErrorGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.GameType = source["GameType"];
	        this.Kind = source["Kind"];
	        this.Theme = source["Theme"];
	        this.Count = source["Count"];
	        this.SumErrorMP = source["SumErrorMP"];
	        this.PRCost = source["PRCost"];
	        this.PositionIDs = source["PositionIDs"];
	    }
	}
	export class RecurringErrors {
	    NumDecisions: number;
	    ThresholdMP: number;
	    Groups: RecurringErrorGroup[];
	    Unthemed: RecurringErrorGroup[];
	
	    static createFrom(source: any = {}) {
	        return new RecurringErrors(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.NumDecisions = source["NumDecisions"];
	        this.ThresholdMP = source["ThresholdMP"];
	        this.Groups = this.convertValues(source["Groups"], RecurringErrorGroup);
	        this.Unthemed = this.convertValues(source["Unthemed"], RecurringErrorGroup);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ReferenceSuggestion {
	    PositionID: number;
	    MatchID: number;
	    Label: string;
	    GameType: string;
	    Kind: string;
	    Theme: string;
	    AwayOnRoll: number;
	    AwayOpponent: number;
	    Gain: number;
	    Covered: number;
	    Errors: number;
	    Matches: number;
	    Excess: number;
	    FamilyErrors: number;
	    GapMP: number;
	    Close: boolean;
	    Unstable: boolean;
	    RolledOut: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ReferenceSuggestion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.PositionID = source["PositionID"];
	        this.MatchID = source["MatchID"];
	        this.Label = source["Label"];
	        this.GameType = source["GameType"];
	        this.Kind = source["Kind"];
	        this.Theme = source["Theme"];
	        this.AwayOnRoll = source["AwayOnRoll"];
	        this.AwayOpponent = source["AwayOpponent"];
	        this.Gain = source["Gain"];
	        this.Covered = source["Covered"];
	        this.Errors = source["Errors"];
	        this.Matches = source["Matches"];
	        this.Excess = source["Excess"];
	        this.FamilyErrors = source["FamilyErrors"];
	        this.GapMP = source["GapMP"];
	        this.Close = source["Close"];
	        this.Unstable = source["Unstable"];
	        this.RolledOut = source["RolledOut"];
	    }
	}
	export class ReferenceSuggestions {
	    NumDecisions: number;
	    ThresholdMP: number;
	    Radius: number;
	    Size: number;
	    Candidates: number;
	    Handled: number;
	    References: ReferenceSuggestion[];
	
	    static createFrom(source: any = {}) {
	        return new ReferenceSuggestions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.NumDecisions = source["NumDecisions"];
	        this.ThresholdMP = source["ThresholdMP"];
	        this.Radius = source["Radius"];
	        this.Size = source["Size"];
	        this.Candidates = source["Candidates"];
	        this.Handled = source["Handled"];
	        this.References = this.convertValues(source["References"], ReferenceSuggestion);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ReviewCell {
	    key: string;
	    decisions: number;
	    pr: number;
	    pr_interval: domain.Interval;
	    usual_decisions: number;
	    usual_pr: number;
	    usual_interval: domain.Interval;
	    versus: Comparison;
	
	    static createFrom(source: any = {}) {
	        return new ReviewCell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.decisions = source["decisions"];
	        this.pr = source["pr"];
	        this.pr_interval = this.convertValues(source["pr_interval"], domain.Interval);
	        this.usual_decisions = source["usual_decisions"];
	        this.usual_pr = source["usual_pr"];
	        this.usual_interval = this.convertValues(source["usual_interval"], domain.Interval);
	        this.versus = this.convertValues(source["versus"], Comparison);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class RoundReview {
	    round: number;
	    match_id: number;
	    opponent: string;
	    date: string;
	    length: number;
	    decisions: number;
	    pr: number;
	    pr_interval: domain.Interval;
	    mwc7: domain.MWC7;
	    versus: Comparison;
	
	    static createFrom(source: any = {}) {
	        return new RoundReview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.round = source["round"];
	        this.match_id = source["match_id"];
	        this.opponent = source["opponent"];
	        this.date = source["date"];
	        this.length = source["length"];
	        this.decisions = source["decisions"];
	        this.pr = source["pr"];
	        this.pr_interval = this.convertValues(source["pr_interval"], domain.Interval);
	        this.mwc7 = this.convertValues(source["mwc7"], domain.MWC7);
	        this.versus = this.convertValues(source["versus"], Comparison);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ScoreCellStats {
	    Money: boolean;
	    MoverAway: number;
	    OpponentAway: number;
	    PR: number;
	    PRInterval: domain.Interval;
	    NumDecisions: number;
	    BlunderCount: number;
	
	    static createFrom(source: any = {}) {
	        return new ScoreCellStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Money = source["Money"];
	        this.MoverAway = source["MoverAway"];
	        this.OpponentAway = source["OpponentAway"];
	        this.PR = source["PR"];
	        this.PRInterval = this.convertValues(source["PRInterval"], domain.Interval);
	        this.NumDecisions = source["NumDecisions"];
	        this.BlunderCount = source["BlunderCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SimilarPosition {
	    position: domain.Position;
	    distance: number;
	
	    static createFrom(source: any = {}) {
	        return new SimilarPosition(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.position = this.convertValues(source["position"], domain.Position);
	        this.distance = source["distance"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class StatsTotals {
	    NumPositions: number;
	    NumMatches: number;
	    NumTournaments: number;
	    NumDecisions: number;
	
	    static createFrom(source: any = {}) {
	        return new StatsTotals(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.NumPositions = source["NumPositions"];
	        this.NumMatches = source["NumMatches"];
	        this.NumTournaments = source["NumTournaments"];
	        this.NumDecisions = source["NumDecisions"];
	    }
	}
	export class StatsSummary {
	    Totals: StatsTotals;
	    PRGlobal: number;
	    PRInterval: domain.Interval;
	    PRChecker: number;
	    PRCube: number;
	    MWCAvailable: boolean;
	    MWCGlobal: number;
	    MWCChecker: number;
	    MWCCube: number;
	    MWC7: domain.MWC7;
	    MWC7Checker: domain.MWC7;
	    MWC7Cube: domain.MWC7;
	    PerPhase: PhaseStats[];
	    PerScore: ScoreCellStats[];
	
	    static createFrom(source: any = {}) {
	        return new StatsSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Totals = this.convertValues(source["Totals"], StatsTotals);
	        this.PRGlobal = source["PRGlobal"];
	        this.PRInterval = this.convertValues(source["PRInterval"], domain.Interval);
	        this.PRChecker = source["PRChecker"];
	        this.PRCube = source["PRCube"];
	        this.MWCAvailable = source["MWCAvailable"];
	        this.MWCGlobal = source["MWCGlobal"];
	        this.MWCChecker = source["MWCChecker"];
	        this.MWCCube = source["MWCCube"];
	        this.MWC7 = this.convertValues(source["MWC7"], domain.MWC7);
	        this.MWC7Checker = this.convertValues(source["MWC7Checker"], domain.MWC7);
	        this.MWC7Cube = this.convertValues(source["MWC7Cube"], domain.MWC7);
	        this.PerPhase = this.convertValues(source["PerPhase"], PhaseStats);
	        this.PerScore = this.convertValues(source["PerScore"], ScoreCellStats);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class StudyEffectWindow {
	    Decisions: number;
	    Errors: number;
	    Loss: number;
	    Rate: number;
	    Positions: number;
	
	    static createFrom(source: any = {}) {
	        return new StudyEffectWindow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Decisions = source["Decisions"];
	        this.Errors = source["Errors"];
	        this.Loss = source["Loss"];
	        this.Rate = source["Rate"];
	        this.Positions = source["Positions"];
	    }
	}
	export class StudyEffectFamily {
	    GameType: string;
	    Kind: string;
	    Theme: string;
	    StudiedOn: string;
	    Studied: number;
	    Before: StudyEffectWindow;
	    After: StudyEffectWindow;
	    Gain: number;
	    Low: number;
	    High: number;
	    Verdict: string;
	
	    static createFrom(source: any = {}) {
	        return new StudyEffectFamily(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.GameType = source["GameType"];
	        this.Kind = source["Kind"];
	        this.Theme = source["Theme"];
	        this.StudiedOn = source["StudiedOn"];
	        this.Studied = source["Studied"];
	        this.Before = this.convertValues(source["Before"], StudyEffectWindow);
	        this.After = this.convertValues(source["After"], StudyEffectWindow);
	        this.Gain = source["Gain"];
	        this.Low = source["Low"];
	        this.High = source["High"];
	        this.Verdict = source["Verdict"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class StudyEffect {
	    MinDecisions: number;
	    Families: StudyEffectFamily[];
	    Unstudied: number;
	
	    static createFrom(source: any = {}) {
	        return new StudyEffect(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.MinDecisions = source["MinDecisions"];
	        this.Families = this.convertValues(source["Families"], StudyEffectFamily);
	        this.Unstudied = source["Unstudied"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class StudyPlanPosition {
	    PositionID: number;
	    MatchID: number;
	    Label: string;
	    ErrorMP: number;
	    Excess: number;
	
	    static createFrom(source: any = {}) {
	        return new StudyPlanPosition(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.PositionID = source["PositionID"];
	        this.MatchID = source["MatchID"];
	        this.Label = source["Label"];
	        this.ErrorMP = source["ErrorMP"];
	        this.Excess = source["Excess"];
	    }
	}
	export class StudyPlanFamily {
	    GameType: string;
	    Kind: string;
	    Theme: string;
	    Errors: number;
	    Avoidable: number;
	    MeanLoss: number;
	    MeanDifficulty: number;
	    Recoverable: number;
	    Low: number;
	    High: number;
	    Positions: StudyPlanPosition[];
	
	    static createFrom(source: any = {}) {
	        return new StudyPlanFamily(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.GameType = source["GameType"];
	        this.Kind = source["Kind"];
	        this.Theme = source["Theme"];
	        this.Errors = source["Errors"];
	        this.Avoidable = source["Avoidable"];
	        this.MeanLoss = source["MeanLoss"];
	        this.MeanDifficulty = source["MeanDifficulty"];
	        this.Recoverable = source["Recoverable"];
	        this.Low = source["Low"];
	        this.High = source["High"];
	        this.Positions = this.convertValues(source["Positions"], StudyPlanPosition);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class StudyPlan {
	    NumDecisions: number;
	    ThresholdMP: number;
	    MinErrors: number;
	    Families: StudyPlanFamily[];
	    Tentative: StudyPlanFamily[];
	    Unthemed: number;
	    Unpriced: number;
	    UnthemedPositions: number[];
	    UnpricedPositions: number[];
	
	    static createFrom(source: any = {}) {
	        return new StudyPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.NumDecisions = source["NumDecisions"];
	        this.ThresholdMP = source["ThresholdMP"];
	        this.MinErrors = source["MinErrors"];
	        this.Families = this.convertValues(source["Families"], StudyPlanFamily);
	        this.Tentative = this.convertValues(source["Tentative"], StudyPlanFamily);
	        this.Unthemed = source["Unthemed"];
	        this.Unpriced = source["Unpriced"];
	        this.UnthemedPositions = source["UnthemedPositions"];
	        this.UnpricedPositions = source["UnpricedPositions"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class TimeErrorRow {
	    player: string;
	    bucket: number;
	    decisions: number;
	    scored: number;
	    mean_error_mp: number;
	    blunders: number;
	    positions: number;
	
	    static createFrom(source: any = {}) {
	        return new TimeErrorRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.player = source["player"];
	        this.bucket = source["bucket"];
	        this.decisions = source["decisions"];
	        this.scored = source["scored"];
	        this.mean_error_mp = source["mean_error_mp"];
	        this.blunders = source["blunders"];
	        this.positions = source["positions"];
	    }
	}
	export class UsualLevel {
	    available: boolean;
	    from: string;
	    to: string;
	    matches: number;
	    decisions: number;
	    pr: number;
	    pr_interval: domain.Interval;
	    mwc7: domain.MWC7;
	
	    static createFrom(source: any = {}) {
	        return new UsualLevel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.from = source["from"];
	        this.to = source["to"];
	        this.matches = source["matches"];
	        this.decisions = source["decisions"];
	        this.pr = source["pr"];
	        this.pr_interval = this.convertValues(source["pr_interval"], domain.Interval);
	        this.mwc7 = this.convertValues(source["mwc7"], domain.MWC7);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TournamentReview {
	    tournament_id: number;
	    name: string;
	    date: string;
	    player: string;
	    matches: number;
	    decisions: number;
	    pr: number;
	    pr_interval: domain.Interval;
	    mwc7: domain.MWC7;
	    usual: UsualLevel;
	    pr_versus: Comparison;
	    mwc7_versus: Comparison;
	    rounds: RoundReview[];
	    by_rank: ReviewCell[];
	    by_pressure: ReviewCell[];
	    by_clock: ReviewCell[];
	    families: StudyPlanFamily[];
	    tentative: number;
	
	    static createFrom(source: any = {}) {
	        return new TournamentReview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tournament_id = source["tournament_id"];
	        this.name = source["name"];
	        this.date = source["date"];
	        this.player = source["player"];
	        this.matches = source["matches"];
	        this.decisions = source["decisions"];
	        this.pr = source["pr"];
	        this.pr_interval = this.convertValues(source["pr_interval"], domain.Interval);
	        this.mwc7 = this.convertValues(source["mwc7"], domain.MWC7);
	        this.usual = this.convertValues(source["usual"], UsualLevel);
	        this.pr_versus = this.convertValues(source["pr_versus"], Comparison);
	        this.mwc7_versus = this.convertValues(source["mwc7_versus"], Comparison);
	        this.rounds = this.convertValues(source["rounds"], RoundReview);
	        this.by_rank = this.convertValues(source["by_rank"], ReviewCell);
	        this.by_pressure = this.convertValues(source["by_pressure"], ReviewCell);
	        this.by_clock = this.convertValues(source["by_clock"], ReviewCell);
	        this.families = this.convertValues(source["families"], StudyPlanFamily);
	        this.tentative = source["tentative"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TrainingItem {
	    numberType: string;
	    wrong: boolean;
	    hasDeviation: boolean;
	    deviation: number;
	    positionId?: number;
	    answer?: string;
	    errorMp?: number;
	
	    static createFrom(source: any = {}) {
	        return new TrainingItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.numberType = source["numberType"];
	        this.wrong = source["wrong"];
	        this.hasDeviation = source["hasDeviation"];
	        this.deviation = source["deviation"];
	        this.positionId = source["positionId"];
	        this.answer = source["answer"];
	        this.errorMp = source["errorMp"];
	    }
	}
	export class TrainingMissedFilter {
	    exercise: string;
	    sessionId: number;
	    limit: number;
	
	    static createFrom(source: any = {}) {
	        return new TrainingMissedFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.exercise = source["exercise"];
	        this.sessionId = source["sessionId"];
	        this.limit = source["limit"];
	    }
	}
	export class TrainingNumberStat {
	    numberType: string;
	    asked: number;
	    faults: number;
	    deviations: number;
	    meanDeviation: number;
	
	    static createFrom(source: any = {}) {
	        return new TrainingNumberStat(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.numberType = source["numberType"];
	        this.asked = source["asked"];
	        this.faults = source["faults"];
	        this.deviations = source["deviations"];
	        this.meanDeviation = source["meanDeviation"];
	    }
	}
	export class TrainingPeriod {
	    Start: string;
	    QuizSessions: number;
	    QuizDecisions: number;
	    QuizPR: number;
	    MatchDecisions: number;
	    MatchPR: number;
	    AnkiReviews: number;
	    AnkiPassed: number;
	    AnkiRetention: number;
	
	    static createFrom(source: any = {}) {
	        return new TrainingPeriod(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Start = source["Start"];
	        this.QuizSessions = source["QuizSessions"];
	        this.QuizDecisions = source["QuizDecisions"];
	        this.QuizPR = source["QuizPR"];
	        this.MatchDecisions = source["MatchDecisions"];
	        this.MatchPR = source["MatchPR"];
	        this.AnkiReviews = source["AnkiReviews"];
	        this.AnkiPassed = source["AnkiPassed"];
	        this.AnkiRetention = source["AnkiRetention"];
	    }
	}
	export class TrainingQuizSession {
	    ID: number;
	    CreatedAt: string;
	    Decisions: number;
	    PR: number;
	
	    static createFrom(source: any = {}) {
	        return new TrainingQuizSession(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.CreatedAt = source["CreatedAt"];
	        this.Decisions = source["Decisions"];
	        this.PR = source["PR"];
	    }
	}
	export class TrainingSession {
	    id: number;
	    exercise: string;
	    seedSource: string;
	    createdAt: string;
	    numbersAsked: number;
	    faults: number;
	    deviations: number;
	    meanDeviation: number;
	    medianMs: number;
	    pr: number;
	    items?: TrainingItem[];
	
	    static createFrom(source: any = {}) {
	        return new TrainingSession(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.exercise = source["exercise"];
	        this.seedSource = source["seedSource"];
	        this.createdAt = source["createdAt"];
	        this.numbersAsked = source["numbersAsked"];
	        this.faults = source["faults"];
	        this.deviations = source["deviations"];
	        this.meanDeviation = source["meanDeviation"];
	        this.medianMs = source["medianMs"];
	        this.pr = source["pr"];
	        this.items = this.convertValues(source["items"], TrainingItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TrainingThemePoint {
	    Start: string;
	    Decisions: number;
	    PR: number;
	
	    static createFrom(source: any = {}) {
	        return new TrainingThemePoint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Start = source["Start"];
	        this.Decisions = source["Decisions"];
	        this.PR = source["PR"];
	    }
	}
	export class TrainingTheme {
	    Theme: string;
	    Decisions: number;
	    PR: number;
	    Periods: TrainingThemePoint[];
	
	    static createFrom(source: any = {}) {
	        return new TrainingTheme(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Theme = source["Theme"];
	        this.Decisions = source["Decisions"];
	        this.PR = source["PR"];
	        this.Periods = this.convertValues(source["Periods"], TrainingThemePoint);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TrainingStats {
	    Window: string;
	    Sessions: TrainingQuizSession[];
	    Periods: TrainingPeriod[];
	    Themes: TrainingTheme[];
	
	    static createFrom(source: any = {}) {
	        return new TrainingStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Window = source["Window"];
	        this.Sessions = this.convertValues(source["Sessions"], TrainingQuizSession);
	        this.Periods = this.convertValues(source["Periods"], TrainingPeriod);
	        this.Themes = this.convertValues(source["Themes"], TrainingTheme);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	
	export class WindowPhaseStats {
	    phase: string;
	    num_matches: number;
	    num_decisions: number;
	    pr: number;
	
	    static createFrom(source: any = {}) {
	        return new WindowPhaseStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.phase = source["phase"];
	        this.num_matches = source["num_matches"];
	        this.num_decisions = source["num_decisions"];
	        this.pr = source["pr"];
	    }
	}
	export class WindowStats {
	    from: string;
	    to: string;
	    num_matches: number;
	    num_decisions: number;
	    pr: number;
	    per_phase?: WindowPhaseStats[];
	
	    static createFrom(source: any = {}) {
	        return new WindowStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.from = source["from"];
	        this.to = source["to"];
	        this.num_matches = source["num_matches"];
	        this.num_decisions = source["num_decisions"];
	        this.pr = source["pr"];
	        this.per_phase = this.convertValues(source["per_phase"], WindowPhaseStats);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class XGSideCase {
	    positionId: number;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new XGSideCase(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.positionId = source["positionId"];
	        this.reason = source["reason"];
	    }
	}
	export class XGCheckerSidesReport {
	    applied: boolean;
	    candidates: XGSideCase[];
	    ambiguous: XGSideCase[];
	    fromMatch: XGSideCase[];
	    healthy: number;
	    swapped: number;
	
	    static createFrom(source: any = {}) {
	        return new XGCheckerSidesReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.applied = source["applied"];
	        this.candidates = this.convertValues(source["candidates"], XGSideCase);
	        this.ambiguous = this.convertValues(source["ambiguous"], XGSideCase);
	        this.fromMatch = this.convertValues(source["fromMatch"], XGSideCase);
	        this.healthy = source["healthy"];
	        this.swapped = source["swapped"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class XGCubeSidesReport {
	    applied: boolean;
	    candidates: XGSideCase[];
	    ambiguous: XGSideCase[];
	    fromMatch: XGSideCase[];
	    healthy: number;
	    swapped: number;
	
	    static createFrom(source: any = {}) {
	        return new XGCubeSidesReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.applied = source["applied"];
	        this.candidates = this.convertValues(source["candidates"], XGSideCase);
	        this.ambiguous = this.convertValues(source["ambiguous"], XGSideCase);
	        this.fromMatch = this.convertValues(source["fromMatch"], XGSideCase);
	        this.healthy = source["healthy"];
	        this.swapped = source["swapped"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace syncremote {
	
	export class AllowanceFigures {
	    axis: string;
	    allowed: number;
	    held: number;
	    new: number;
	
	    static createFrom(source: any = {}) {
	        return new AllowanceFigures(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.axis = source["axis"];
	        this.allowed = source["allowed"];
	        this.held = source["held"];
	        this.new = source["new"];
	    }
	}
	export class Skip {
	    direction: string;
	    family: string;
	    uuid: string;
	    size?: number;
	    reason: string;
	    from: storage.Cursor;
	    to: storage.Cursor;
	
	    static createFrom(source: any = {}) {
	        return new Skip(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.direction = source["direction"];
	        this.family = source["family"];
	        this.uuid = source["uuid"];
	        this.size = source["size"];
	        this.reason = source["reason"];
	        this.from = this.convertValues(source["from"], storage.Cursor);
	        this.to = this.convertValues(source["to"], storage.Cursor);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Totals {
	    records: number;
	    added: number;
	    modified: number;
	    removed: number;
	    older: number;
	    conflicts: number;
	    missing: number;
	    unsupported: number;
	    unsynchronizable: number;
	
	    static createFrom(source: any = {}) {
	        return new Totals(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.records = source["records"];
	        this.added = source["added"];
	        this.modified = source["modified"];
	        this.removed = source["removed"];
	        this.older = source["older"];
	        this.conflicts = source["conflicts"];
	        this.missing = source["missing"];
	        this.unsupported = source["unsupported"];
	        this.unsynchronizable = source["unsynchronizable"];
	    }
	}
	export class Result {
	    sent: Totals;
	    received: Totals;
	    skipped?: Skip[];
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sent = this.convertValues(source["sent"], Totals);
	        this.received = this.convertValues(source["received"], Totals);
	        this.skipped = this.convertValues(source["skipped"], Skip);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

export namespace tournoi {
	
	export class Draw {
	    slots?: string[];
	    groups?: string[][];
	    lives?: Record<string, number>;
	
	    static createFrom(source: any = {}) {
	        return new Draw(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.slots = source["slots"];
	        this.groups = source["groups"];
	        this.lives = source["lives"];
	    }
	}
	export class Label {
	    kind?: string;
	    n?: number;
	    losses?: number;
	    match?: number;
	    section?: string;
	    text?: string;
	    players?: number;
	    spots?: number;
	    sub?: Label;
	
	    static createFrom(source: any = {}) {
	        return new Label(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.n = source["n"];
	        this.losses = source["losses"];
	        this.match = source["match"];
	        this.section = source["section"];
	        this.text = source["text"];
	        this.players = source["players"];
	        this.spots = source["spots"];
	        this.sub = this.convertValues(source["sub"], Label);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Action {
	    kind: string;
	    phase: number;
	    section?: string;
	    label?: Label;
	    round?: number;
	    key?: string;
	    match?: string;
	    a?: string;
	    b?: string;
	    length?: number;
	    table?: number;
	    draw?: Draw;
	    reason?: string;
	    // Go type: time
	    until?: any;
	    warn?: string;
	
	    static createFrom(source: any = {}) {
	        return new Action(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.phase = source["phase"];
	        this.section = source["section"];
	        this.label = this.convertValues(source["label"], Label);
	        this.round = source["round"];
	        this.key = source["key"];
	        this.match = source["match"];
	        this.a = source["a"];
	        this.b = source["b"];
	        this.length = source["length"];
	        this.table = source["table"];
	        this.draw = this.convertValues(source["draw"], Draw);
	        this.reason = source["reason"];
	        this.until = this.convertValues(source["until"], null);
	        this.warn = source["warn"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TimeRange {
	    // Go type: time
	    start: any;
	    // Go type: time
	    end: any;
	
	    static createFrom(source: any = {}) {
	        return new TimeRange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.start = this.convertValues(source["start"], null);
	        this.end = this.convertValues(source["end"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PrizeScale {
	    percents?: number[];
	    amounts?: number[];
	
	    static createFrom(source: any = {}) {
	        return new PrizeScale(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.percents = source["percents"];
	        this.amounts = source["amounts"];
	    }
	}
	export class Retention {
	    amount?: number;
	    percent?: number;
	
	    static createFrom(source: any = {}) {
	        return new Retention(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.amount = source["amount"];
	        this.percent = source["percent"];
	    }
	}
	export class PrizePool {
	    entry_fee?: number;
	    retention?: Retention;
	    sections?: Record<string, PrizeScale>;
	
	    static createFrom(source: any = {}) {
	        return new PrizePool(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entry_fee = source["entry_fee"];
	        this.retention = this.convertValues(source["retention"], Retention);
	        this.sections = this.convertValues(source["sections"], PrizeScale, true);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TableRule {
	    table: number;
	    section?: string;
	    phase?: number;
	    all_phases?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TableRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.table = source["table"];
	        this.section = source["section"];
	        this.phase = source["phase"];
	        this.all_phases = source["all_phases"];
	    }
	}
	export class Tables {
	    count?: number;
	    unavailable?: number[];
	    reserved?: TableRule[];
	
	    static createFrom(source: any = {}) {
	        return new Tables(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.count = source["count"];
	        this.unavailable = source["unavailable"];
	        this.reserved = this.convertValues(source["reserved"], TableRule);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ConsolationSource {
	    phase: number;
	    round: number;
	
	    static createFrom(source: any = {}) {
	        return new ConsolationSource(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.phase = source["phase"];
	        this.round = source["round"];
	    }
	}
	export class PhaseConfig {
	    kind: string;
	    name?: string;
	    lives?: number;
	    rounds?: number;
	    length: number;
	    final_length?: number;
	    lengths?: number[];
	    length_late?: number;
	    late_threshold?: number;
	    batch_minutes?: number;
	    mode?: string;
	    pairing?: string;
	    monrad_widen?: boolean;
	    avoid_clubs?: boolean;
	    avoid_countries?: boolean;
	    avoid_rounds?: number;
	    avoid_except?: string[];
	    avoid_teams?: boolean;
	    allow_rematch?: boolean;
	    target?: number;
	    consolation?: boolean;
	    last_chance?: boolean;
	    reconciliation?: boolean;
	    recharge?: boolean;
	    group_size?: number;
	    groups?: number;
	    qualifiers?: number;
	    final_barrage?: boolean;
	    entry?: string;
	    seeding?: string;
	    tiebreak?: string[];
	    accelerated?: boolean;
	    consolation_of?: ConsolationSource;
	
	    static createFrom(source: any = {}) {
	        return new PhaseConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.lives = source["lives"];
	        this.rounds = source["rounds"];
	        this.length = source["length"];
	        this.final_length = source["final_length"];
	        this.lengths = source["lengths"];
	        this.length_late = source["length_late"];
	        this.late_threshold = source["late_threshold"];
	        this.batch_minutes = source["batch_minutes"];
	        this.mode = source["mode"];
	        this.pairing = source["pairing"];
	        this.monrad_widen = source["monrad_widen"];
	        this.avoid_clubs = source["avoid_clubs"];
	        this.avoid_countries = source["avoid_countries"];
	        this.avoid_rounds = source["avoid_rounds"];
	        this.avoid_except = source["avoid_except"];
	        this.avoid_teams = source["avoid_teams"];
	        this.allow_rematch = source["allow_rematch"];
	        this.target = source["target"];
	        this.consolation = source["consolation"];
	        this.last_chance = source["last_chance"];
	        this.reconciliation = source["reconciliation"];
	        this.recharge = source["recharge"];
	        this.group_size = source["group_size"];
	        this.groups = source["groups"];
	        this.qualifiers = source["qualifiers"];
	        this.final_barrage = source["final_barrage"];
	        this.entry = source["entry"];
	        this.seeding = source["seeding"];
	        this.tiebreak = source["tiebreak"];
	        this.accelerated = source["accelerated"];
	        this.consolation_of = this.convertValues(source["consolation_of"], ConsolationSource);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Config {
	    name: string;
	    phases: PhaseConfig[];
	    min_per_point?: number;
	    tables?: Tables;
	    prizes?: PrizePool;
	    breaks?: TimeRange[];
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.phases = this.convertValues(source["phases"], PhaseConfig);
	        this.min_per_point = source["min_per_point"];
	        this.tables = this.convertValues(source["tables"], Tables);
	        this.prizes = this.convertValues(source["prizes"], PrizePool);
	        this.breaks = this.convertValues(source["breaks"], TimeRange);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class Info {
	    code: string;
	    player?: string;
	    phase?: number;
	    section?: string;
	    label?: Label;
	
	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.player = source["player"];
	        this.phase = source["phase"];
	        this.section = source["section"];
	        this.label = this.convertValues(source["label"], Label);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Match {
	    id: string;
	    phase: number;
	    section?: string;
	    label?: Label;
	    key?: string;
	    round?: number;
	    a: string;
	    b: string;
	    length: number;
	    table?: number;
	    status: string;
	    // Go type: time
	    start: any;
	    // Go type: time
	    end?: any;
	    winner?: string;
	    score_a?: number;
	    score_b?: number;
	    forfeit?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Match(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.phase = source["phase"];
	        this.section = source["section"];
	        this.label = this.convertValues(source["label"], Label);
	        this.key = source["key"];
	        this.round = source["round"];
	        this.a = source["a"];
	        this.b = source["b"];
	        this.length = source["length"];
	        this.table = source["table"];
	        this.status = source["status"];
	        this.start = this.convertValues(source["start"], null);
	        this.end = this.convertValues(source["end"], null);
	        this.winner = source["winner"];
	        this.score_a = source["score_a"];
	        this.score_b = source["score_b"];
	        this.forfeit = source["forfeit"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Note {
	    kind?: string;
	    wins?: number;
	    losses?: number;
	    byes?: number;
	    half_byes?: number;
	    point_diff?: number;
	    points_scored?: number;
	    buchholz?: number;
	    lives?: number;
	    section?: string;
	    qualified?: boolean;
	    sub?: Label;
	
	    static createFrom(source: any = {}) {
	        return new Note(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.wins = source["wins"];
	        this.losses = source["losses"];
	        this.byes = source["byes"];
	        this.half_byes = source["half_byes"];
	        this.point_diff = source["point_diff"];
	        this.points_scored = source["points_scored"];
	        this.buchholz = source["buchholz"];
	        this.lives = source["lives"];
	        this.section = source["section"];
	        this.qualified = source["qualified"];
	        this.sub = this.convertValues(source["sub"], Label);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Player {
	    id: string;
	    name: string;
	    club?: string;
	    country?: string;
	    rating?: number;
	    seed?: number;
	    team?: string;
	
	    static createFrom(source: any = {}) {
	        return new Player(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.club = source["club"];
	        this.country = source["country"];
	        this.rating = source["rating"];
	        this.seed = source["seed"];
	        this.team = source["team"];
	    }
	}
	
	
	export class Rank {
	    player: string;
	    rank: number;
	    note?: Note;
	
	    static createFrom(source: any = {}) {
	        return new Rank(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.player = source["player"];
	        this.rank = source["rank"];
	        this.note = this.convertValues(source["note"], Note);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	
	export class Warning {
	    code: string;
	    match?: string;
	    section?: string;
	    label?: Label;
	    a?: string;
	    b?: string;
	    expected_a?: string;
	    expected_b?: string;
	    length?: number;
	    score_a?: number;
	    score_b?: number;
	    player?: string;
	    table?: number;
	    other?: string;
	
	    static createFrom(source: any = {}) {
	        return new Warning(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.match = source["match"];
	        this.section = source["section"];
	        this.label = this.convertValues(source["label"], Label);
	        this.a = source["a"];
	        this.b = source["b"];
	        this.expected_a = source["expected_a"];
	        this.expected_b = source["expected_b"];
	        this.length = source["length"];
	        this.score_a = source["score_a"];
	        this.score_b = source["score_b"];
	        this.player = source["player"];
	        this.table = source["table"];
	        this.other = source["other"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace training {
	
	export class EvaluationQuestion {
	    generated: boolean;
	    refusal?: string;
	    source: string;
	    plies: number;
	    position: domain.Position;
	    winChance: number;
	    cubeVerdict: string;
	    cubeAnswer: string;
	    regime: string;
	    depth?: string;
	    epc?: race.EPC;
	
	    static createFrom(source: any = {}) {
	        return new EvaluationQuestion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.generated = source["generated"];
	        this.refusal = source["refusal"];
	        this.source = source["source"];
	        this.plies = source["plies"];
	        this.position = this.convertValues(source["position"], domain.Position);
	        this.winChance = source["winChance"];
	        this.cubeVerdict = source["cubeVerdict"];
	        this.cubeAnswer = source["cubeAnswer"];
	        this.regime = source["regime"];
	        this.depth = source["depth"];
	        this.epc = this.convertValues(source["epc"], race.EPC);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EvaluationRequest {
	    source: string;
	    seed?: domain.Position;
	
	    static createFrom(source: any = {}) {
	        return new EvaluationRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.seed = this.convertValues(source["seed"], domain.Position);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace transcript {
	
	export class Assist {
	    state: string;
	    reason?: string;
	    seen?: string;
	    play_only?: boolean;
	    wrong?: number;
	
	    static createFrom(source: any = {}) {
	        return new Assist(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.reason = source["reason"];
	        this.seen = source["seen"];
	        this.play_only = source["play_only"];
	        this.wrong = source["wrong"];
	    }
	}
	export class Action {
	    side: number;
	    kind: string;
	    dice?: number[];
	    steps?: domain.CheckerStep[];
	    board_after?: domain.Board;
	    board_before?: domain.Board;
	    level?: number;
	    score?: number[];
	    decision_ms?: number;
	    cube_decision_ms?: number;
	    roll_tick_ms?: number;
	    tick_ms?: number;
	    assist?: Assist;
	    accepted?: string;
	
	    static createFrom(source: any = {}) {
	        return new Action(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.side = source["side"];
	        this.kind = source["kind"];
	        this.dice = source["dice"];
	        this.steps = this.convertValues(source["steps"], domain.CheckerStep);
	        this.board_after = this.convertValues(source["board_after"], domain.Board);
	        this.board_before = this.convertValues(source["board_before"], domain.Board);
	        this.level = source["level"];
	        this.score = source["score"];
	        this.decision_ms = source["decision_ms"];
	        this.cube_decision_ms = source["cube_decision_ms"];
	        this.roll_tick_ms = source["roll_tick_ms"];
	        this.tick_ms = source["tick_ms"];
	        this.assist = this.convertValues(source["assist"], Assist);
	        this.accepted = source["accepted"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Inconsistency {
	    kind: string;
	    rule: string;
	    args?: Record<string, number>;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new Inconsistency(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.rule = source["rule"];
	        this.args = source["args"];
	        this.detail = source["detail"];
	    }
	}
	export class ActionInfo {
	    index: number;
	    side: number;
	    kind: string;
	    before: domain.Position;
	    has_position: boolean;
	    after: domain.Board;
	    notation?: string;
	    game_index: number;
	    game_number: number;
	    score: number[];
	    move_number: number;
	    opens_game: boolean;
	    may_double?: boolean;
	    decision_ms?: number;
	    cube_decision_ms?: number;
	    decision_estimated?: boolean;
	    roll_tick_ms?: number;
	    tick_ms?: number;
	    inconsistencies?: Inconsistency[];
	
	    static createFrom(source: any = {}) {
	        return new ActionInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.side = source["side"];
	        this.kind = source["kind"];
	        this.before = this.convertValues(source["before"], domain.Position);
	        this.has_position = source["has_position"];
	        this.after = this.convertValues(source["after"], domain.Board);
	        this.notation = source["notation"];
	        this.game_index = source["game_index"];
	        this.game_number = source["game_number"];
	        this.score = source["score"];
	        this.move_number = source["move_number"];
	        this.opens_game = source["opens_game"];
	        this.may_double = source["may_double"];
	        this.decision_ms = source["decision_ms"];
	        this.cube_decision_ms = source["cube_decision_ms"];
	        this.decision_estimated = source["decision_estimated"];
	        this.roll_tick_ms = source["roll_tick_ms"];
	        this.tick_ms = source["tick_ms"];
	        this.inconsistencies = this.convertValues(source["inconsistencies"], Inconsistency);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ReviewItem {
	    index: number;
	    reasons?: string[];
	    done?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ReviewItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.reasons = source["reasons"];
	        this.done = source["done"];
	    }
	}
	export class EntryInfo {
	    at: number;
	    replacing: boolean;
	    turn_missing?: boolean;
	    side: number;
	    dice: number[];
	    selected: boolean;
	    roll_tick_ms?: number;
	    review: boolean;
	    kind: string;
	    game_start: boolean;
	    notation?: string;
	    assist?: Assist;
	
	    static createFrom(source: any = {}) {
	        return new EntryInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = source["at"];
	        this.replacing = source["replacing"];
	        this.turn_missing = source["turn_missing"];
	        this.side = source["side"];
	        this.dice = source["dice"];
	        this.selected = source["selected"];
	        this.roll_tick_ms = source["roll_tick_ms"];
	        this.review = source["review"];
	        this.kind = source["kind"];
	        this.game_start = source["game_start"];
	        this.notation = source["notation"];
	        this.assist = this.convertValues(source["assist"], Assist);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Next {
	    expects: string;
	    game_start: boolean;
	    side: number;
	    position: domain.Position;
	    game_number: number;
	    crawford: boolean;
	    match_over: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Next(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.expects = source["expects"];
	        this.game_start = source["game_start"];
	        this.side = source["side"];
	        this.position = this.convertValues(source["position"], domain.Position);
	        this.game_number = source["game_number"];
	        this.crawford = source["crawford"];
	        this.match_over = source["match_over"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GameInfo {
	    number: number;
	    initial_score: number[];
	    declared: boolean;
	    derived_score: number[];
	    winner: number;
	    points_won: number;
	    crawford: boolean;
	    finished: boolean;
	    first: number;
	    last: number;
	
	    static createFrom(source: any = {}) {
	        return new GameInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.number = source["number"];
	        this.initial_score = source["initial_score"];
	        this.declared = source["declared"];
	        this.derived_score = source["derived_score"];
	        this.winner = source["winner"];
	        this.points_won = source["points_won"];
	        this.crawford = source["crawford"];
	        this.finished = source["finished"];
	        this.first = source["first"];
	        this.last = source["last"];
	    }
	}
	export class Header {
	    match_length: number;
	    jacoby: boolean;
	    beaver: boolean;
	    max_cube?: number;
	    post_crawford?: boolean;
	    player1?: string;
	    player2?: string;
	    event?: string;
	    location?: string;
	    round?: string;
	    // Go type: time
	    date?: any;
	    transcriber?: string;
	    tournament_id?: number;
	    match_id?: number;
	    video_source?: string;
	    video_url?: string;
	    video_start_ms?: number;
	    video_end_ms?: number;
	
	    static createFrom(source: any = {}) {
	        return new Header(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.match_length = source["match_length"];
	        this.jacoby = source["jacoby"];
	        this.beaver = source["beaver"];
	        this.max_cube = source["max_cube"];
	        this.post_crawford = source["post_crawford"];
	        this.player1 = source["player1"];
	        this.player2 = source["player2"];
	        this.event = source["event"];
	        this.location = source["location"];
	        this.round = source["round"];
	        this.date = this.convertValues(source["date"], null);
	        this.transcriber = source["transcriber"];
	        this.tournament_id = source["tournament_id"];
	        this.match_id = source["match_id"];
	        this.video_source = source["video_source"];
	        this.video_url = source["video_url"];
	        this.video_start_ms = source["video_start_ms"];
	        this.video_end_ms = source["video_end_ms"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Document {
	    format_version: number;
	    header: Header;
	    actions: Action[];
	    cursor: number;
	    next_score?: number[];
	
	    static createFrom(source: any = {}) {
	        return new Document(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.format_version = source["format_version"];
	        this.header = this.convertValues(source["header"], Header);
	        this.actions = this.convertValues(source["actions"], Action);
	        this.cursor = source["cursor"];
	        this.next_score = source["next_score"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Annotated {
	    document: Document;
	    actions: ActionInfo[];
	    games: GameInfo[];
	    next: Next;
	    entry?: EntryInfo;
	    finished: boolean;
	    winner: number;
	    score: number[];
	    cursor: number;
	    shown?: boolean;
	    resign_side: number;
	    review?: ReviewItem[];
	
	    static createFrom(source: any = {}) {
	        return new Annotated(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.document = this.convertValues(source["document"], Document);
	        this.actions = this.convertValues(source["actions"], ActionInfo);
	        this.games = this.convertValues(source["games"], GameInfo);
	        this.next = this.convertValues(source["next"], Next);
	        this.entry = this.convertValues(source["entry"], EntryInfo);
	        this.finished = source["finished"];
	        this.winner = source["winner"];
	        this.score = source["score"];
	        this.cursor = source["cursor"];
	        this.shown = source["shown"];
	        this.resign_side = source["resign_side"];
	        this.review = this.convertValues(source["review"], ReviewItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class Entry {
	    Side: number;
	    Dice: number[];
	    Steps: domain.CheckerStep[];
	    Selected: boolean;
	    Mode: number;
	    At: number;
	    Review: boolean;
	    RollTickMS?: number;
	    TickMS?: number;
	    Assist?: Assist;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Side = source["Side"];
	        this.Dice = source["Dice"];
	        this.Steps = this.convertValues(source["Steps"], domain.CheckerStep);
	        this.Selected = source["Selected"];
	        this.Mode = source["Mode"];
	        this.At = source["At"];
	        this.Review = source["Review"];
	        this.RollTickMS = source["RollTickMS"];
	        this.TickMS = source["TickMS"];
	        this.Assist = this.convertValues(source["Assist"], Assist);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class Gesture {
	    Kind: string;
	    Die: number;
	    Candidate: number;
	    Steps: domain.CheckerStep[];
	    BoardAfter?: domain.Board;
	    Side: number;
	    HasSide: boolean;
	    Level: number;
	    MatchLength: number;
	    HasLength: boolean;
	    HasRules: boolean;
	    Jacoby: boolean;
	    Beaver: boolean;
	    Header: Header;
	    At: number;
	    Cube: number;
	    Score?: number[];
	    TickMS: number;
	    HasTick: boolean;
	    RollTickMS: number;
	    HasRollTick: boolean;
	    VideoSource: string;
	    VideoURL: string;
	    VideoStartMS?: number;
	    VideoEndMS?: number;
	    PostCrawford: boolean;
	    Shown: boolean;
	    Hole: boolean;
	    Assist?: Assist;
	    Confirmed: boolean;
	    Actions: Action[];
	    To: number;
	    HasTo: boolean;
	    Reviewed: boolean;
	    Slots: number[];
	
	    static createFrom(source: any = {}) {
	        return new Gesture(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Kind = source["Kind"];
	        this.Die = source["Die"];
	        this.Candidate = source["Candidate"];
	        this.Steps = this.convertValues(source["Steps"], domain.CheckerStep);
	        this.BoardAfter = this.convertValues(source["BoardAfter"], domain.Board);
	        this.Side = source["Side"];
	        this.HasSide = source["HasSide"];
	        this.Level = source["Level"];
	        this.MatchLength = source["MatchLength"];
	        this.HasLength = source["HasLength"];
	        this.HasRules = source["HasRules"];
	        this.Jacoby = source["Jacoby"];
	        this.Beaver = source["Beaver"];
	        this.Header = this.convertValues(source["Header"], Header);
	        this.At = source["At"];
	        this.Cube = source["Cube"];
	        this.Score = source["Score"];
	        this.TickMS = source["TickMS"];
	        this.HasTick = source["HasTick"];
	        this.RollTickMS = source["RollTickMS"];
	        this.HasRollTick = source["HasRollTick"];
	        this.VideoSource = source["VideoSource"];
	        this.VideoURL = source["VideoURL"];
	        this.VideoStartMS = source["VideoStartMS"];
	        this.VideoEndMS = source["VideoEndMS"];
	        this.PostCrawford = source["PostCrawford"];
	        this.Shown = source["Shown"];
	        this.Hole = source["Hole"];
	        this.Assist = this.convertValues(source["Assist"], Assist);
	        this.Confirmed = source["Confirmed"];
	        this.Actions = this.convertValues(source["Actions"], Action);
	        this.To = source["To"];
	        this.HasTo = source["HasTo"];
	        this.Reviewed = source["Reviewed"];
	        this.Slots = source["Slots"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	

}

export namespace transcription {
	
	export class Candidate {
	    index: number;
	    notation: string;
	    steps: domain.CheckerStep[];
	    after: domain.Board;
	    rank: number;
	    analysis?: domain.CheckerMove;
	
	    static createFrom(source: any = {}) {
	        return new Candidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.notation = source["notation"];
	        this.steps = this.convertValues(source["steps"], domain.CheckerStep);
	        this.after = this.convertValues(source["after"], domain.Board);
	        this.rank = source["rank"];
	        this.analysis = this.convertValues(source["analysis"], domain.CheckerMove);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Candidates {
	    side: number;
	    dice: number[];
	    candidates: Candidate[];
	    unranked: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Candidates(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.side = source["side"];
	        this.dice = source["dice"];
	        this.candidates = this.convertValues(source["candidates"], Candidate);
	        this.unranked = source["unranked"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

