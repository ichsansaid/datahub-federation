package domain

// EntitySchema describes an entity's schema for validation purposes.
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
