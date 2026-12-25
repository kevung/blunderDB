# engine/neural, board, cores, grebe — invariants

The arithmetic under every analysis is a contract. Each invariant below is a bug if violated,
even with every test green.

- **The port follows upstream.** A divergence of `grebe/` from Grebe is a bug; its answers are
  pinned by the reference files under `grebe/testdata/`, never regenerated from this port.
  `neural/` and `board/` come from gammonNet and keep its conventions.
- **Scales stay inside.** `board.EquityScale` converts once, at the domain edge. Never print or
  store an internal scale (ADR-0019).
- **The kernel never fuses and never reassociates**: one position per SIMD lane, ascending-`j`
  float32 sums, multiply and add as two operations (`float32(a*b)` is the fusion barrier; it
  matters on arm64). A new arithmetic path passes `kernel_identity_test.go` bit for bit; a
  requested but unavailable kernel is an error at load, never a fallback (ADR-0024).
- **Parallelism never changes a result.** Every sum is taken after the barrier in a fixed order,
  each task writes only its own slot. All searches share one budget (`cores.Process`), and a fork
  never waits for a token (ADR-0093). A batch parks while a visible computation claims the budget
  (`Cores.Claim`) and lends it its token (ADR-0120). A new fork site passes
  `TestCoresAndCacheKeepEveryBit` and `TestRepeatedClaimsKeepEveryBit`.
- **Every platform gives the same bits.** arm64 and amd64 at `GOAMD64=v3` reproduce default
  amd64 exactly, across `engine/...`: a summed product is written `float64(a*b)` (the compiler
  fuses it into an FMA otherwise), and the sigmoid uses `portableExp`, never `math.Exp`
  (fused in assembly). `TestEngineEmitsNoFusedMultiplyAdd` reads the assembler;
  `TestEvaluationIsBitIdentical` pins the answers (ADR-0106).
