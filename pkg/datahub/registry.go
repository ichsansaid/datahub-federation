// Package datahub provides the Base Contract Library for DataHub Federation.
// It offers struct tags, entity registration, relation declaration, and schema
// generation utilities for API Sources participating in the federation.
package datahub

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
)

// EntityMeta holds metadata about a registered entity.
type EntityMeta struct {
	Name       string
	Fields     []FieldMeta
	StructType reflect.Type
}

// FieldMeta holds metadata about a single field within an entity.
type FieldMeta struct {
	GoName   string
	JSONName string
	GoType   string
	IsID     bool
}

// RelationDecl represents a declared relationship between two entity fields.
type RelationDecl struct {
	SourceEntity string
	SourceField  string
	TargetEntity string
	TargetField  string
}

// Registry stores entity metadata and relation declarations.
type Registry struct {
	mu        sync.RWMutex
	entities  map[string]EntityMeta
	relations []RelationDecl
}

// NewRegistry creates a new empty Registry.
func NewRegistry() *Registry {
	return &Registry{
		entities:  make(map[string]EntityMeta),
		relations: []RelationDecl{},
	}
}

// defaultRegistry is the package-level singleton registry.
var defaultRegistry = NewRegistry()

// Register registers an entity with the given name and struct instance in the
// default registry. It parses `datahub` and `json` struct tags to extract field
// metadata. Multiple fields may be marked as `datahub:"id"` to form composite keys.
func Register(entityName string, structInstance interface{}) error {
	return defaultRegistry.Register(entityName, structInstance)
}

// GetEntity retrieves entity metadata by name from the default registry.
func GetEntity(name string) (EntityMeta, bool) {
	return defaultRegistry.GetEntity(name)
}

// GetEntities returns all registered entities from the default registry.
func GetEntities() map[string]EntityMeta {
	return defaultRegistry.GetEntities()
}

// ResetRegistry clears the default registry. Useful for testing.
func ResetRegistry() {
	defaultRegistry.mu.Lock()
	defer defaultRegistry.mu.Unlock()
	defaultRegistry.entities = make(map[string]EntityMeta)
	defaultRegistry.relations = []RelationDecl{}
}

// Register registers an entity with the given name and struct instance.
// It parses `datahub` and `json` struct tags to extract field metadata.
// Returns an error if entityName is empty, structInstance is nil, or not a struct.
func (r *Registry) Register(entityName string, structInstance interface{}) error {
	if entityName == "" {
		return fmt.Errorf("datahub: entity name must not be empty")
	}
	if structInstance == nil {
		return fmt.Errorf("datahub: struct instance must not be nil")
	}

	t := reflect.TypeOf(structInstance)
	// Dereference pointer if needed
	for t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return fmt.Errorf("datahub: expected struct or pointer to struct, got %s", t.Kind())
	}

	fields := parseStructFields(t)

	// Validate ID naming convention: all ID fields must follow {entity_name}_id pattern (Req 11.13)
	if err := validateIDNaming(fields); err != nil {
		return err
	}

	meta := EntityMeta{
		Name:       entityName,
		Fields:     fields,
		StructType: t,
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.entities[entityName] = meta

	return nil
}

// GetEntity retrieves entity metadata by name.
func (r *Registry) GetEntity(name string) (EntityMeta, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	meta, ok := r.entities[name]
	return meta, ok
}

// GetEntities returns a copy of all registered entities.
func (r *Registry) GetEntities() map[string]EntityMeta {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make(map[string]EntityMeta, len(r.entities))
	for k, v := range r.entities {
		result[k] = v
	}
	return result
}

// RegisterMeta registers an entity using pre-built metadata directly.
// This is useful for testing scenarios where dynamic struct creation is not feasible.
func (r *Registry) RegisterMeta(meta EntityMeta) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entities[meta.Name] = meta
}

// parseStructFields extracts FieldMeta from a struct type, including embedded structs.
func parseStructFields(t reflect.Type) []FieldMeta {
	var fields []FieldMeta

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)

		// Handle embedded (anonymous) structs recursively
		if field.Anonymous {
			embeddedType := field.Type
			for embeddedType.Kind() == reflect.Ptr {
				embeddedType = embeddedType.Elem()
			}
			if embeddedType.Kind() == reflect.Struct {
				fields = append(fields, parseStructFields(embeddedType)...)
				continue
			}
		}

		// Only process exported fields
		if !field.IsExported() {
			continue
		}

		// Check datahub tag
		datahubTag := field.Tag.Get("datahub")
		if datahubTag == "" || datahubTag == "-" {
			continue
		}

		isID := false
		tagParts := strings.Split(datahubTag, ",")
		for _, part := range tagParts {
			part = strings.TrimSpace(part)
			if part == "id" {
				isID = true
			}
		}

		// Determine canonical JSON name (Req 11.12)
		jsonName := resolveJSONName(field)

		// Determine Go type string
		goType := field.Type.String()

		fields = append(fields, FieldMeta{
			GoName:   field.Name,
			JSONName: jsonName,
			GoType:   goType,
			IsID:     isID,
		})
	}

	return fields
}

// resolveJSONName returns the JSON tag name for a field, falling back to the
// Go field name if no json tag is present.
func resolveJSONName(field reflect.StructField) string {
	jsonTag := field.Tag.Get("json")
	if jsonTag == "" || jsonTag == "-" {
		return field.Name
	}
	// JSON tag may contain options like "name,omitempty"
	parts := strings.Split(jsonTag, ",")
	name := strings.TrimSpace(parts[0])
	if name == "" {
		return field.Name
	}
	return name
}

// validateIDNaming checks that all ID fields follow the snake_case {entity_name}_id
// pattern as required by Req 11.13.
func validateIDNaming(fields []FieldMeta) error {
	for _, f := range fields {
		if f.IsID {
			if !strings.HasSuffix(f.JSONName, "_id") {
				return fmt.Errorf(
					"datahub: ID field %q has JSON name %q which does not follow the required snake_case pattern ending with '_id' (e.g., 'merchant_id')",
					f.GoName, f.JSONName,
				)
			}
		}
	}
	return nil
}
