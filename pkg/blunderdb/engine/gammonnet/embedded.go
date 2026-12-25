// SPDX-License-Identifier: MIT

package gammonnet

import (
	_ "embed"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/neural"
)

// NetworkName is the network every analysis is evaluated with: the default
// of the gammonNet tag EngineVersion names (its manifest's `network`).
// AlternateNetworkName is the one that tag publishes beside it
// (`alternate_network`). Two networks' equities do not compare, so a result
// computed under the alternate must never be stored under EngineVersion.
const (
	NetworkName          = "strehl-prob5-768-768-256-256-256"
	AlternateNetworkName = "strehl-prob5-512-512-256-256"
)

//go:embed strehl-prob5-768-768-256-256-256_v1.9.0_2026-11-07.bin16
var embeddedWeights []byte

//go:embed strehl-prob5-512-512-256-256_v1.9.0_2026-11-07.bin16
var embeddedAlternateWeights []byte

var (
	embeddedOnce sync.Once
	embeddedNet  *neural.Network
	embeddedErr  error
)

// embeddedNetwork returns the network compiled into the binary: the float16
// transport artifact (BGN6), widened to float32 at load. It halves the weight
// bytes the binary carries; the evaluation itself stays float32.
func embeddedNetwork() (*neural.Network, error) {
	embeddedOnce.Do(func() {
		embeddedNet, embeddedErr = neural.Load(embeddedWeights)
	})
	return embeddedNet, embeddedErr
}

var (
	alternateOnce sync.Once
	alternateNet  *neural.Network
	alternateErr  error
)

// AlternateNetwork returns the network the pinned tag publishes beside the
// default (AlternateNetworkName), loaded on first use. No analysis path reads
// it: blunderDB offers no choice of network, and its results would carry
// EngineVersion's label without being EngineVersion's numbers.
func AlternateNetwork() (*neural.Network, error) {
	alternateOnce.Do(func() {
		alternateNet, alternateErr = neural.Load(embeddedAlternateWeights)
	})
	return alternateNet, alternateErr
}
