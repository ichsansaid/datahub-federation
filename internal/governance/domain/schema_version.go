package domain

import "time"

// CompatibilityMode defines how schema changes are validated against previous versions.
type CompatibilityMode string

const (
	// CompatBackward rejects schemas that remove existing fields or change field types.
	CompatBackward CompatibilityMode = "BACKWARD"
	// CompatForward rejects schemas that add required (ID) fields.
	CompatForward CompatibilityMode = "FORWARD"
	// CompatFull enforces both BACKWARD and FORWARD rules.
	CompatFull CompatibilityMode = "FULL"
	// CompatNone accepts any schema change without validation.
	CompatNone CompatibilityMode = "NONE"
)

// SchemaVersion represents a versioned snapshot of a service's schema.
type SchemaVersion struct {
	ID          string
	ServiceName string
	Version     int
	Schema      SchemaMetadata
	Changes     []SchemaChange
	CreatedAt   time.Time
}

// SchemaMetadata holds the full schema definition for a service.
type SchemaMetadata struct {
	Entities  []EntitySchema
	Relations []StoredRelation
}

// EntitySchema describes a single entity within a service schema.
type EntitySchema struct {
	Name   string
	Fields []FieldSchema
}

// FieldSchema describes a single field within an entity.
type FieldSchema struct {
	Name string
	Type string
	IsID bool
}

// SchemaChange represents a single difference between two schema versions.
type SchemaChange struct {
	Type     string // "added", "removed", "type_changed"
	Entity   string
	Field    string
	OldValue string
	NewValue string
}

// SchemaVersionWithCompat extends SchemaVersion with the compatibility mode.
type SchemaVersionWithCompat struct {
	ID                string
	ServiceName       string
	Version           int
	Schema            SchemaMetadata
	Changes           []SchemaChange
	CompatibilityMode CompatibilityMode
	CreatedAt         time.Time
}

// StoredRelation represents a persisted intra-service relation declaration.
type StoredRelation struct {
	SourceEntity string
	SourceField  string
	TargetEntity string
	TargetField  string
}
