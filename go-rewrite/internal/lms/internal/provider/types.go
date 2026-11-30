package provider

import "time"

type Course struct {
	ID           int64
	ExternalID   string
	ExternalData map[string]any
}

type ContentItem struct {
	ID           int64
	ExternalID   string
	ExternalData map[string]any
	Snapshot     map[string]any
}

type ContentSnapshot struct {
	// ContentItems must contain the complete course content listing. Synchronization
	// treats omitted persisted items as deleted after GetContent succeeds.
	ContentItems        []Content
	Files               []File
	HierarchyNodes      []HierarchyNode
	ResourceMemberships []ResourceMembership
}

type Content struct {
	ExternalID   string
	ExternalData map[string]any
	HTML         string
	HTMLFetched  bool
	Snapshot     map[string]any
}

type File struct {
	FileName     string
	FileType     string
	UpdatedAt    time.Time
	FileSize     int64
	DownloadURL  string
	ExternalID   string
	ExternalData map[string]any
}

// HierarchyNode represents a provider-neutral container such as a module or folder.
// ParentExternalID is empty for a root node. ExternalData may retain provider-specific
// identifiers needed when operating on the container.
type HierarchyNode struct {
	ExternalID       string
	ParentExternalID string
	Kind             string
	Title            string
	Position         int64
	ExternalData     map[string]any
}

// ResourceMembership links a content item or file to a hierarchy node. A resource may
// have multiple memberships, and ExternalData may retain placement-specific details
// needed by the provider when replacing or otherwise operating on that placement.
type ResourceMembership struct {
	ExternalID          string
	HierarchyExternalID string
	ResourceKind        string
	ResourceExternalID  string
	Position            int64
	ExternalData        map[string]any
}

type Reference struct {
	ContentExternalID string
	Kind              string
	TagName           string
	Attribute         string
	Value             string
	XPath             string
}

type ResolvedReference struct {
	ContentExternalID string
	FileExternalID    string
	XPath             string
}

type UploadTarget struct {
	Method    string
	URL       string
	Fields    map[string]string
	Headers   map[string]string
	ExpiresAt time.Time
}

type UploadedFile struct {
	FileName     string
	FileType     string
	UpdatedAt    time.Time
	FileSize     int64
	DownloadURL  string
	ExternalID   string
	ExternalData map[string]any
}

type AuthChallenge struct {
	Kind        string
	RedirectURL string
}
