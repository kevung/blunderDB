// SPDX-License-Identifier: MIT

package gammonnet

import "testing"

// TestEmbeddedWeightsAreBGN6 guards the choice of artifact: the binary carries
// the float16 transport files.
func TestEmbeddedWeightsAreBGN6(t *testing.T) {
	for name, raw := range map[string][]byte{"main": embeddedWeights, "alternate": embeddedAlternateWeights, "prune": embeddedPruneWeights} {
		if string(raw[:4]) != "BGN6" {
			t.Errorf("%s network: magic %q, want BGN6", name, raw[:4])
		}
	}
}
