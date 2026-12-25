# engine/gammonnet — invariants

A Go port of gammonNet, retired: Grebe makes every new analysis, this package names and reads
the ones gammonNet left. Its arithmetic is still a contract. Read the package comment (`position.go`)
and the header of `cube.go` first. Each invariant below is a bug if violated, even with every test green.

- **The port follows upstream.** A divergence from the C is a bug; a change to the cube model
  lands in gammonNet's `gn_cube.c` and its spec first, then here, then in
  `testdata/cube_gold.bin`. `EngineVersion` names a real gammonNet tag (ADR-0011).
- **Scales stay inside.** `Decide` returns MWC, `Value` returns 2×MWC−1; `EquityScale`
  (`referential.go`) converts once at the domain edge. Never print or store an internal scale
  (ADR-0019).
- **The live cube curve has no plateau.** `janowskiEquity`/`levelLive` run from `(0, −L)` to
  `(1, +W)`; clamping a tail to the cash equivalent makes `TooGood` unreachable. Jacoby lives in
  `Decide`'s no-double payoffs, not in the curve (ADR-0022).
- **Cube efficiency is per cube state, read at the root.** `DefaultEfficiency` returns one value
  per cube state; `SearchConfig.CubeX` is fixed at the root and `Decide` prices `eDT` at the
  current owner's coefficient — both match upstream line for line; "fixing" either here breaks
  the cube gold (ADR-0029).
- **A conceptual optimisation is decided upstream**: one whose gain survives a change of
  language is written in gammonNet first, with its measurement. Implementation ones (the AVX2
  kernel) stay here (gammonNet ADR-0003).
- **The kernel never fuses and never reassociates**: one position per SIMD lane, ascending-`j`
  float32 sums, multiply and add as two operations (`float32(a*b)` is the fusion barrier; it
  matters on arm64). A new arithmetic path passes `kernel_identity_test.go` bit for bit; a
  requested but unavailable kernel is an error at load, never a fallback (ADR-0024).
- **Parallelism never changes a result.** Four loops fork from depth 2 (`parallel.go`); every
  sum is taken after the barrier in ascending roll order, each task writes only its own slot.
  All searches share one budget (`ProcessCores`; a goroutine searching on its own holds a
  token, `HoldCore`), and a fork never waits for a token. A batch's searcher (`YieldsTo`)
  parks at each roll while a visible computation claims the budget (`Cores.Claim`) and lends it
  its token (ADR-0120). A serial, interactive 0/1-ply search
  takes no token — the live panel (`EvaluatePosition`), the transcription candidates — since
  waiting behind a batch would stall a gesture for a whole deep position. A new fork site passes
  `TestParallelSearchFingerprint` (ADR-0093).
- **Every platform gives the same bits.** arm64 and amd64 at `GOAMD64=v3` reproduce default
  amd64 exactly, across `engine/...`: a summed product is written `float64(a*b)` (the compiler
  fuses it into an FMA otherwise), and the sigmoid uses `portableExp`, never `math.Exp`
  (fused in assembly). `TestEngineEmitsNoFusedMultiplyAdd` reads the assembler; an
  intentional change of the arithmetic re-pins `evaluationDigest` from default amd64 (ADR-0106).
