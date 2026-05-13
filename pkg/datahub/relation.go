package datahub

import "fmt"

// Relate declares an intra-service relationship between two entity fields in the
// default registry. Both entities must be registered and both fields must exist
// (matched by JSON name) at invocation time.
func Relate(sourceEntity, sourceField, targetEntity, targetField string) error {
	return defaultRegistry.Relate(sourceEntity, sourceField, targetEntity, targetField)
}

// GetRelations returns all declared relations from the default registry.
func GetRelations() []RelationDecl {
	return defaultRegistry.GetRelations()
}

// Relate declares an intra-service relationship between two entity fields.
// It validates at invocation time that both referenced entities are registered
// and both referenced fields exist (matched by JSON name).
// Returns a descriptive error if validation fails.
func (r *Registry) Relate(sourceEntity, sourceField, targetEntity, targetField string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Validate source entity is registered
	sourceMeta, ok := r.entities[sourceEntity]
	if !ok {
		return fmt.Errorf("datahub: source entity %q is not registered", sourceEntity)
	}

	// Validate target entity is registered
	targetMeta, ok := r.entities[targetEntity]
	if !ok {
		return fmt.Errorf("datahub: target entity %q is not registered", targetEntity)
	}

	// Validate source field exists (by JSON name)
	if !hasField(sourceMeta, sourceField) {
		return fmt.Errorf("datahub: field %q does not exist in entity %q", sourceField, sourceEntity)
	}

	// Validate target field exists (by JSON name)
	if !hasField(targetMeta, targetField) {
		return fmt.Errorf("datahub: field %q does not exist in entity %q", targetField, targetEntity)
	}

	r.relations = append(r.relations, RelationDecl{
		SourceEntity: sourceEntity,
		SourceField:  sourceField,
		TargetEntity: targetEntity,
		TargetField:  targetField,
	})

	return nil
}

// GetRelations returns a copy of all declared relation declarations.
func (r *Registry) GetRelations() []RelationDecl {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]RelationDecl, len(r.relations))
	copy(result, r.relations)
	return result
}

// hasField checks if an entity has a field with the given JSON name.
func hasField(meta EntityMeta, jsonName string) bool {
	for _, f := range meta.Fields {
		if f.JSONName == jsonName {
			return true
		}
	}
	return false
}
