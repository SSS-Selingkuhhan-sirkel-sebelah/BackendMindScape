package dto

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ehanz12/BackendMindScape/services"
	"github.com/google/uuid"
)

func TestFromCoachChatMapsTicket(t *testing.T) {
	result := &services.CoachChatResult{
		ThreadID:  uuid.New(),
		Reply:     "Aku belum punya data aktivitas web.",
		Saran:     []string{"Isi data dulu."},
		CreatedAt: time.Now(),
		Ticket: &services.CoachChatTicket{
			Kind:      "data_query",
			Domains:   []string{"activity"},
			HandledBy: "template",
			Reason:    "data_unavailable",
		},
	}

	out := FromCoachChat(result)
	if out.Ticket == nil {
		t.Fatal("ticket harus dipetakan")
	}
	if out.Ticket.Kind != "data_query" || out.Ticket.HandledBy != "template" || out.Ticket.Reason != "data_unavailable" {
		t.Fatalf("ticket = %+v", out.Ticket)
	}
	if len(out.Ticket.Domains) != 1 || out.Ticket.Domains[0] != "activity" {
		t.Fatalf("domains = %v", out.Ticket.Domains)
	}

	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, want := range []string{`"ticket"`, `"handled_by":"template"`, `"domains":["activity"]`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("response chat tidak memuat %q: %s", want, raw)
		}
	}
	if strings.Contains(string(raw), "user_id") {
		t.Fatalf("response chat tidak boleh memuat user_id: %s", raw)
	}
}

func TestFromCoachChatTicketDomainsAlwaysArray(t *testing.T) {
	out := FromCoachChat(&services.CoachChatResult{
		ThreadID:  uuid.New(),
		CreatedAt: time.Now(),
		Ticket: &services.CoachChatTicket{
			Kind:      "off_topic",
			HandledBy: "template",
			Reason:    "off_topic",
		},
	})
	if out.Ticket == nil || out.Ticket.Domains == nil || len(out.Ticket.Domains) != 0 {
		t.Fatalf("domains harus array kosong, bukan null: %+v", out.Ticket)
	}
}
