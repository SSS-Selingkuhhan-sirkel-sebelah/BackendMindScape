package dto

import (
	"github.com/ehanz12/BackendMindScape/services"
)

// ForecastPointResponse adalah satu titik proyeksi 7 hari.
type ForecastPointResponse struct {
	TargetDate  string  `json:"target_date"`
	BurnoutRisk float64 `json:"burnout_risk"`
	RiskLower   float64 `json:"risk_lower"`
	RiskUpper   float64 `json:"risk_upper"`
}

// ForecastDriverResponse menjelaskan faktor pendorong proyeksi.
type ForecastDriverResponse struct {
	Factor    string   `json:"factor"`
	Label     string   `json:"label"`
	Direction string   `json:"direction"`
	Value     float64  `json:"value"`
	Delta     *float64 `json:"delta,omitempty"`
}

// ForecastFeedbackResponse merangkum data yang tersedia saat proyeksi belum
// bisa dibuat (bukan proyeksi sementara).
type ForecastFeedbackResponse struct {
	Code          string   `json:"code"`
	Title         string   `json:"title"`
	Message       string   `json:"message"`
	AvailableDays int      `json:"available_days"`
	Highlights    []string `json:"highlights"`
}

// ForecastSummaryResponse merangkum arah risiko 7 hari.
type ForecastSummaryResponse struct {
	AverageRisk float64 `json:"average_risk"`
	PeakRisk    float64 `json:"peak_risk"`
	PeakDate    string  `json:"peak_date"`
	Direction   string  `json:"direction"`
	RiskLevel   string  `json:"risk_level"`
}

// ForecastPreventionStepResponse adalah satu langkah pencegahan burnout.
type ForecastPreventionStepResponse struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

// ForecastResponse adalah payload GET /v1/forecast (F10).
type ForecastResponse struct {
	Status          string                           `json:"status"`
	GeneratedOn     string                           `json:"generated_on"`
	Method          string                           `json:"method,omitempty"`
	DataDays        int                              `json:"data_days"`
	DaysNeeded      int                              `json:"days_needed,omitempty"`
	HorizonDays     int                              `json:"horizon_days"`
	WindowDays      int                              `json:"window_days"`
	Summary         *ForecastSummaryResponse         `json:"summary,omitempty"`
	Feedback        *ForecastFeedbackResponse        `json:"feedback,omitempty"`
	Drivers         []ForecastDriverResponse         `json:"drivers"`
	PreventionSteps []ForecastPreventionStepResponse `json:"prevention_steps"`
	Forecast        []ForecastPointResponse          `json:"forecast"`
	ResidualStd     float64                          `json:"residual_std,omitempty"`
	BacktestMAE     *float64                         `json:"backtest_mae,omitempty"`
	BacktestDays    int                              `json:"backtest_days,omitempty"`
	Disclaimer      string                           `json:"disclaimer"`
}

// FromForecast memetakan hasil service ke response API.
func FromForecast(result *services.ForecastResult) ForecastResponse {
	out := ForecastResponse{
		Status:          result.Status,
		GeneratedOn:     result.GeneratedOn.Format("2006-01-02"),
		Method:          string(result.Method),
		DataDays:        result.DataDays,
		DaysNeeded:      result.DaysNeeded,
		HorizonDays:     result.HorizonDays,
		WindowDays:      result.WindowDays,
		Drivers:         make([]ForecastDriverResponse, 0, len(result.Drivers)),
		PreventionSteps: make([]ForecastPreventionStepResponse, 0, len(result.PreventionSteps)),
		Forecast:        make([]ForecastPointResponse, 0, len(result.Points)),
		ResidualStd:     result.ResidualStd,
		BacktestMAE:     result.BacktestMAE,
		BacktestDays:    result.BacktestDays,
		Disclaimer:      result.Disclaimer,
	}
	if result.Summary != nil {
		out.Summary = &ForecastSummaryResponse{
			AverageRisk: result.Summary.AverageRisk,
			PeakRisk:    result.Summary.PeakRisk,
			PeakDate:    result.Summary.PeakDate.Format("2006-01-02"),
			Direction:   result.Summary.Direction,
			RiskLevel:   result.Summary.RiskLevel,
		}
	}
	if result.Feedback != nil {
		highlights := result.Feedback.Highlights
		if highlights == nil {
			highlights = []string{}
		}
		out.Feedback = &ForecastFeedbackResponse{
			Code:          result.Feedback.Code,
			Title:         result.Feedback.Title,
			Message:       result.Feedback.Message,
			AvailableDays: result.Feedback.AvailableDays,
			Highlights:    highlights,
		}
	}
	for _, driver := range result.Drivers {
		out.Drivers = append(out.Drivers, ForecastDriverResponse{
			Factor:    driver.Factor,
			Label:     driver.Label,
			Direction: driver.Direction,
			Value:     driver.Value,
			Delta:     driver.Delta,
		})
	}
	for _, step := range result.PreventionSteps {
		out.PreventionSteps = append(out.PreventionSteps, ForecastPreventionStepResponse{
			ID:     step.ID,
			Title:  step.Title,
			Reason: step.Reason,
		})
	}
	for _, point := range result.Points {
		out.Forecast = append(out.Forecast, ForecastPointResponse{
			TargetDate:  point.TargetDate.Format("2006-01-02"),
			BurnoutRisk: point.Value,
			RiskLower:   point.Lower,
			RiskUpper:   point.Upper,
		})
	}
	return out
}
