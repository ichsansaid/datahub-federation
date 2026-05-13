package domain

// TransformMode defines how the response should be structured.
type TransformMode string

const (
	// TransformFlatten returns the bundle response as-is without restructuring.
	TransformFlatten TransformMode = "flatten"
	// TransformTemplate restructures the response according to a ResponseTemplate.
	TransformTemplate TransformMode = "template"
)

// ViewConfig holds the configuration for a tenant's view.
type ViewConfig struct {
	ID               string
	TenantID         string
	Name             string
	ResponseFormat   TransformMode
	ResponseTemplate *ResponseTemplate
	RestrictedFields []string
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
