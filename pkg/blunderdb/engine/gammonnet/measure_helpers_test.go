// SPDX-License-Identifier: MIT

//go:build measure

package gammonnet

import (
	"sort"
	"time"
)

// coldCaches vide la table d'évaluation du chercheur, que ses auxiliaires
// partagent : sur une table chaude, on mesurerait le cache, pas la décision.
func coldCaches(s *Searcher) {
	for i := range s.cache.entries {
		s.cache.entries[i].occupied = false
	}
}

// quantile est le q-ième centile d'un échantillon déjà trié (interpolation
// par index, suffisante ici : on rapporte p75 et p95, jamais des moyennes).
func quantile(sorted []time.Duration, q float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	i := int(q * float64(len(sorted)-1))
	return sorted[i]
}

// medianOf est la médiane d'un échantillon, sans le trier sur place.
func medianOf(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return 0.5 * (s[len(s)/2-1] + s[len(s)/2])
}
