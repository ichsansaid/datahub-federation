package domain

import "fmt"

// DiffSchemas compares two schema versions and returns the list of changes.
func DiffSchemas(oldSchema, newSchema SchemaMetadata) []SchemaChange {
	var changes []SchemaChange

	oldEntities := make(map[string]EntitySchema)
	for _, e := range oldSchema.Entities {
		oldEntities[e.Name] = e
	}

	newEntities := make(map[string]EntitySchema)
	for _, e := range newSchema.Entities {
		newEntities[e.Name] = e
	}

	// Check for removed entities and field changes in existing entities.
	for name, oldEntity := range oldEntities {
		newEntity, exists := newEntities[name]
		if !exists {
			// All fields in the removed entity are considered removed.
			for _, f := range oldEntity.Fields {
				changes = append(changes, SchemaChange{
					Type:     "removed",
					Entity:   name,
					Field:    f.Name,
					OldValue: f.Type,
					NewValue: "",
				})
			}
			continue
		}

		// Compare fields within the entity.
		oldFields := make(map[string]FieldSchema)
		for _, f := range oldEntity.Fields {
			oldFields[f.Name] = f
		}

		newFields := make(map[string]FieldSchema)
		for _, f := range newEntity.Fields {
			newFields[f.Name] = f
		}

		// Removed fields.
		for fieldName, oldField := range oldFields {
			if _, exists := newFields[fieldName]; !exists {
				changes = append(changes, SchemaChange{
					Type:     "removed",
					Entity:   name,
					Field:    fieldName,
					OldValue: oldField.Type,
					NewValue: "",
				})
			}
		}

		// Added fields.
		for fieldName, newField := range newFields {
			if _, exists := oldFields[fieldName]; !exists {
				changes = append(changes, SchemaChange{
					Type:     "added",
					Entity:   name,
					Field:    fieldName,
					OldValue: "",
					NewValue: newField.Type,
				})
			}
		}

		// Type changes.
		for fieldName, newField := range newFields {
			if oldField, exists := oldFields[fieldName]; exists {
				if oldField.Type != newField.Type {
					changes = append(changes, SchemaChange{
						Type:     "type_changed",
						Entity:   name,
						Field:    fieldName,
						OldValue: oldField.Type,
						NewValue: newField.Type,
					})
				}
			}
		}
	}

	// Check for added entities (all fields are new).
	for name, newEntity := range newEntities {
		if _, exists := oldEntities[name]; !exists {
			for _, f := range newEntity.Fields {
				changes = append(changes, SchemaChange{
					Type:     "added",
					Entity:   name,
					Field:    f.Name,
					OldValue: "",
					NewValue: f.Type,
				})
			}
		}
	}

	return changes
}

// CheckCompatibility validates schema changes against the specified compatibility mode.
// It returns the list of changes and an error if the changes violate the mode.
func CheckCompatibility(mode CompatibilityMode, oldSchema, newSchema SchemaMetadata) ([]SchemaChange, error) {
	changes := DiffSchemas(oldSchema, newSchema)

	if mode == CompatNone {
		return changes, nil
	}

	var violations []SchemaChange

	switch mode {
	case CompatBackward:
		violations = checkBackward(changes)
	case CompatForward:
		violations = checkForward(changes, newSchema)
	case CompatFull:
		backwardViolations := checkBackward(changes)
		forwardViolations := checkForward(changes, newSchema)
		violations = append(backwardViolations, forwardViolations...)
	}

	if len(violations) > 0 {
		return changes, &CompatibilityError{
			Mode:       mode,
			Violations: violations,
		}
	}

	return changes, nil
}

// checkBackward returns violations for BACKWARD compatibility:
// rejects removed fields and type changes.
func checkBackward(changes []SchemaChange) []SchemaChange {
	var violations []SchemaChange
	for _, c := range changes {
		if c.Type == "removed" || c.Type == "type_changed" {
			violations = append(violations, c)
		}
	}
	return violations
}

// checkForward returns violations for FORWARD compatibility:
// rejects added fields that are marked as ID (required fields without defaults).
func checkForward(changes []SchemaChange, newSchema SchemaMetadata) []SchemaChange {
	// Build a lookup of ID fields in the new schema.
	idFields := make(map[string]map[string]bool)
	for _, entity := range newSchema.Entities {
		fieldMap := make(map[string]bool)
		for _, f := range entity.Fields {
			if f.IsID {
				fieldMap[f.Name] = true
			}
		}
		idFields[entity.Name] = fieldMap
	}

	var violations []SchemaChange
	for _, c := range changes {
		if c.Type == "added" {
			if entityIDs, ok := idFields[c.Entity]; ok {
				if entityIDs[c.Field] {
					violations = append(violations, c)
				}
			}
		}
	}
	return violations
}

// CompatibilityError is returned when schema changes violate the compatibility mode.
type CompatibilityError struct {
	Mode       CompatibilityMode
	Violations []SchemaChange
}

func (e *CompatibilityError) Error() string {
	msg := fmt.Sprintf("schema incompatible with mode %s: %d violation(s)", e.Mode, len(e.Violations))
	for _, v := range e.Violations {
		switch v.Type {
		case "removed":
			msg += fmt.Sprintf("; field %s.%s was removed", v.Entity, v.Field)
		case "type_changed":
			msg += fmt.Sprintf("; field %s.%s type changed from %s to %s", v.Entity, v.Field, v.OldValue, v.NewValue)
		case "added":
			msg += fmt.Sprintf("; required field %s.%s was added without default", v.Entity, v.Field)
		}
	}
	return msg
}
