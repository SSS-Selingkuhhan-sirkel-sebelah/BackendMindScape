package dto

import "testing"

func TestDeleteMyDataRequestValidate(t *testing.T) {
	for _, raw := range []string{"HAPUS", "hapus", "  Hapus  "} {
		req := DeleteMyDataRequest{Confirm: raw}
		req.Normalize()
		if req.Confirm != DeleteDataConfirmation {
			t.Fatalf("confirm %q ternormalisasi menjadi %q", raw, req.Confirm)
		}
		if err := req.Validate(); err != nil {
			t.Fatalf("konfirmasi %q ditolak: %v", raw, err)
		}
	}

	for _, raw := range []string{"", "YA", "DELETE", "HAPUS SEMUA"} {
		req := DeleteMyDataRequest{Confirm: raw}
		req.Normalize()
		if err := req.Validate(); err == nil {
			t.Errorf("konfirmasi %q seharusnya ditolak", raw)
		}
	}
}
