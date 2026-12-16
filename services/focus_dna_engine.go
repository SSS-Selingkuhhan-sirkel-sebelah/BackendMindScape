package services

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/models/tasks"
)

// Parameter Focus DNA. Semua nilai adalah titik awal yang dapat dikalibrasi,
// bukan ambang klinis.
const (
	FocusDNADays          = 30
	FocusDNAMinActiveDays = 3
	focusDNAMinK          = 2
	focusDNAMaxK          = 4
	focusDNAMaxIterations = 60
	focusDNAFocusPerSigma = 20.0
	focusDNAClusterZCap   = 4.0
	focusDNAFocusZCap     = 2.0
	focusDNAMinWeight     = 0.30
)

const (
	focusDNAHeavyTitle  = "Deep work: tugas paling menantang"
	focusDNAMediumTitle = "Belajar atau kerja kreatif terstruktur"
	focusDNALightTitle  = "Admin & balas pesan"
	focusDNARestTitle   = "Review ringan / istirahat"
)

// focusDNAFeatureSpec menjelaskan satu dimensi profil jam. Bobot dipakai
// untuk skor fokus relatif, bukan untuk klaim klinis.
type focusDNAFeatureSpec struct {
	code   string
	weight float64
	invert bool
}

var focusDNAFeatureSpecs = []focusDNAFeatureSpec{
	{code: "typing_wpm", weight: 0.20},
	{code: "error_rate", weight: 0.25, invert: true},
	{code: "pause_ms_median", weight: 0.15, invert: true},
	{code: "tab_leave_count", weight: 0.20, invert: true},
	{code: "idle_ratio", weight: 0.10, invert: true},
	{code: "scroll_velocity", weight: 0.10, invert: true},
}

// focusDNAHourProfile adalah rata-rata sinyal pada satu jam lokal.
type focusDNAHourProfile struct {
	Hour     int16
	Features map[string]float64
	Present  map[string]bool
	Windows  int
}

// focusDNACluster adalah satu klaster jam hasil K-Means.
type focusDNACluster struct {
	Label           ml.FocusClusterLabel
	Hours           []int16
	AvgFocusScore   float64
	AvgFocusMinutes float64
	MemberCount     int
	WindowCount     int
	Features        map[string]float64
}

type focusDNAEngineResult struct {
	K            int
	Silhouette   float64
	Clusters     []focusDNACluster
	FeaturesUsed []string
}

type focusDNAFeatureStats struct {
	mean float64
	std  float64
}

// extractFocusDNAProfiles mengubah window menjadi profil per jam. Hanya fitur
// yang consent-nya masih aktif yang ikut dihitung.
func extractFocusDNAProfiles(windows []focus.FeatureWindow, mask consentMask) ([]focusDNAHourProfile, []focusDNAFeatureSpec) {
	allowed := make([]focusDNAFeatureSpec, 0, len(focusDNAFeatureSpecs))
	for _, spec := range focusDNAFeatureSpecs {
		if focusDNAFeatureAllowed(spec.code, mask) {
			allowed = append(allowed, spec)
		}
	}
	if len(allowed) == 0 {
		return nil, nil
	}

	type hourAgg struct {
		sums    map[string]float64
		counts  map[string]int
		windows int
	}
	byHour := make(map[int16]*hourAgg)
	for _, w := range windows {
		hour := w.HourOfDay
		if hour < 0 || hour > 23 {
			continue
		}
		agg := byHour[hour]
		if agg == nil {
			agg = &hourAgg{sums: map[string]float64{}, counts: map[string]int{}}
			byHour[hour] = agg
		}
		used := false
		for _, spec := range allowed {
			value, ok := focusDNAFeatureValue(w, spec.code)
			if !ok {
				continue
			}
			agg.sums[spec.code] += value
			agg.counts[spec.code]++
			used = true
		}
		if used {
			agg.windows++
		}
	}

	// Buang dimensi yang tidak punya nilai sama sekali.
	actual := make([]focusDNAFeatureSpec, 0, len(allowed))
	for _, spec := range allowed {
		hasValue := false
		for _, agg := range byHour {
			if agg.counts[spec.code] > 0 {
				hasValue = true
				break
			}
		}
		if hasValue {
			actual = append(actual, spec)
		}
	}
	if len(actual) == 0 {
		return nil, nil
	}

	profiles := make([]focusDNAHourProfile, 0, len(byHour))
	for hour, agg := range byHour {
		if agg.windows == 0 {
			continue
		}
		features := make(map[string]float64, len(actual))
		present := make(map[string]bool, len(actual))
		for _, spec := range actual {
			count := agg.counts[spec.code]
			if count == 0 {
				continue
			}
			features[spec.code] = agg.sums[spec.code] / float64(count)
			present[spec.code] = true
		}
		if len(features) == 0 {
			continue
		}
		profiles = append(profiles, focusDNAHourProfile{
			Hour:     hour,
			Features: features,
			Present:  present,
			Windows:  agg.windows,
		})
	}
	sort.Slice(profiles, func(i, j int) bool { return profiles[i].Hour < profiles[j].Hour })
	return profiles, actual
}

func focusDNAFeatureAllowed(code string, mask consentMask) bool {
	switch code {
	case "tab_leave_count":
		return mask.tab
	case "idle_ratio":
		return mask.idle
	case "scroll_velocity":
		return mask.scroll
	default:
		return true
	}
}

func focusDNAFeatureValue(w focus.FeatureWindow, code string) (float64, bool) {
	switch code {
	case "typing_wpm":
		if w.TypingWPM != nil {
			return *w.TypingWPM, true
		}
	case "error_rate":
		if w.ErrorRate != nil {
			return *w.ErrorRate, true
		}
	case "pause_ms_median":
		if w.PauseMsMedian != nil {
			return float64(*w.PauseMsMedian), true
		}
	case "tab_leave_count":
		return float64(w.TabLeaveCount), true
	case "idle_ratio":
		if w.IdleRatio != nil {
			return *w.IdleRatio, true
		}
	case "scroll_velocity":
		if w.ScrollVelocity != nil {
			return *w.ScrollVelocity, true
		}
	}
	return 0, false
}

// computeFocusDNAEngine menjalankan standardisasi fitur, K-Means, pemilihan k
// lewat silhouette, lalu memberi label klaster berdasarkan skor fokus.
func computeFocusDNAEngine(profiles []focusDNAHourProfile, specs []focusDNAFeatureSpec) *focusDNAEngineResult {
	if len(profiles) < focusDNAMinK || len(specs) == 0 {
		return nil
	}

	stats := buildFocusDNAFeatureStats(profiles, specs)
	vectors := buildFocusDNAVectors(profiles, specs, stats)
	if !hasFocusDNAVariation(vectors) {
		return nil
	}
	km := bestFocusDNAKMeans(vectors)
	if km == nil {
		return nil
	}
	scores := focusDNAScores(profiles, specs, stats)

	type bucket struct {
		hours    []int16
		windows  int
		scores   []float64
		features map[string][]float64
	}
	buckets := make([]bucket, km.K)
	for i := range buckets {
		buckets[i].features = map[string][]float64{}
	}
	for i, profile := range profiles {
		cluster := km.Assignments[i]
		if cluster < 0 || cluster >= km.K {
			continue
		}
		b := &buckets[cluster]
		b.hours = append(b.hours, profile.Hour)
		b.windows += profile.Windows
		b.scores = append(b.scores, scores[i])
		for code, value := range profile.Features {
			b.features[code] = append(b.features[code], value)
		}
	}

	clusters := make([]focusDNACluster, 0, km.K)
	for _, b := range buckets {
		if len(b.hours) == 0 {
			return nil
		}
		sort.Slice(b.hours, func(i, j int) bool { return b.hours[i] < b.hours[j] })
		avgScore := meanFloat(b.scores)
		features := make(map[string]float64, len(b.features))
		for code, values := range b.features {
			features[code] = meanFloat(values)
		}
		clusters = append(clusters, focusDNACluster{
			Hours:           b.hours,
			AvgFocusScore:   avgScore,
			AvgFocusMinutes: estimateFocusDuration(avgScore),
			MemberCount:     len(b.hours),
			WindowCount:     b.windows,
			Features:        features,
		})
	}
	if len(clusters) != km.K {
		return nil
	}

	// Urutkan dari fokus tertinggi agar label dan cluster_idx deterministik.
	sort.SliceStable(clusters, func(i, j int) bool {
		if math.Abs(clusters[i].AvgFocusScore-clusters[j].AvgFocusScore) > 1e-9 {
			return clusters[i].AvgFocusScore > clusters[j].AvgFocusScore
		}
		return clusters[i].Hours[0] < clusters[j].Hours[0]
	})
	for i := range clusters {
		switch {
		case i == 0:
			clusters[i].Label = ml.FocusClusterJamEmas
		case i == len(clusters)-1:
			clusters[i].Label = ml.FocusClusterLesu
		default:
			clusters[i].Label = ml.FocusClusterStabil
		}
	}

	featuresUsed := make([]string, 0, len(specs))
	for _, spec := range specs {
		featuresUsed = append(featuresUsed, spec.code)
	}
	return &focusDNAEngineResult{
		K:            km.K,
		Silhouette:   km.Silhouette,
		Clusters:     clusters,
		FeaturesUsed: featuresUsed,
	}
}

// hasFocusDNAVariation memastikan ada perbedaan nyata antar jam. Tanpanya,
// klaster hanya membagi titik identik dan label jam emas/lesu menyesatkan.
func hasFocusDNAVariation(vectors [][]float64) bool {
	if len(vectors) < 2 {
		return false
	}
	for i := 1; i < len(vectors); i++ {
		if squaredEuclidean(vectors[0], vectors[i]) > 1e-12 {
			return true
		}
	}
	return false
}

func buildFocusDNAFeatureStats(profiles []focusDNAHourProfile, specs []focusDNAFeatureSpec) map[string]focusDNAFeatureStats {
	stats := make(map[string]focusDNAFeatureStats, len(specs))
	for _, spec := range specs {
		values := make([]float64, 0, len(profiles))
		for _, profile := range profiles {
			if profile.Present[spec.code] {
				values = append(values, profile.Features[spec.code])
			}
		}
		if len(values) == 0 {
			stats[spec.code] = focusDNAFeatureStats{}
			continue
		}
		mean := meanFloat(values)
		variance := 0.0
		for _, value := range values {
			variance += (value - mean) * (value - mean)
		}
		variance /= float64(len(values))
		stats[spec.code] = focusDNAFeatureStats{mean: mean, std: math.Sqrt(variance)}
	}
	return stats
}

func buildFocusDNAVectors(profiles []focusDNAHourProfile, specs []focusDNAFeatureSpec, stats map[string]focusDNAFeatureStats) [][]float64 {
	vectors := make([][]float64, len(profiles))
	for i, profile := range profiles {
		vector := make([]float64, len(specs))
		for j, spec := range specs {
			if !profile.Present[spec.code] {
				continue
			}
			stat := stats[spec.code]
			if stat.std <= 1e-9 {
				continue
			}
			z := (profile.Features[spec.code] - stat.mean) / stat.std
			vector[j] = clampFloat(z, -focusDNAClusterZCap, focusDNAClusterZCap)
		}
		vectors[i] = vector
	}
	return vectors
}

// focusDNAScores memberi skor 0..100 relatif terhadap jam lain milik user.
// Skor 50 berarti sesuai rata-rata jam user, bukan norma populasi.
func focusDNAScores(profiles []focusDNAHourProfile, specs []focusDNAFeatureSpec, stats map[string]focusDNAFeatureStats) []float64 {
	scores := make([]float64, len(profiles))
	for i, profile := range profiles {
		weighted := 0.0
		totalWeight := 0.0
		for _, spec := range specs {
			if !profile.Present[spec.code] {
				continue
			}
			stat := stats[spec.code]
			if stat.std <= 1e-9 {
				continue
			}
			z := (profile.Features[spec.code] - stat.mean) / stat.std
			if spec.invert {
				z = -z
			}
			z = clampFloat(z, -focusDNAFocusZCap, focusDNAFocusZCap)
			weighted += z * spec.weight
			totalWeight += spec.weight
		}
		if totalWeight < focusDNAMinWeight {
			scores[i] = 50
			continue
		}
		scores[i] = clampFloat(50+focusDNAFocusPerSigma*(weighted/totalWeight), 0, 100)
	}
	return scores
}

func estimateFocusDuration(score float64) float64 {
	minutes := 20 + 0.35*score
	return roundToNearestFive(clampFloat(minutes, 20, 60))
}

func roundToNearestFive(value float64) float64 {
	return math.Round(value/5) * 5
}

// ---------------------------------------------------------------------------
// K-Means deterministik
// ---------------------------------------------------------------------------

type focusDNAKMeans struct {
	K           int
	Assignments []int
	Centroids   [][]float64
	Inertia     float64
	Silhouette  float64
}

func bestFocusDNAKMeans(points [][]float64) *focusDNAKMeans {
	n := len(points)
	if n < 2 {
		return nil
	}
	maxK := focusDNAMaxK
	if maxK > n-1 {
		maxK = n - 1
	}
	if maxK < focusDNAMinK {
		return nil
	}

	var best *focusDNAKMeans
	for k := focusDNAMinK; k <= maxK; k++ {
		result := bestKMeansForK(points, k)
		if result == nil {
			continue
		}
		result.Silhouette = silhouetteScore(points, result.Assignments, k)
		if best == nil ||
			result.Silhouette > best.Silhouette+1e-12 ||
			(math.Abs(result.Silhouette-best.Silhouette) <= 1e-12 && k < best.K) {
			best = result
		}
	}
	return best
}

// bestKMeansForK mencoba setiap titik sebagai seed awal (farthest-first),
// lalu memilih hasil dengan inertia terkecil. Deterministik tanpa RNG.
func bestKMeansForK(points [][]float64, k int) *focusDNAKMeans {
	n := len(points)
	if k < 1 || k > n {
		return nil
	}

	var best *focusDNAKMeans
	for seed := 0; seed < n; seed++ {
		initial := farthestFirstCentroids(points, k, seed)
		if len(initial) != k {
			continue
		}
		assignments, centroids := runLloyd(points, initial, k)
		inertia := inertiaFor(points, centroids, assignments)
		if best == nil || inertia < best.Inertia-1e-12 {
			best = &focusDNAKMeans{
				K:           k,
				Assignments: assignments,
				Centroids:   centroids,
				Inertia:     inertia,
			}
		}
	}
	return best
}

func farthestFirstCentroids(points [][]float64, k, seed int) [][]float64 {
	n := len(points)
	chosen := make([]int, 0, k)
	chosen = append(chosen, seed)

	for len(chosen) < k {
		bestIdx := -1
		bestDist := -1.0
		for i := 0; i < n; i++ {
			if containsIndex(chosen, i) {
				continue
			}
			minDist := math.Inf(1)
			for _, chosenIdx := range chosen {
				distance := squaredEuclidean(points[i], points[chosenIdx])
				if distance < minDist {
					minDist = distance
				}
			}
			if minDist > bestDist+1e-12 {
				bestDist = minDist
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}
		chosen = append(chosen, bestIdx)
	}

	centroids := make([][]float64, 0, len(chosen))
	for _, idx := range chosen {
		centroids = append(centroids, append([]float64(nil), points[idx]...))
	}
	return centroids
}

func runLloyd(points [][]float64, centroids [][]float64, k int) ([]int, [][]float64) {
	n := len(points)
	assignments := make([]int, n)
	for i := range assignments {
		assignments[i] = -1
	}

	for iteration := 0; iteration < focusDNAMaxIterations; iteration++ {
		changed := false
		for i := 0; i < n; i++ {
			bestCluster := 0
			bestDistance := euclidean(points[i], centroids[0])
			for c := 1; c < k; c++ {
				distance := euclidean(points[i], centroids[c])
				if distance < bestDistance-1e-12 {
					bestCluster = c
					bestDistance = distance
				}
			}
			if assignments[i] != bestCluster {
				assignments[i] = bestCluster
				changed = true
			}
		}

		centroids = centroidsFromAssignments(points, assignments, k)
		if !changed {
			break
		}
	}
	return assignments, centroids
}

// centroidsFromAssignments juga memperbaiki klaster kosong dengan memindahkan
// titik terjauh dari klaster yang masih punya lebih dari satu anggota.
func centroidsFromAssignments(points [][]float64, assignments []int, k int) [][]float64 {
	n := len(points)
	dimensions := len(points[0])
	counts := make([]int, k)
	sums := make([][]float64, k)
	for c := 0; c < k; c++ {
		sums[c] = make([]float64, dimensions)
	}
	for i := 0; i < n; i++ {
		cluster := assignments[i]
		if cluster < 0 || cluster >= k {
			continue
		}
		counts[cluster]++
		for d := 0; d < dimensions; d++ {
			sums[cluster][d] += points[i][d]
		}
	}

	for attempt := 0; attempt < k; attempt++ {
		empty := -1
		for c := 0; c < k; c++ {
			if counts[c] == 0 {
				empty = c
				break
			}
		}
		if empty < 0 {
			break
		}

		bestIdx := -1
		bestDistance := -1.0
		for i := 0; i < n; i++ {
			cluster := assignments[i]
			if cluster < 0 || cluster >= k || counts[cluster] <= 1 {
				continue
			}
			distance := 0.0
			for d := 0; d < dimensions; d++ {
				diff := points[i][d] - sums[cluster][d]/float64(counts[cluster])
				distance += diff * diff
			}
			if distance > bestDistance+1e-12 {
				bestDistance = distance
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}

		old := assignments[bestIdx]
		assignments[bestIdx] = empty
		counts[old]--
		counts[empty]++
		for d := 0; d < dimensions; d++ {
			sums[old][d] -= points[bestIdx][d]
			sums[empty][d] += points[bestIdx][d]
		}
	}

	centroids := make([][]float64, k)
	for c := 0; c < k; c++ {
		if counts[c] == 0 {
			centroids[c] = append([]float64(nil), points[c%n]...)
			continue
		}
		centroid := make([]float64, dimensions)
		for d := 0; d < dimensions; d++ {
			centroid[d] = sums[c][d] / float64(counts[c])
		}
		centroids[c] = centroid
	}
	return centroids
}

func inertiaFor(points [][]float64, centroids [][]float64, assignments []int) float64 {
	inertia := 0.0
	for i, point := range points {
		cluster := assignments[i]
		if cluster < 0 || cluster >= len(centroids) {
			continue
		}
		inertia += squaredEuclidean(point, centroids[cluster])
	}
	return inertia
}

// silhouetteScore mengikuti definisi standar; titik singleton dihitung 0.
func silhouetteScore(points [][]float64, assignments []int, k int) float64 {
	n := len(points)
	if n < 2 || k < 2 || k >= n {
		return 0
	}

	counts := make([]int, k)
	for _, cluster := range assignments {
		if cluster >= 0 && cluster < k {
			counts[cluster]++
		}
	}

	total := 0.0
	for i := 0; i < n; i++ {
		own := assignments[i]
		if own < 0 || own >= k || counts[own] <= 1 {
			continue
		}

		a := 0.0
		same := 0
		for j := 0; j < n; j++ {
			if i == j || assignments[j] != own {
				continue
			}
			a += euclidean(points[i], points[j])
			same++
		}
		if same == 0 {
			continue
		}
		a /= float64(same)

		b := math.Inf(1)
		for cluster := 0; cluster < k; cluster++ {
			if cluster == own || counts[cluster] == 0 {
				continue
			}
			sum := 0.0
			for j := 0; j < n; j++ {
				if assignments[j] == cluster {
					sum += euclidean(points[i], points[j])
				}
			}
			mean := sum / float64(counts[cluster])
			if mean < b {
				b = mean
			}
		}
		if math.IsInf(b, 1) {
			continue
		}

		denominator := math.Max(a, b)
		if denominator <= 1e-12 {
			continue
		}
		total += (b - a) / denominator
	}
	return total / float64(n)
}

func squaredEuclidean(a, b []float64) float64 {
	sum := 0.0
	for i := range a {
		diff := a[i] - b[i]
		sum += diff * diff
	}
	return sum
}

func euclidean(a, b []float64) float64 {
	return math.Sqrt(squaredEuclidean(a, b))
}

func containsIndex(values []int, want int) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Jadwal usulan
// ---------------------------------------------------------------------------

type focusDNAScheduleBlock struct {
	Start        string
	End          string
	TaskType     string
	Difficulty   string
	Title        string
	ClusterLabel ml.FocusClusterLabel
	Reason       string
}

type focusDNASchedule struct {
	ForDate time.Time
	Rule    string
	Note    string
	Blocks  []focusDNAScheduleBlock
}

func buildFocusDNASchedule(
	clusters []focusDNACluster,
	optimalMinutes int,
	now time.Time,
	loc *time.Location,
) *focusDNASchedule {
	if len(clusters) == 0 {
		return nil
	}
	if optimalMinutes <= 0 {
		optimalMinutes = 40
	}

	priority := map[ml.FocusClusterLabel]int{
		ml.FocusClusterJamEmas: 3,
		ml.FocusClusterStabil:  2,
		ml.FocusClusterLesu:    1,
	}
	hourLabel := make(map[int]ml.FocusClusterLabel)
	for _, cluster := range clusters {
		for _, hour := range cluster.Hours {
			h := int(hour)
			if existing, ok := hourLabel[h]; ok && priority[cluster.Label] <= priority[existing] {
				continue
			}
			hourLabel[h] = cluster.Label
		}
	}
	if len(hourLabel) == 0 {
		return nil
	}

	localNow := now.In(loc)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	goldenHours := hoursForLabel(clusters, ml.FocusClusterJamEmas)

	goldenRemaining := false
	for _, hour := range goldenHours {
		start := today.Add(time.Duration(hour) * time.Hour)
		if !start.Before(localNow) {
			goldenRemaining = true
			break
		}
	}

	date := today
	note := "Jadwal disusun dari sisa jam aktif hari ini dengan memprioritaskan tugas berat di jam emasmu."
	candidateHours := remainingHours(hourLabel, today, localNow)
	if !goldenRemaining {
		date = today.AddDate(0, 0, 1)
		candidateHours = allHours(hourLabel)
		note = "Jam emas hari ini sudah lewat; jadwal ini disusun untuk besok."
	}
	if len(candidateHours) == 0 {
		candidateHours = allHours(hourLabel)
	}
	if len(candidateHours) == 0 {
		return nil
	}

	heavyHour := -1
	for _, hour := range candidateHours {
		if hourLabel[hour] == ml.FocusClusterJamEmas && hour < 12 {
			heavyHour = hour
			break
		}
	}
	if heavyHour < 0 {
		for _, hour := range candidateHours {
			if hourLabel[hour] == ml.FocusClusterJamEmas {
				heavyHour = hour
				break
			}
		}
	}
	if heavyHour < 0 {
		for _, hour := range candidateHours {
			if hourLabel[hour] == ml.FocusClusterStabil {
				heavyHour = hour
				break
			}
		}
	}
	if heavyHour < 0 {
		heavyHour = candidateHours[0]
	}

	blocks := make([]focusDNAScheduleBlock, 0, len(candidateHours))
	for i, hour := range candidateHours {
		label := hourLabel[hour]
		taskType := ""
		difficulty := ""
		title := ""
		duration := optimalMinutes

		switch label {
		case ml.FocusClusterJamEmas:
			if hour == heavyHour {
				taskType = string(tasks.TaskTypeDeepWork)
				difficulty = string(tasks.TaskDifficultyBerat)
				title = focusDNAHeavyTitle
			} else {
				taskType = string(tasks.TaskTypeStudy)
				difficulty = string(tasks.TaskDifficultySedang)
				title = focusDNAMediumTitle
				if duration > 35 {
					duration = 35
				}
				if duration < 20 {
					duration = 20
				}
			}
		case ml.FocusClusterStabil:
			taskType = string(tasks.TaskTypeAdmin)
			difficulty = string(tasks.TaskDifficultyRingan)
			title = focusDNALightTitle
			duration = 20
		case ml.FocusClusterLesu:
			taskType = string(tasks.TaskTypeGeneral)
			difficulty = string(tasks.TaskDifficultyRingan)
			title = focusDNARestTitle
			duration = 15
		default:
			continue
		}

		if i+1 < len(candidateHours) {
			gap := (candidateHours[i+1] - hour) * 60
			if gap > 0 && duration > gap {
				duration = gap
			}
		}
		if duration < 10 {
			duration = 10
		}

		start := date.Add(time.Duration(hour) * time.Hour)
		end := start.Add(time.Duration(duration) * time.Minute)
		if i+1 < len(candidateHours) {
			next := date.Add(time.Duration(candidateHours[i+1]) * time.Hour)
			if end.After(next) {
				end = next
			}
		}

		reason := focusDNAScheduleReason(label, hour, heavyHour)
		blocks = append(blocks, focusDNAScheduleBlock{
			Start:        start.Format("15:04"),
			End:          end.Format("15:04"),
			TaskType:     taskType,
			Difficulty:   difficulty,
			Title:        title,
			ClusterLabel: label,
			Reason:       reason,
		})
		if len(blocks) >= 8 {
			break
		}
	}
	if len(blocks) == 0 {
		return nil
	}

	return &focusDNASchedule{
		ForDate: date,
		Rule:    focusDNAScheduleRuleText,
		Note:    note,
		Blocks:  blocks,
	}
}

const focusDNAScheduleRuleText = "Tugas berat diprioritaskan di jam emas pagi; tugas ringan ditempatkan di jam stabil atau lesu."

func focusDNAScheduleReason(label ml.FocusClusterLabel, hour, heavyHour int) string {
	switch label {
	case ml.FocusClusterJamEmas:
		if hour == heavyHour {
			if hour >= 12 {
				return fmt.Sprintf("%02d:00 adalah jam emasmu meski berada di siang. Tugas berat tetap ditempatkan di jam terbaik agar aturan berat pagi disesuaikan dengan ritme personal.", hour)
			}
			return fmt.Sprintf("%02d:00 termasuk jam emas dari profil %d hari terakhir; tugas berat diprioritaskan di sini.", hour, FocusDNADays)
		}
		return fmt.Sprintf("%02d:00 masih jam emas; dipakai untuk tugas sedang agar energi tidak habis.", hour)
	case ml.FocusClusterStabil:
		return fmt.Sprintf("%02d:00 berada di rentang stabil; cocok untuk tugas ringan.", hour)
	case ml.FocusClusterLesu:
		return fmt.Sprintf("%02d:00 cenderung lesu; dipakai untuk istirahat atau review ringan.", hour)
	default:
		return ""
	}
}

func hoursForLabel(clusters []focusDNACluster, label ml.FocusClusterLabel) []int16 {
	hours := make([]int16, 0)
	for _, cluster := range clusters {
		if cluster.Label == label {
			hours = append(hours, cluster.Hours...)
		}
	}
	sort.Slice(hours, func(i, j int) bool { return hours[i] < hours[j] })
	return hours
}

func allHours(hourLabel map[int]ml.FocusClusterLabel) []int {
	hours := make([]int, 0, len(hourLabel))
	for hour := range hourLabel {
		hours = append(hours, hour)
	}
	sort.Ints(hours)
	return hours
}

func remainingHours(hourLabel map[int]ml.FocusClusterLabel, date, now time.Time) []int {
	hours := make([]int, 0, len(hourLabel))
	for hour := range hourLabel {
		start := date.Add(time.Duration(hour) * time.Hour)
		if !start.Before(now) {
			hours = append(hours, hour)
		}
	}
	sort.Ints(hours)
	return hours
}
