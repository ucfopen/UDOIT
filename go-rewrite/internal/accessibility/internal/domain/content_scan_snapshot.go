package domain

import "time"

// ContentScanSnapshot is accessibility-owned state used to decide whether
// content needs another scanner run and what the LMS can use to avoid fetching it.
type ContentScanSnapshot struct {
	ContentItemID int64
	ContentHash   string
	ProviderData  map[string]any
	LastScannedAt *time.Time
}
