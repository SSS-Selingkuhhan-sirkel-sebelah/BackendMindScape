package services

import (
	"math"
	"time"

	"github.com/ehanz12/BackendMindScape/models/ml"
)

// Parameter forecast burnout. Semua nilai adalah pilihan rekayasa untuk data
// perilaku agregat, bukan ambang klinis.
const (
	forecastHorizon     = 7
	forecastWindowDays  = 35
	forecastMinLinear   = 7
	forecastMinSeasonal = 14
	forecastSeasonLen   = 7

	holtAlpha = 0.40
	holtBeta  = 0.15
	holtGamma = 0.20

	forecastMinResidual = 0.02
	forecastMaxMargin   = 0.35
	forecastRiskLow     = 0.33
	forecastRiskHigh    = 0.66
)

// forecastSample adalah satu titik beban harian yang sudah dinormalisasi 0–1.
type forecastSample struct {
	Date  time.Time
	Value float64
}

// ForecastPoint adalah satu titik prediksi beserta rentangnya.
type ForecastPoint struct {
	TargetDate time.Time
	Value      float64
	Lower      float64
	Upper      float64
}

// forecastComputation adalah hasil mesin forecast murni (tanpa database).
type forecastComputation struct {
	Method       ml.ForecastMethod
	Points       []ForecastPoint
	ResidualStd  float64
	BacktestMAE  *float64
	BacktestDays int
}

// computeForecastSeries memilih metode sesuai jumlah data dan menghasilkan
// proyeksi 7 hari. Data minimal 7 hari; Holt-Winters aditif dipakai bila ada
// minimal dua siklus mingguan (14 hari).
func computeForecastSeries(samples []forecastSample, horizon int) (*forecastComputation, bool) {
	if len(samples) < forecastMinLinear || horizon <= 0 {
		return nil, false
	}

	values := make([]float64, len(samples))
	for i, sample := range samples {
		values[i] = clampFloat(sample.Value, 0, 1)
	}

	method := ml.ForecastMethodLinear
	if len(values) >= forecastMinSeasonal {
		method = ml.ForecastMethodHoltWinters
	}

	valuesOut, residual := fitForecast(values, horizon, method)
	if len(valuesOut) != horizon {
		return nil, false
	}

	lastDate := samples[len(samples)-1].Date
	points := make([]ForecastPoint, 0, horizon)
	for i, value := range valuesOut {
		value = clampFloat(value, 0.01, 0.99)
		margin := 1.28 * math.Max(residual, forecastMinResidual) * math.Sqrt(float64(i+1))
		margin = math.Min(margin, forecastMaxMargin)
		points = append(points, ForecastPoint{
			TargetDate: lastDate.AddDate(0, 0, i+1),
			Value:      roundTo(value, 3),
			Lower:      roundTo(clampFloat(value-margin, 0, 1), 3),
			Upper:      roundTo(clampFloat(value+margin, 0, 1), 3),
		})
	}

	computation := &forecastComputation{
		Method:      method,
		Points:      points,
		ResidualStd: roundTo(residual, 4),
	}
	if mae, days, ok := backtestForecast(values, forecastHorizon, method); ok {
		computation.BacktestMAE = &mae
		computation.BacktestDays = days
	}
	return computation, true
}

// fitForecast menjalankan metode yang diminta dan mengembalikan proyeksi serta
// standar deviasi residual. Bila data tidak cukup untuk metode tersebut,
// metode linear dipakai sebagai fallback.
func fitForecast(values []float64, horizon int, method ml.ForecastMethod) ([]float64, float64) {
	if method == ml.ForecastMethodHoltWinters && len(values) >= forecastMinSeasonal {
		return holtWintersForecast(values, horizon)
	}
	return linearForecast(values, horizon)
}

// holtWintersForecast memakai Holt-Winters aditif dengan musim 7 hari.
// Seasonality penting karena ritme kerja biasanya berbeda antara hari kerja
// dan akhir pekan.
func holtWintersForecast(values []float64, horizon int) ([]float64, float64) {
	n := len(values)
	if n < forecastMinSeasonal {
		return linearForecast(values, horizon)
	}

	level := meanFloat(values[:forecastSeasonLen])
	nextMean := meanFloat(values[forecastSeasonLen : 2*forecastSeasonLen])
	trend := (nextMean - level) / float64(forecastSeasonLen)

	seasonal := make([]float64, forecastSeasonLen)
	for i := 0; i < forecastSeasonLen; i++ {
		seasonal[i] = values[i] - level
	}

	residuals := make([]float64, 0, n-forecastSeasonLen)
	for t := 0; t < n; t++ {
		seasonalIdx := t % forecastSeasonLen
		previousLevel := level
		previousTrend := trend
		previousSeasonal := seasonal[seasonalIdx]

		level = holtAlpha*(values[t]-previousSeasonal) + (1-holtAlpha)*(previousLevel+previousTrend)
		trend = holtBeta*(level-previousLevel) + (1-holtBeta)*previousTrend
		seasonal[seasonalIdx] = holtGamma*(values[t]-level) + (1-holtGamma)*previousSeasonal

		if t >= forecastSeasonLen {
			fitted := previousLevel + previousTrend + previousSeasonal
			residuals = append(residuals, values[t]-fitted)
		}
	}

	out := make([]float64, 0, horizon)
	for h := 1; h <= horizon; h++ {
		seasonalIdx := (n + h - 1) % forecastSeasonLen
		out = append(out, level+float64(h)*trend+seasonal[seasonalIdx])
	}
	return out, residualStdDev(residuals)
}

// linearForecast adalah fallback untuk data 7–13 hari.
func linearForecast(values []float64, horizon int) ([]float64, float64) {
	n := len(values)
	if n == 0 {
		return nil, forecastMinResidual
	}
	if n == 1 {
		out := make([]float64, horizon)
		for i := range out {
			out[i] = values[0]
		}
		return out, forecastMinResidual
	}

	meanX := float64(n-1) / 2
	meanY := meanFloat(values)
	var numerator, denominator float64
	for i, value := range values {
		x := float64(i)
		numerator += (x - meanX) * (value - meanY)
		denominator += (x - meanX) * (x - meanX)
	}
	slope := 0.0
	if denominator > 0 {
		slope = numerator / denominator
	}
	intercept := meanY - slope*meanX

	residuals := make([]float64, n)
	for i, value := range values {
		residuals[i] = value - (intercept + slope*float64(i))
	}

	out := make([]float64, 0, horizon)
	for h := 1; h <= horizon; h++ {
		out = append(out, intercept+slope*float64(n-1+h))
	}
	return out, residualStdDev(residuals)
}

// backtestForecast menghitung MAE pada horizon terakhir yang "disembunyikan",
// sesuai rencana evaluasi internal di PRD. Ini bukan validasi klinis.
func backtestForecast(values []float64, horizon int, method ml.ForecastMethod) (float64, int, bool) {
	if len(values) < horizon+forecastMinLinear {
		return 0, 0, false
	}
	train := values[:len(values)-horizon]
	actual := values[len(values)-horizon:]
	predicted, _ := fitForecast(train, horizon, method)
	if len(predicted) != len(actual) {
		return 0, 0, false
	}
	var total float64
	for i := range actual {
		total += math.Abs(actual[i] - predicted[i])
	}
	return roundTo(total/float64(len(actual)), 4), len(actual), true
}

func residualStdDev(residuals []float64) float64 {
	if len(residuals) == 0 {
		return forecastMinResidual
	}
	var sum float64
	for _, value := range residuals {
		sum += value * value
	}
	return math.Max(math.Sqrt(sum/float64(len(residuals))), forecastMinResidual)
}
