package datahub

import (
	"fmt"
	"reflect"

	"github.com/graphql-go/graphql"
)

// BuildGraphQLType generates a graphql.Object type for the named entity using
// the default registry. It reads `datahub` struct tags from the registered entity
// and maps Go types to GraphQL scalar types. Slice fields whose element type
// matches a registered entity are automatically represented as GraphQL List types.
//
// Req 11.5: Uses Go reflection to read datahub struct tags and generate graphql.Object.
// Req 11.6: Auto-detects bundle fields (slice of registered entity) as List types.
func BuildGraphQLType(entityName string) (*graphql.Object, error) {
	return defaultRegistry.BuildGraphQLType(entityName)
}

// BuildGraphQLType generates a graphql.Object type for the named entity registered
// in this registry. Returns an error if the entity is not registered.
func (r *Registry) BuildGraphQLType(entityName string) (*graphql.Object, error) {
	r.mu.RLock()
	meta, ok := r.entities[entityName]
	if !ok {
		r.mu.RUnlock()
		return nil, fmt.Errorf("datahub: entity %q is not registered", entityName)
	}
	r.mu.RUnlock()

	fields := graphql.Fields{}

	// Get the struct type to inspect field types for bundle detection
	structType := meta.StructType

	for _, fm := range meta.Fields {
		gqlType := r.resolveGraphQLType(structType, fm)
		fields[fm.JSONName] = &graphql.Field{
			Type: gqlType,
		}
	}

	// Also check for bundle fields: struct fields that are slices of registered
	// entities but may not have datahub tags themselves.
	r.addBundleFields(structType, fields)

	obj := graphql.NewObject(graphql.ObjectConfig{
		Name:   entityName,
		Fields: fields,
	})

	return obj, nil
}

// resolveGraphQLType maps a FieldMeta's Go type to a GraphQL output type.
// For slice fields whose element type matches a registered entity, it returns
// a List of that entity's GraphQL type.
func (r *Registry) resolveGraphQLType(structType reflect.Type, fm FieldMeta) graphql.Output {
	// Find the actual reflect.Type for this field to check for slices
	fieldType := findFieldType(structType, fm.GoName)
	if fieldType != nil && fieldType.Kind() == reflect.Slice {
		elemType := fieldType.Elem()
		// Dereference pointer element
		for elemType.Kind() == reflect.Ptr {
			elemType = elemType.Elem()
		}
		if elemType.Kind() == reflect.Struct {
			// Check if element type matches a registered entity
			if entityObj := r.findEntityGraphQLType(elemType); entityObj != nil {
				return graphql.NewList(entityObj)
			}
		}
	}

	return mapGoTypeToGraphQL(fm.GoType)
}

// addBundleFields scans the struct for slice fields of registered entities that
// don't have datahub tags (and thus aren't in meta.Fields). These are bundle fields.
func (r *Registry) addBundleFields(structType reflect.Type, fields graphql.Fields) {
	for i := 0; i < structType.NumField(); i++ {
		field := structType.Field(i)

		// Skip unexported fields
		if !field.IsExported() {
			continue
		}

		// Skip fields that already have datahub tags (already processed)
		datahubTag := field.Tag.Get("datahub")
		if datahubTag != "" && datahubTag != "-" {
			continue
		}

		// Only interested in slice fields
		if field.Type.Kind() != reflect.Slice {
			continue
		}

		elemType := field.Type.Elem()
		for elemType.Kind() == reflect.Ptr {
			elemType = elemType.Elem()
		}

		if elemType.Kind() != reflect.Struct {
			continue
		}

		// Check if element type matches a registered entity
		if entityObj := r.findEntityGraphQLType(elemType); entityObj != nil {
			jsonName := resolveJSONName(field)
			// Don't overwrite if already present
			if _, exists := fields[jsonName]; !exists {
				fields[jsonName] = &graphql.Field{
					Type: graphql.NewList(entityObj),
				}
			}
		}
	}
}

// findEntityGraphQLType checks if the given type matches any registered entity's
// StructType and returns a graphql.Object for it. This creates a simple object
// with the entity's fields mapped to GraphQL scalars.
func (r *Registry) findEntityGraphQLType(elemType reflect.Type) *graphql.Object {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, entity := range r.entities {
		if entity.StructType == elemType {
			// Build a GraphQL object for this entity
			entityFields := graphql.Fields{}
			for _, f := range entity.Fields {
				entityFields[f.JSONName] = &graphql.Field{
					Type: mapGoTypeToGraphQL(f.GoType),
				}
			}
			return graphql.NewObject(graphql.ObjectConfig{
				Name:   entity.Name,
				Fields: entityFields,
			})
		}
	}
	return nil
}

// findFieldType locates the reflect.Type of a field by its Go name within a struct type,
// including embedded structs.
func findFieldType(structType reflect.Type, goName string) reflect.Type {
	for i := 0; i < structType.NumField(); i++ {
		field := structType.Field(i)

		if field.Anonymous {
			embeddedType := field.Type
			for embeddedType.Kind() == reflect.Ptr {
				embeddedType = embeddedType.Elem()
			}
			if embeddedType.Kind() == reflect.Struct {
				if ft := findFieldType(embeddedType, goName); ft != nil {
					return ft
				}
			}
			continue
		}

		if field.Name == goName {
			return field.Type
		}
	}
	return nil
}

// mapGoTypeToGraphQL maps a Go type string to a GraphQL scalar type.
func mapGoTypeToGraphQL(goType string) graphql.Output {
	switch goType {
	case "string":
		return graphql.String
	case "int", "int8", "int16", "int32", "int64":
		return graphql.Int
	case "uint", "uint8", "uint16", "uint32", "uint64":
		return graphql.Int
	case "float32", "float64":
		return graphql.Float
	case "bool":
		return graphql.Boolean
	default:
		// Default to String for unknown types
		return graphql.String
	}
}
