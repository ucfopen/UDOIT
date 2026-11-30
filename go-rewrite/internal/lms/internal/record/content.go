package record

type Content struct {
	ID           int64
	CourseID     int64
	ExternalID   string
	ExternalData map[string]any
}
