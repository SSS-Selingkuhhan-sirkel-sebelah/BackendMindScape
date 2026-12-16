package handlers

import (
	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/dto"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/gofiber/fiber/v2"
)

// DemoHandler menangani endpoint demo mode.
type DemoHandler struct {
	svc *services.DemoService
	cfg *config.Config
}

func NewDemoHandler(svc *services.DemoService, cfg *config.Config) *DemoHandler {
	return &DemoHandler{svc: svc, cfg: cfg}
}

// Start menangani POST /v1/demo/start.
// Body opsional: {"timezone":"Asia/Jakarta"}.
func (h *DemoHandler) Start(c *fiber.Ctx) error {
	var req dto.DemoStartRequest
	if len(c.Body()) > 0 {
		if err := parseBody(c, &req); err != nil {
			return respondError(c, err)
		}
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		return respondError(c, err)
	}

	result, err := h.svc.Start(c.UserContext(), services.DemoStartInput{
		Timezone:  req.Timezone,
		UserAgent: c.Get(fiber.HeaderUserAgent),
	})
	if err != nil {
		return respondError(c, err)
	}

	setAuthCookies(c, h.cfg, result.Pair)

	demoInfo := dto.DemoInfoResponse{
		Synthetic:         true,
		Notice:            "Data demo bersifat sintetis untuk keperluan demonstrasi, bukan diagnosis klinis.",
		ExpiresAt:         *result.User.DemoExpiresAt,
		Days:              result.Stats.Days,
		Checkins:          result.Stats.Checkins,
		FeatureWindows:    result.Stats.FeatureWindows,
		DailySummaries:    result.Stats.DailySummaries,
		FeatureBaselines:  result.Stats.FeatureBaselines,
		FocusClusters:     result.Stats.FocusClusters,
		Forecasts:         result.Stats.Forecasts,
		QuestLogs:         result.Stats.QuestLogs,
		ActivitySessions:  result.Stats.ActivitySessions,
		ActivityHourly:    result.Stats.ActivityHourly,
		Consents:          result.Stats.Consents,
		BaselineReady:     result.Stats.BaselineReady,
		LatestStressScore: result.Stats.LatestStressScore,
		LatestFocusScore:  result.Stats.LatestFocusScore,
		Episodes:          make([]dto.DemoEpisodeResponse, 0, len(result.Stats.Episodes)),
	}
	for _, e := range result.Stats.Episodes {
		demoInfo.Episodes = append(demoInfo.Episodes, dto.DemoEpisodeResponse{
			Condition: e.Condition,
			StartDate: e.StartDate,
			EndDate:   e.EndDate,
			Note:      e.Note,
		})
	}

	return utils.Created(c, dto.DemoStartResponse{
		User:             dto.FromUser(result.User),
		AccessExpiresAt:  result.Pair.AccessExpiresAt,
		RefreshExpiresAt: result.Pair.RefreshExpiresAt,
		Demo:             demoInfo,
	})
}
