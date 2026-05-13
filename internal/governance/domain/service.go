package domain

import "time"

// ServiceInfo represents a registered API source service in the governance system.
type ServiceInfo struct {
	ID         string
	Name       string
	BaseURL    string
	RootPath   string
	Path       string
	Entities   []string
	CompatMode CompatibilityMode
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// ServiceEntity represents an entity served by a specific service.
type ServiceEntity struct {
	ServiceID  string
	EntityName string
}

// IntraServiceRelation represents a relationship between entities within the same service.
type IntraServiceRelation struct {
	ID              string
	ServiceID       string
	SourceEntity    string
	SourceField     string
	TargetEntity    string
	TargetField     string
	SchemaVersionID string
}

// CrossServiceRelation represents a relationship between entities across different services.
type CrossServiceRelation struct {
	ID              string    `json:"id"`
	SourceServiceID string    `json:"source_service_id"`
	SourceEntity    string    `json:"source_entity"`
	SourceField     string    `json:"source_field"`
	TargetServiceID string    `json:"target_service_id"`
	TargetEntity    string    `json:"target_entity"`
	TargetField     string    `json:"target_field"`
	CreatedAt       time.Time `json:"created_at"`
}

// RelationDecl is a convenience type for declaring relations during schema sync.
type RelationDecl struct {
	SourceEntity string
	SourceField  string
	TargetEntity string
	TargetField  string
}
