package services

import (
	"math/rand"
	"testing"

	"github.com/ehanz12/BackendMindScape/models/quests"
)

func TestSampleBetaRange(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 1000; i++ {
		value := sampleBeta(rng, 1, 1)
		if value < 0 || value > 1 {
			t.Fatalf("sampleBeta = %v, want 0..1", value)
		}
	}
}

func TestSampleBetaExploitsHigherAlpha(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	var high, low float64
	for i := 0; i < 2000; i++ {
		high += sampleBeta(rng, 8, 1)
		low += sampleBeta(rng, 1, 8)
	}
	if high <= low {
		t.Fatalf("alpha tinggi seharusnya lebih sering menang: high=%v low=%v", high, low)
	}
}

func TestRankQuestCandidatesRespectsConditionAndLimit(t *testing.T) {
	candidates := []questCandidate{
		{Quest: quests.Quest{ID: 1, Code: "napas"}, Conditions: []string{"stres_tinggi"}, Alpha: 1, Beta: 1},
		{Quest: quests.Quest{ID: 2, Code: "jalan"}, Conditions: []string{"fokus_drop"}, Alpha: 1, Beta: 1},
		{Quest: quests.Quest{ID: 3, Code: "tulis"}, Conditions: []string{"stres_tinggi"}, Alpha: 1, Beta: 1},
		{Quest: quests.Quest{ID: 4, Code: "syukur"}, Conditions: []string{"kondisi_baik"}, Alpha: 1, Beta: 1},
	}
	rng := rand.New(rand.NewSource(11))
	selected := rankQuestCandidates(candidates, []string{"stres_tinggi", "fokus_drop"}, rng, 3)
	if len(selected) != 3 {
		t.Fatalf("selected = %d, want 3", len(selected))
	}

	conditionCounts := map[int]int{}
	for _, item := range selected {
		switch item.Candidate.Quest.ID {
		case 1, 3:
			conditionCounts[1]++
		case 2:
			conditionCounts[2]++
		case 4:
			conditionCounts[4]++
		}
	}
	if conditionCounts[1] < 1 {
		t.Fatalf("stres_tinggi seharusnya mendapat slot, dapat %d", conditionCounts[1])
	}
	if conditionCounts[2] != 1 {
		t.Fatalf("fokus_drop seharusnya tepat satu slot, dapat %d", conditionCounts[2])
	}
}

func TestRankQuestCandidatesDeterministicSeed(t *testing.T) {
	candidates := []questCandidate{
		{Quest: quests.Quest{ID: 1}, Conditions: []string{"kondisi_baik"}, Alpha: 2, Beta: 1},
		{Quest: quests.Quest{ID: 2}, Conditions: []string{"kondisi_baik"}, Alpha: 1, Beta: 2},
		{Quest: quests.Quest{ID: 3}, Conditions: []string{"kondisi_baik"}, Alpha: 1, Beta: 1},
	}
	first := rankQuestCandidates(candidates, []string{"kondisi_baik"}, rand.New(rand.NewSource(99)), 3)
	second := rankQuestCandidates(candidates, []string{"kondisi_baik"}, rand.New(rand.NewSource(99)), 3)
	for i := range first {
		if first[i].Candidate.Quest.ID != second[i].Candidate.Quest.ID {
			t.Fatalf("urutan tidak deterministik: %v vs %v", first, second)
		}
	}
}

func TestQuestHelpers(t *testing.T) {
	if questTimeBucket(8) != quests.QuestTimeBucketPagi {
		t.Fatal("jam 8 harus pagi")
	}
	if questTimeBucket(14) != quests.QuestTimeBucketSiang {
		t.Fatal("jam 14 harus siang")
	}
	if questTimeBucket(22) != quests.QuestTimeBucketMalam {
		t.Fatal("jam 22 harus malam")
	}
	if questReward(quests.QuestLogStatusDone) != 1 {
		t.Fatal("reward done harus 1")
	}
	if questReward(quests.QuestLogStatusSkipped) != 0 {
		t.Fatal("reward skipped harus 0")
	}
}
