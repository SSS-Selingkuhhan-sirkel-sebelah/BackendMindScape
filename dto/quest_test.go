package dto

import "testing"

func TestQuestActionNormalization(t *testing.T) {
	cases := map[string]string{
		" mulai ": "started",
		"NANTI":   "later",
		"lewati":  "skipped",
		"Selesai": "done",
		"started": "started",
		"later":   "later",
		"skipped": "skipped",
		"done":    "done",
	}
	for input, want := range cases {
		req := QuestRespondRequest{Action: input}
		req.Normalize()
		if req.Action != want {
			t.Errorf("action %q = %q, want %q", input, req.Action, want)
		}
		if err := req.Validate(); err != nil {
			t.Errorf("action %q ditolak: %v", input, err)
		}
	}

	for _, input := range []string{"", "hapus", "mulai sekarang"} {
		req := QuestRespondRequest{Action: input}
		req.Normalize()
		if err := req.Validate(); err == nil {
			t.Errorf("action %q seharusnya ditolak", input)
		}
	}
}

func TestQuestFeedbackValidation(t *testing.T) {
	valid := QuestFeedbackRequest{
		QuestLogID: "c4b8f0a2-1d3e-4a55-9b6c-7d8e9f0a1b2c",
		Action:     "mulai",
	}
	valid.Normalize()
	if err := valid.Validate(); err != nil {
		t.Fatalf("feedback valid ditolak: %v", err)
	}

	invalid := QuestFeedbackRequest{QuestLogID: "bukan-uuid", Action: "selesai"}
	invalid.Normalize()
	if err := invalid.Validate(); err == nil {
		t.Fatal("quest_log_id invalid seharusnya ditolak")
	}
}
