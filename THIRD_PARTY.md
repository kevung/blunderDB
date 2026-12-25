# Third-party notices

blunderDB is released under the MIT License (see `LICENSE`). Its binaries —
the desktop application, the command-line interface and the headless `serve`
daemon are one executable — embed data, models, libraries and fonts written by
other people. This file lists them, with the licence each one is used under
and where it lives in the source tree, so that every copy of blunderDB carries
the notices those licences require.

Every licence below was read from the upstream `LICENSE` file or the font's
name table, not inferred from a repository name. Packages install this file
under `/usr/share/doc/blunderdb/` (`.deb`, `.rpm`, Docker image),
`/usr/share/licenses/blunderdb-bin/` (Arch) or `/app/share/doc/blunderdb/`
(Flatpak); the Linux tarball ships it next to `INSTALL.txt`.

## 1. Embedded data and models

These are compiled into every binary (`//go:embed`).

| Component | Author | Licence | What blunderDB uses | Where |
|---|---|---|---|---|
| **`strehl-prob5-768-768-256-256-256`** neural network | Alexander Strehl | MIT (notice reproduced in §5) | The evaluation network's weights, unchanged. The network keeps its author's name: neither the search around it nor this port makes it a new network. | `pkg/blunderdb/engine/gammonnet/strehl-prob5-768-768-256-256-256_*.bin16`, from [alexstrehl/puretd](https://github.com/alexstrehl/puretd) (weights at commit `c373141`) |
| **`strehl-prob5-512-512-256-256`** neural network | Alexander Strehl | MIT (notice reproduced in §5) | The network gammonNet publishes beside the default one, embedded but not used by any analysis. | `pkg/blunderdb/engine/gammonnet/strehl-prob5-512-512-256-256_*.bin16`, same source (weights at commit `c373141`) |
| **`strehl-prune-32`** pruning network | gammonNet, distilled from the Strehl network above | MIT | The small network that ranks candidate moves before the full evaluation. | `pkg/blunderdb/engine/gammonnet/strehl-prune-32_*.bin`, from [kevung/gammonNet](https://github.com/kevung/gammonNet) (`models/prune_32.provenance.json`) |
| **gammonNet** evaluator | Kévin Unger | MIT (`LICENSE.gammonNet` in each directory) | The search, cube model and match-equity handling around the network, ported from C to Go. The C rules and inference engine the port follows are Alexander Strehl's (`c_engine/bg_engine.c`, `c_inference/nn_eval.c`, MIT). | `pkg/blunderdb/engine/gammonnet/`, `neural/` (encoding, inference) and `board/` (rules, match state), from [kevung/gammonNet](https://github.com/kevung/gammonNet) (tag named by `EngineVersion`) |
| **Grebe** engine | BackgammonDB contributors | MIT (`pkg/blunderdb/engine/grebe/LICENSE.grebe`) | The search, the cube model and the two-sided bearoff recursion of its Quick and Smart tiers, ported from C++ to Go. The origin of its outcome rules, as Grebe states it, is reproduced in `NOTICE.grebe`. An analysis runs it when the user chooses it over gammonNet. | `pkg/blunderdb/engine/grebe/`, from [chalkstreamdev/grebe](https://github.com/chalkstreamdev/grebe) (commit `6c6f970`) |
| **HedgeHog**, through Grebe | Eran Lambooij | MIT (`pkg/blunderdb/engine/grebe/NOTICE.grebe`) | Move generation, Janowski's cubeful equity and the match-play cube rules, ported from C to Go. | `pkg/blunderdb/engine/grebe/`, from [hedgehog-public](https://gitlab.com/eranlambooij/hedgehog-public) (commit `e8847f4`) |
| **PureTD** network and one-sided bearoff table, through Grebe | Alexander Strehl | MIT (`pkg/blunderdb/engine/grebe/NOTICE.grebe`) | The five-output network Grebe evaluates with (other weights than the two above, unchanged), the one-sided bearoff table, repacked without loss, and the tiled forward pass (`tiles.go`, from its `nn_simd.c`). | `pkg/blunderdb/engine/grebe/puretd-prob5-512-512-256-256.bin`, `bearoff-os6.gz`, from [alexstrehl/puretd](https://github.com/alexstrehl/puretd) (commit `18b0a80`) |
| **Kazaross-XG2 match equity table** | Neil Kazaross | Work of Neil Kazaross, used with attribution | The 25×25 pre-Crawford table and the 24 post-Crawford entries, produced by XG rollouts to 9 points, GNU Backgammon Supremo to 15, and extended to 25 by projecting take points. Published in Tom Keith's article [The Kazaross-XG2 Match Equity Table](https://bkgm.com/articles/Keith/KazarossXG2MET/index.html); GNU Backgammon distributes it as `met/Kazaross-XG2.xml`. | `pkg/blunderdb/engine/met.go`; `frontend/src/stores/metTable.js` (the `met` command) |
| **Take-point and gammon-value tables** | Dirk Schiemann, *The Theory of Backgammon* | Quoted with attribution | The reference tables shown by the `tp2`, `tp4`, `gv1`, `gv2`, `gv4` commands. | `frontend/src/stores/takePoint*Table.js`, `gammonValue*Table.js` |
| **One-sided bearoff database** `gnubg-OS-06-15` (6 points, 15 checkers) | Generated with GNU Backgammon | Data produced by GNU Backgammon's `makebearoff`; the program is GPL-3, the tables it outputs are not covered by that licence ([GPL FAQ](https://www.gnu.org/licenses/gpl-faq.html#WhatCaseIsOutputGPL)). Credited as generated by GNUbg. | Exact effective pip counts (EPC) and one-sided bearoff distributions. | `pkg/blunderdb/engine/gnubg_os6.bd` (1.4 MB); [GNU Backgammon](https://www.gnu.org/software/gnubg/) |
| **Two-sided bearoff database** `gnubg-TS-06-06` (6 points, 6 checkers) | Generated with GNU Backgammon | Same as above | Exact money-game cube verdicts in pure bearoff races (`engine/race`, ADR-0009). | `pkg/blunderdb/engine/race/gnubg_ts0.bd` (6.8 MB); [GNU Backgammon](https://www.gnu.org/software/gnubg/) |

No GNU Backgammon source code is included in blunderDB. GNUbg is also used, at
development time only, as a measurement oracle for the engine's tests; that
never ships.

## 2. Go modules linked into the binaries

Direct dependencies from `go.mod`. Transitive modules are listed there too;
their licences are in the Go module cache (`go mod download -json` gives the
directory of each one).

| Module | Version | Licence | Copyright | Used for |
|---|---|---|---|---|
| [github.com/kevung/xgparser](https://github.com/kevung/xgparser) | v1.5.0 | MIT | (c) 2025 Kévin Unger; the `.xg` format was first documented publicly by Michael Petch in `xgdatatools` | eXtreme Gammon `.xg` / `.xgp` import |
| [github.com/kevung/gnubgparser](https://github.com/kevung/gnubgparser) | v1.7.1 | MIT | (c) 2025 Kévin Unger | GNU Backgammon `.sgf` and Jellyfish `.mat` import |
| [github.com/kevung/bgfparser](https://github.com/kevung/bgfparser) | v1.2.0 | MIT | (c) 2025 bgfparser contributors | BGBlitz `.bgf` import |
| [github.com/kevung/ogxmparser](https://github.com/kevung/ogxmparser) | v0.1.0 | MIT | (c) 2026 Kévin Unger | HedgeHog `.ogxm` import |
| [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) | v1.59.0 | BSD-3-Clause | (c) 2017 The Sqlite Authors | Pure-Go SQLite driver (desktop, CLI, `serve` with the SQLite backend); pulls in `modernc.org/libc`, `mathutil`, `memory` (BSD-3-Clause) |
| [github.com/jackc/pgx/v5](https://github.com/jackc/pgx) | v5.11.0 | MIT | (c) 2013-2021 Jack Christensen | PostgreSQL driver of the `serve` daemon (with `pgpassfile`, `pgservicefile`, `puddle`, MIT) |
| [github.com/wailsapp/wails/v2](https://github.com/wailsapp/wails) | v2.17.0 | MIT | (c) 2018-Present Lea Anthony | Desktop window and Go↔JS bridge (not linked into `cmd/serve`) |
| [github.com/open-spaced-repetition/go-fsrs/v3](https://github.com/open-spaced-repetition/go-fsrs) | v3.3.1 | MIT | (c) 2022 open-spaced-repetition | FSRS scheduling of the Anki-style cards |
| [github.com/adrg/xdg](https://github.com/adrg/xdg) | v0.5.3 | MIT | (c) 2014 Adrian-George Bostan | XDG config paths |
| [github.com/klauspost/compress](https://github.com/klauspost/compress) | v1.20.3 | BSD-3-Clause | (c) 2012 The Go Authors, (c) 2019 Klaus Post | Compression of stored analyses |
| [github.com/modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk) | v1.8.0 | MIT, new code Apache-2.0 (licensing transition stated in its `LICENSE`) | Model Context Protocol a Series of LF Projects, LLC (MIT part); the Go MCP SDK authors | MCP servers of the desktop app, the CLI and `serve` |
| [github.com/shirou/gopsutil/v4](https://github.com/shirou/gopsutil) | v4.26.8 | BSD-3-Clause | (c) 2014 WAKAYAMA Shirou | Available memory before computing a bearoff table (desktop) |
| [github.com/zalando/go-keyring](https://github.com/zalando/go-keyring) | v0.2.8 | MIT | (c) 2016 Zalando SE | Assistant API key in the system keyring (desktop) |
| [github.com/skip2/go-qrcode](https://github.com/skip2/go-qrcode) | v0.0.0-20200617195104-da1b6568686e | MIT | (c) 2014 Tom Harwood | QR code of the tournament display address (desktop, not linked into `cmd/serve`) |
| [github.com/kevung/nicomaque](https://github.com/kevung/nicomaque) | v0.10.0 | MIT | (c) 2026 Nicolas Harmand, Kévin Unger | Tournament direction rules |
| [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto), `x/net`, `x/sys`, `x/text` | see `go.mod` | BSD-3-Clause | The Go Authors | Signed watermarks and encrypted export containers, OS calls, text collation |
| Go standard library | 1.27 | BSD-3-Clause | The Go Authors | — |

`github.com/testcontainers/testcontainers-go` is a test dependency; it is not
linked into any distributed binary.

## 3. Frontend libraries bundled into the embedded web UI

From `frontend/package.json`; the built bundle is embedded in the binary.

| Library | Version | Licence | Copyright | Used for |
|---|---|---|---|---|
| [Svelte](https://svelte.dev) | 5 | MIT | (c) 2016-2025 Svelte Contributors | UI framework (compiled in; the compiler itself does not ship) |
| [two.js](https://two.js.org) | 0.8 | MIT | (c) 2012-2025 @jonobr1 | Board rendering |
| [Chart.js](https://www.chartjs.org) | 4 | MIT | (c) 2014-2024 Chart.js Contributors | Statistics charts |
| [Vite](https://vite.dev) | 8 | MIT | VoidZero Inc. and Vite contributors | Build tool only; nothing of it ships |

## 4. Fonts

Both are subsets, embedded as WOFF2 (`frontend/src/assets/fonts/`, see its
`README.md` for how the subsets are made).

| Font | Copyright | Licence |
|---|---|---|
| [Nunito](https://github.com/googlefonts/nunito) Regular, Latin subset | (c) 2014 The Nunito Project Authors | SIL Open Font License 1.1 |
| [Noto Sans JP](https://fonts.google.com/noto/specimen/Noto+Sans+JP) Regular 2.004, subset | (c) 2014-2021 Adobe, with Reserved Font Name 'Source' | SIL Open Font License 1.1 (`frontend/src/assets/fonts/OFL.txt`) |

## 5. Licence texts

### MIT — Alexander Strehl (network weights, rules and inference engine)

    Copyright (c) 2026 Alex Strehl (network weights, commit c373141)
    Copyright (c) 2026 alexstrehl (rules and inference engine, commit 7184e2f)

    Permission is hereby granted, free of charge, to any person obtaining a copy
    of this software and associated documentation files (the "Software"), to deal
    in the Software without restriction, including without limitation the rights
    to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
    copies of the Software, and to permit persons to whom the Software is
    furnished to do so, subject to the following conditions:

    The above copyright notice and this permission notice shall be included in all
    copies or substantial portions of the Software.

    THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
    IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
    FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
    AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
    LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
    OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
    SOFTWARE.

### MIT — other holders

The same permission notice above applies, under the copyright of each holder
named in §§1-3: Kévin Unger (gammonNet, blunderDB), BackgammonDB contributors
(Grebe), Eran Lambooij (HedgeHog), bgfparser contributors,
Jack Christensen (pgx), Lea Anthony (Wails), open-spaced-repetition (go-fsrs),
Adrian-George Bostan (xdg), Zalando SE (go-keyring), Model Context Protocol a Series of LF Projects, LLC
(go-sdk, for its MIT-licensed code), Svelte Contributors, @jonobr1 (two.js),
Chart.js Contributors.

### BSD-3-Clause — The Go Authors, The Sqlite Authors, The Libc Authors, Klaus Post, WAKAYAMA Shirou

    Redistribution and use in source and binary forms, with or without
    modification, are permitted provided that the following conditions are met:

       * Redistributions of source code must retain the above copyright notice,
         this list of conditions and the following disclaimer.
       * Redistributions in binary form must reproduce the above copyright notice,
         this list of conditions and the following disclaimer in the documentation
         and/or other materials provided with the distribution.
       * Neither the name of the copyright holder nor the names of its contributors
         may be used to endorse or promote products derived from this software
         without specific prior written permission.

    THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
    AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
    IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE
    ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT OWNER OR CONTRIBUTORS BE
    LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR
    CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF
    SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS
    INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN
    CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE)
    ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE
    POSSIBILITY OF SUCH DAMAGE.

### Apache-2.0 — Model Context Protocol (go-sdk, new code)

`github.com/modelcontextprotocol/go-sdk` states in its `LICENSE` that all new
code is Apache-2.0 and that contributions without relicensing consent stay MIT
(the MIT text above applies to them, copyright (c) 2024-2025 Model Context
Protocol a Series of LF Projects, LLC). Its documentation is CC-BY-4.0 and is
not distributed. Apache-2.0 text, as shipped by the module:

                                     Apache License
                               Version 2.0, January 2004
                            http://www.apache.org/licenses/

       TERMS AND CONDITIONS FOR USE, REPRODUCTION, AND DISTRIBUTION

       1. Definitions.

          "License" shall mean the terms and conditions for use, reproduction,
          and distribution as defined by Sections 1 through 9 of this document.

          "Licensor" shall mean the copyright owner or entity authorized by
          the copyright owner that is granting the License.

          "Legal Entity" shall mean the union of the acting entity and all
          other entities that control, are controlled by, or are under common
          control with that entity. For the purposes of this definition,
          "control" means (i) the power, direct or indirect, to cause the
          direction or management of such entity, whether by contract or
          otherwise, or (ii) ownership of fifty percent (50%) or more of the
          outstanding shares, or (iii) beneficial ownership of such entity.

          "You" (or "Your") shall mean an individual or Legal Entity
          exercising permissions granted by this License.

          "Source" form shall mean the preferred form for making modifications,
          including but not limited to software source code, documentation
          source, and configuration files.

          "Object" form shall mean any form resulting from mechanical
          transformation or translation of a Source form, including but
          not limited to compiled object code, generated documentation,
          and conversions to other media types.

          "Work" shall mean the work of authorship, whether in Source or
          Object form, made available under the License, as indicated by a
          copyright notice that is included in or attached to the work
          (an example is provided in the Appendix below).

          "Derivative Works" shall mean any work, whether in Source or Object
          form, that is based on (or derived from) the Work and for which the
          editorial revisions, annotations, elaborations, or other modifications
          represent, as a whole, an original work of authorship. For the purposes
          of this License, Derivative Works shall not include works that remain
          separable from, or merely link (or bind by name) to the interfaces of,
          the Work and Derivative Works thereof.

          "Contribution" shall mean any work of authorship, including
          the original version of the Work and any modifications or additions
          to that Work or Derivative Works thereof, that is intentionally
          submitted to Licensor for inclusion in the Work by the copyright
          owner or by an individual or Legal Entity authorized to submit on behalf
          of the copyright owner. For the purposes of this definition, "submitted"
          means any form of electronic, verbal, or written communication sent
          to the Licensor or its representatives, including but not limited to
          communication on electronic mailing lists, source code control systems,
          and issue tracking systems that are managed by, or on behalf of, the
          Licensor for the purpose of discussing and improving the Work, but
          excluding communication that is conspicuously marked or otherwise
          designated in writing by the copyright owner as "Not a Contribution."

          "Contributor" shall mean Licensor and any individual or Legal Entity
          on behalf of whom a Contribution has been received by Licensor and
          subsequently incorporated within the Work.

       2. Grant of Copyright License. Subject to the terms and conditions of
          this License, each Contributor hereby grants to You a perpetual,
          worldwide, non-exclusive, no-charge, royalty-free, irrevocable
          copyright license to reproduce, prepare Derivative Works of,
          publicly display, publicly perform, sublicense, and distribute the
          Work and such Derivative Works in Source or Object form.

       3. Grant of Patent License. Subject to the terms and conditions of
          this License, each Contributor hereby grants to You a perpetual,
          worldwide, non-exclusive, no-charge, royalty-free, irrevocable
          (except as stated in this section) patent license to make, have made,
          use, offer to sell, sell, import, and otherwise transfer the Work,
          where such license applies only to those patent claims licensable
          by such Contributor that are necessarily infringed by their
          Contribution(s) alone or by combination of their Contribution(s)
          with the Work to which such Contribution(s) was submitted. If You
          institute patent litigation against any entity (including a
          cross-claim or counterclaim in a lawsuit) alleging that the Work
          or a Contribution incorporated within the Work constitutes direct
          or contributory patent infringement, then any patent licenses
          granted to You under this License for that Work shall terminate
          as of the date such litigation is filed.

       4. Redistribution. You may reproduce and distribute copies of the
          Work or Derivative Works thereof in any medium, with or without
          modifications, and in Source or Object form, provided that You
          meet the following conditions:

          (a) You must give any other recipients of the Work or
              Derivative Works a copy of this License; and

          (b) You must cause any modified files to carry prominent notices
              stating that You changed the files; and

          (c) You must retain, in the Source form of any Derivative Works
              that You distribute, all copyright, patent, trademark, and
              attribution notices from the Source form of the Work,
              excluding those notices that do not pertain to any part of
              the Derivative Works; and

          (d) If the Work includes a "NOTICE" text file as part of its
              distribution, then any Derivative Works that You distribute must
              include a readable copy of the attribution notices contained
              within such NOTICE file, excluding those notices that do not
              pertain to any part of the Derivative Works, in at least one
              of the following places: within a NOTICE text file distributed
              as part of the Derivative Works; within the Source form or
              documentation, if provided along with the Derivative Works; or,
              within a display generated by the Derivative Works, if and
              wherever such third-party notices normally appear. The contents
              of the NOTICE file are for informational purposes only and
              do not modify the License. You may add Your own attribution
              notices within Derivative Works that You distribute, alongside
              or as an addendum to the NOTICE text from the Work, provided
              that such additional attribution notices cannot be construed
              as modifying the License.

          You may add Your own copyright statement to Your modifications and
          may provide additional or different license terms and conditions
          for use, reproduction, or distribution of Your modifications, or
          for any such Derivative Works as a whole, provided Your use,
          reproduction, and distribution of the Work otherwise complies with
          the conditions stated in this License.

       5. Submission of Contributions. Unless You explicitly state otherwise,
          any Contribution intentionally submitted for inclusion in the Work
          by You to the Licensor shall be under the terms and conditions of
          this License, without any additional terms or conditions.
          Notwithstanding the above, nothing herein shall supersede or modify
          the terms of any separate license agreement you may have executed
          with Licensor regarding such Contributions.

       6. Trademarks. This License does not grant permission to use the trade
          names, trademarks, service marks, or product names of the Licensor,
          except as required for reasonable and customary use in describing the
          origin of the Work and reproducing the content of the NOTICE file.

       7. Disclaimer of Warranty. Unless required by applicable law or
          agreed to in writing, Licensor provides the Work (and each
          Contributor provides its Contributions) on an "AS IS" BASIS,
          WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
          implied, including, without limitation, any warranties or conditions
          of TITLE, NON-INFRINGEMENT, MERCHANTABILITY, or FITNESS FOR A
          PARTICULAR PURPOSE. You are solely responsible for determining the
          appropriateness of using or redistributing the Work and assume any
          risks associated with Your exercise of permissions under this License.

       8. Limitation of Liability. In no event and under no legal theory,
          whether in tort (including negligence), contract, or otherwise,
          unless required by applicable law (such as deliberate and grossly
          negligent acts) or agreed to in writing, shall any Contributor be
          liable to You for damages, including any direct, indirect, special,
          incidental, or consequential damages of any character arising as a
          result of this License or out of the use or inability to use the
          Work (including but not limited to damages for loss of goodwill,
          work stoppage, computer failure or malfunction, or any and all
          other commercial damages or losses), even if such Contributor
          has been advised of the possibility of such damages.

       9. Accepting Warranty or Additional Liability. While redistributing
          the Work or Derivative Works thereof, You may choose to offer,
          and charge a fee for, acceptance of support, warranty, indemnity,
          or other liability obligations and/or rights consistent with this
          License. However, in accepting such obligations, You may act only
          on Your own behalf and on Your sole responsibility, not on behalf
          of any other Contributor, and only if You agree to indemnify,
          defend, and hold each Contributor harmless for any liability
          incurred by, or claims asserted against, such Contributor by reason
          of your accepting any such warranty or additional liability.

       END OF TERMS AND CONDITIONS

### SIL Open Font License 1.1 — Nunito, Noto Sans JP

Full text: `frontend/src/assets/fonts/OFL.txt` and
<https://openfontlicense.org>. The fonts are used and embedded as subsets, which
the OFL permits provided they keep their licence and are not sold on their own.
