package services

import (
	"math"
	"math/rand"
	"sort"

	"github.com/ehanz12/BackendMindScape/models/quests"
)

// questCandidate adalah quest katalog beserta konteks kondisi dan state bandit.
type questCandidate struct {
	Quest      quests.Quest
	Conditions []string
	Alpha      float64
	Beta       float64
}

// rankedQuest adalah kandidat dengan hasil sampling Thompson.
type rankedQuest struct {
	Candidate questCandidate
	Sampled   float64
}

// rankQuestCandidates mengurutkan kandidat berdasarkan sampel Beta(alpha,beta).
// Pemilihan memberi kesempatan pada satu quest per kondisi terpicu, lalu
// mengisi sisanya dengan skor tertinggi. Maksimal `limit` quest.
func rankQuestCandidates(candidates []questCandidate, conditions []string, rng *rand.Rand, limit int) []rankedQuest {
	if len(candidates) == 0 || limit <= 0 {
		return nil
	}

	ranked := make([]rankedQuest, 0, len(candidates))
	for _, candidate := range candidates {
		alpha := math.Max(candidate.Alpha, 0.05)
		beta := math.Max(candidate.Beta, 0.05)
		ranked = append(ranked, rankedQuest{
			Candidate: candidate,
			Sampled:   sampleBeta(rng, alpha, beta),
		})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].Sampled == ranked[j].Sampled {
			return ranked[i].Candidate.Quest.ID < ranked[j].Candidate.Quest.ID
		}
		return ranked[i].Sampled > ranked[j].Sampled
	})

	selected := make([]rankedQuest, 0, limit)
	used := make(map[int16]bool, limit)

	// Satu quest per kondisi, mengikuti urutan prioritas kondisi.
	for _, condition := range conditions {
		if len(selected) >= limit {
			break
		}
		for _, candidate := range ranked {
			if used[candidate.Candidate.Quest.ID] {
				continue
			}
			if !candidateHasCondition(candidate.Candidate, condition) {
				continue
			}
			selected = append(selected, candidate)
			used[candidate.Candidate.Quest.ID] = true
			break
		}
	}

	// Isi sisa slot dengan kandidat terbaik yang belum terpilih.
	for _, candidate := range ranked {
		if len(selected) >= limit {
			break
		}
		if used[candidate.Candidate.Quest.ID] {
			continue
		}
		selected = append(selected, candidate)
		used[candidate.Candidate.Quest.ID] = true
	}
	return selected
}

func candidateHasCondition(candidate questCandidate, condition string) bool {
	for _, code := range candidate.Conditions {
		if code == condition {
			return true
		}
	}
	return false
}

// sampleBeta menghasilkan sampel distribusi Beta(alpha,beta) lewat dua sampel
// Gamma. Dipakai untuk Thompson Sampling tanpa dependensi eksternal.
func sampleBeta(rng *rand.Rand, alpha, beta float64) float64 {
	if rng == nil {
		return alpha / (alpha + beta)
	}
	x := sampleGamma(rng, math.Max(alpha, 0.05))
	y := sampleGamma(rng, math.Max(beta, 0.05))
	if x+y <= 0 {
		return 0.5
	}
	return x / (x + y)
}

// sampleGamma memakai algoritma Marsaglia-Tsang.
func sampleGamma(rng *rand.Rand, shape float64) float64 {
	if shape <= 0 {
		return 0
	}
	if shape < 1 {
		return sampleGamma(rng, shape+1) * math.Pow(rng.Float64(), 1/shape)
	}
	d := shape - 1.0/3.0
	c := 1.0 / math.Sqrt(9*d)
	for {
		x := rng.NormFloat64()
		v := 1 + c*x
		if v <= 0 {
			continue
		}
		v = v * v * v
		u := rng.Float64()
		if u < 1-0.0331*x*x*x*x {
			return d * v
		}
		if math.Log(u) < 0.5*x*x+d*(1-v+math.Log(v)) {
			return d * v
		}
	}
}
