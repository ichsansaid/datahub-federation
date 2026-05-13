package domain

import "time"

// TransformMode defines how the response should be structured for a tenant view.
type TransformMode string

const (
	// TransformFlatten returns the bundle response as-is without restructuring.
	TransformFlatten TransformMode = "flatten"
	// TransformTemplate restructures the response according to a ResponseTemplate.
	TransformTemplate TransformMode = "template"
)

// TenantView represents a tenant's configured view with response format and field restrictions.
type TenantView struct {
	ID               string
	TenantID         string
	Name             string
	ResponseFormat   TransformMode
	ResponseTemplate *ResponseTemplate
	RestrictedFields []string
	IsValid          bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// ResponseTemplate defines the hierarchical structure for template-based responses.
type ResponseTemplate struct {
	Root TemplateNode
}

// TemplateNode represents a node in the response template tree.
type TemplateNode struct {
	Entity   string
	JoinOn   []JoinKey
	Children []TemplateNode
}

// JoinKey defines how a child entity joins to its parent entity.
type JoinKey struct {
	ParentField string
	ChildField  string
}
