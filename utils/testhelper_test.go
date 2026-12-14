package utils

import (
	"encoding/json"
	"io"
)

// decodeJSON adalah helper test untuk membaca body JSON.
func decodeJSON(r io.Reader, out any) error {
	return json.NewDecoder(r).Decode(out)
}
