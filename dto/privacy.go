package dto

import (
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
)

// DeleteDataConfirmation adalah frasa yang wajib dikirim untuk menghapus
// seluruh data. Tujuannya mencegah penghapusan tidak sengaja.
const DeleteDataConfirmation = "HAPUS"

// DeleteMyDataRequest adalah payload DELETE /v1/me/data.
type DeleteMyDataRequest struct {
	Confirm string `json:"confirm"`
}

func (r *DeleteMyDataRequest) Normalize() {
	r.Confirm = strings.ToUpper(strings.TrimSpace(r.Confirm))
}

func (r *DeleteMyDataRequest) Validate() error {
	v := utils.NewValidator()
	v.Required("confirm", r.Confirm)
	if r.Confirm != "" && r.Confirm != DeleteDataConfirmation {
		v.Add("confirm", "ketik HAPUS untuk mengonfirmasi penghapusan permanen")
	}
	return v.Err()
}

// DeleteMyDataResponse adalah konfirmasi bahwa akun dan seluruh data telah
// dihapus. Cookies sesi juga dihapus oleh handler.
type DeleteMyDataResponse struct {
	Deleted   bool      `json:"deleted"`
	DeletedAt time.Time `json:"deleted_at"`
	Message   string    `json:"message"`
}

// FromDeleteAllData memetakan hasil service ke response API.
func FromDeleteAllData(result *services.DeleteAllDataResult) DeleteMyDataResponse {
	return DeleteMyDataResponse{
		Deleted:   true,
		DeletedAt: result.DeletedAt.UTC(),
		Message:   "Akun dan seluruh data terkait telah dihapus permanen.",
	}
}
