package templates

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
)

func UUIDString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	b := u.Bytes
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func FormatTime(t pgtype.Timestamptz) string {
	if !t.Valid {
		return "-"
	}
	return t.Time.UTC().Format("2006-01-02 15:04 UTC")
}

func FormatBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
