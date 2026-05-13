package domain

import (
	"testing"
)

func TestDiffSchemas_AddedField(t *testing.T) {
	old := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
			}},
		},
	}
	new := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
				{Name: "email", Type: "string", IsID: false},
			}},
		},
	}

	changes := DiffSchemas(old, new)
	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if changes[0].Type != "added" || changes[0].Field != "email" {
		t.Errorf("expected added email, got %+v", changes[0])
	}
}

func TestDiffSchemas_RemovedField(t *testing.T) {
	old := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
				{Name: "name", Type: "string", IsID: false},
			}},
		},
	}
	new := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
			}},
		},
	}

	changes := DiffSchemas(old, new)
	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if changes[0].Type != "removed" || changes[0].Field != "name" {
		t.Errorf("expected removed name, got %+v", changes[0])
	}
}

func TestDiffSchemas_TypeChanged(t *testing.T) {
	old := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "order", Fields: []FieldSchema{
				{Name: "amount", Type: "int", IsID: false},
			}},
		},
	}
	new := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "order", Fields: []FieldSchema{
				{Name: "amount", Type: "float", IsID: false},
			}},
		},
	}

	changes := DiffSchemas(old, new)
	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if changes[0].Type != "type_changed" {
		t.Errorf("expected type_changed, got %+v", changes[0])
	}
	if changes[0].OldValue != "int" || changes[0].NewValue != "float" {
		t.Errorf("expected int->float, got %s->%s", changes[0].OldValue, changes[0].NewValue)
	}
}

func TestCheckCompatibility_BackwardRejectsRemoval(t *testing.T) {
	old := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
				{Name: "name", Type: "string", IsID: false},
			}},
		},
	}
	new := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
			}},
		},
	}

	_, err := CheckCompatibility(CompatBackward, old, new)
	if err == nil {
		t.Fatal("expected error for backward incompatible change")
	}
	compErr, ok := err.(*CompatibilityError)
	if !ok {
		t.Fatalf("expected CompatibilityError, got %T", err)
	}
	if len(compErr.Violations) != 1 {
		t.Errorf("expected 1 violation, got %d", len(compErr.Violations))
	}
}

func TestCheckCompatibility_BackwardRejectsTypeChange(t *testing.T) {
	old := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "order", Fields: []FieldSchema{
				{Name: "amount", Type: "int", IsID: false},
			}},
		},
	}
	new := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "order", Fields: []FieldSchema{
				{Name: "amount", Type: "float", IsID: false},
			}},
		},
	}

	_, err := CheckCompatibility(CompatBackward, old, new)
	if err == nil {
		t.Fatal("expected error for type change in backward mode")
	}
}

func TestCheckCompatibility_BackwardAllowsAddition(t *testing.T) {
	old := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
			}},
		},
	}
	new := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
				{Name: "email", Type: "string", IsID: false},
			}},
		},
	}

	_, err := CheckCompatibility(CompatBackward, old, new)
	if err != nil {
		t.Fatalf("backward mode should allow adding non-ID fields, got: %v", err)
	}
}

func TestCheckCompatibility_ForwardRejectsAddedIDField(t *testing.T) {
	old := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
			}},
		},
	}
	new := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
				{Name: "tenant_id", Type: "string", IsID: true},
			}},
		},
	}

	_, err := CheckCompatibility(CompatForward, old, new)
	if err == nil {
		t.Fatal("expected error for adding ID field in forward mode")
	}
}

func TestCheckCompatibility_ForwardAllowsNonIDAddition(t *testing.T) {
	old := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
			}},
		},
	}
	new := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
				{Name: "email", Type: "string", IsID: false},
			}},
		},
	}

	_, err := CheckCompatibility(CompatForward, old, new)
	if err != nil {
		t.Fatalf("forward mode should allow adding non-ID fields, got: %v", err)
	}
}

func TestCheckCompatibility_FullRejectsBoth(t *testing.T) {
	old := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
				{Name: "name", Type: "string", IsID: false},
			}},
		},
	}
	// Removes "name" (backward violation) and adds "tenant_id" as ID (forward violation).
	new := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
				{Name: "tenant_id", Type: "string", IsID: true},
			}},
		},
	}

	_, err := CheckCompatibility(CompatFull, old, new)
	if err == nil {
		t.Fatal("expected error for full mode with both violations")
	}
	compErr, ok := err.(*CompatibilityError)
	if !ok {
		t.Fatalf("expected CompatibilityError, got %T", err)
	}
	if len(compErr.Violations) != 2 {
		t.Errorf("expected 2 violations, got %d", len(compErr.Violations))
	}
}

func TestCheckCompatibility_NoneAcceptsAll(t *testing.T) {
	old := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
				{Name: "name", Type: "string", IsID: false},
			}},
		},
	}
	new := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
				{Name: "tenant_id", Type: "string", IsID: true},
			}},
		},
	}

	changes, err := CheckCompatibility(CompatNone, old, new)
	if err != nil {
		t.Fatalf("none mode should accept all changes, got: %v", err)
	}
	if len(changes) == 0 {
		t.Error("expected changes to be reported even in NONE mode")
	}
}

func TestDiffSchemas_AddedEntity(t *testing.T) {
	old := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
			}},
		},
	}
	new := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
			}},
			{Name: "order", Fields: []FieldSchema{
				{Name: "order_id", Type: "string", IsID: true},
				{Name: "total", Type: "float", IsID: false},
			}},
		},
	}

	changes := DiffSchemas(old, new)
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes (2 added fields in new entity), got %d", len(changes))
	}
	for _, c := range changes {
		if c.Type != "added" || c.Entity != "order" {
			t.Errorf("expected added field in order entity, got %+v", c)
		}
	}
}

func TestDiffSchemas_RemovedEntity(t *testing.T) {
	old := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
			}},
			{Name: "order", Fields: []FieldSchema{
				{Name: "order_id", Type: "string", IsID: true},
			}},
		},
	}
	new := SchemaMetadata{
		Entities: []EntitySchema{
			{Name: "user", Fields: []FieldSchema{
				{Name: "id", Type: "string", IsID: true},
			}},
		},
	}

	changes := DiffSchemas(old, new)
	if len(changes) != 1 {
		t.Fatalf("expected 1 change (removed field from removed entity), got %d", len(changes))
	}
	if changes[0].Type != "removed" || changes[0].Entity != "order" {
		t.Errorf("expected removed field in order entity, got %+v", changes[0])
	}
}
