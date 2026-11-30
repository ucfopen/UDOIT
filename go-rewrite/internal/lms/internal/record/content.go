package record

type Content struct {
	ID           int64
	CourseID     int64
	ExternalID   string
	ExternalData map[string]any
}

type HierarchyNode struct {
	CourseID         int64
	ExternalID       string
	ParentExternalID string
	Kind             string
	Title            string
	Position         int64
	ExternalData     map[string]any
}

type ResourceMembership struct {
	CourseID            int64
	ExternalID          string
	HierarchyExternalID string
	ResourceKind        string
	ResourceExternalID  string
	Position            int64
	ExternalData        map[string]any
}
