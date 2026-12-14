package ml

import (
	"database/sql/driver"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// Int16Array memetakan kolom PostgreSQL bertipe SMALLINT[] (mis. focus_clusters.peak_hours).
// Driver yang dipakai project ini adalah pgx (lewat GORM postgres), sehingga
// nilai ditulis sebagai []int16 hasil konversi tipe dan dibaca lewat Scan di bawah.
type Int16Array []int16

// Scan mendukung format text ("{1,2,3}") maupun binary (dikirim pgx secara default).
func (a *Int16Array) Scan(src any) error {
	if src == nil {
		*a = nil
		return nil
	}

	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("Int16Array: tipe sumber tidak didukung %T", src)
	}

	// Format binary array PostgreSQL: ndim(int32) hasNull(int32) oid(int32) [dim,lb]... elemen
	if len(raw) >= 12 && !(len(raw) > 0 && raw[0] == '{') {
		return a.scanBinary(raw)
	}
	return a.scanText(string(raw))
}

func (a *Int16Array) scanText(s string) error {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "{")
	s = strings.TrimSuffix(s, "}")
	if s == "" {
		*a = Int16Array{}
		return nil
	}

	parts := strings.Split(s, ",")
	out := make(Int16Array, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 16)
		if err != nil {
			return fmt.Errorf("Int16Array: gagal parse %q: %w", p, err)
		}
		out = append(out, int16(n))
	}
	*a = out
	return nil
}

func (a *Int16Array) scanBinary(raw []byte) error {
	ndim := int(int32(binary.BigEndian.Uint32(raw[0:4])))
	if ndim == 0 {
		*a = Int16Array{}
		return nil
	}
	if ndim != 1 {
		return fmt.Errorf("Int16Array: hanya mendukung array 1 dimensi, dapat %d", ndim)
	}

	length := int(int32(binary.BigEndian.Uint32(raw[12:16])))
	data := raw[20:]
	if len(data) < length*2 {
		return fmt.Errorf("Int16Array: panjang data binary tidak sesuai")
	}

	out := make(Int16Array, length)
	for i := 0; i < length; i++ {
		out[i] = int16(binary.BigEndian.Uint16(data[i*2:]))
	}
	*a = out
	return nil
}

// Value menulis array sebagai literal PostgreSQL ("{1,2,3}").
func (a Int16Array) Value() (driver.Value, error) {
	if a == nil {
		return nil, nil
	}
	parts := make([]string, len(a))
	for i, v := range a {
		parts[i] = strconv.FormatInt(int64(v), 10)
	}
	return "{" + strings.Join(parts, ",") + "}", nil
}
