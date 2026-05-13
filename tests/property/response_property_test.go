package property

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/datahub-federation/datahub-federation/pkg/datahub"
	"pgregory.net/rapid"
)

// **Validates: Requirements 11.16**
//
// Property 18: Response Struct Serialization Round-Trip
//
// FOR ALL responses produced using the Base_Contract_Library standard struct,
// serializing to JSON and deserializing back SHALL produce an equivalent Go
// struct (round-trip property).

// --- Generators for Response struct components ---

// genSchemaVersion generates a semver-like string (e.g., "1.2.3").
func genSchemaVersion(t *rapid.T) string {
	major := rapid.IntRange(0, 99).Draw(t, "major")
	minor := rapid.IntRange(0, 99).Draw(t, "minor")
	patch := rapid.IntRange(0, 99).Draw(t, "patch")
	return fmt.Sprintf("%d.%d.%d", major, minor, patch)
}

// genTimestamp generates a valid RFC3339 timestamp string.
func genTimestamp(t *rapid.T) string {
	year := rapid.IntRange(2000, 2030).Draw(t, "year")
	month := rapid.IntRange(1, 12).Draw(t, "month")
	day := rapid.IntRange(1, 28).Draw(t, "day") // use 28 to avoid invalid dates
	hour := rapid.IntRange(0, 23).Draw(t, "hour")
	minute := rapid.IntRange(0, 59).Draw(t, "minute")
	second := rapid.IntRange(0, 59).Draw(t, "second")
	return fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:%02dZ", year, month, day, hour, minute, second)
}

// genDuration generates a valid int64 duration value in milliseconds.
func genDuration(t *rapid.T) int64 {
	return int64(rapid.IntRange(0, 100000).Draw(t, "duration_ms"))
}

// genResponseError generates a random ResponseError.
func genResponseError(t *rapid.T) datahub.ResponseError {
	return datahub.ResponseError{
		Source:  rapid.StringMatching(`[a-z][a-z0-9\-]{2,15}`).Draw(t, "errSource"),
		Type:    rapid.StringMatching(`[a-z_]{3,12}`).Draw(t, "errType"),
		Message: rapid.StringMatching(`[a-zA-Z0-9 .,!?]{5,50}`).Draw(t, "errMessage"),
	}
}

// genResponseErrors generates a slice of 0 to N ResponseErrors.
func genResponseErrors(t *rapid.T) []datahub.ResponseError {
	count := rapid.IntRange(0, 5).Draw(t, "errCount")
	if count == 0 {
		return nil
	}
	errors := make([]datahub.ResponseError, count)
	for i := range errors {
		errors[i] = genResponseError(t)
	}
	return errors
}

// genResponseMetadata generates a nil or populated ResponseMetadata pointer.
func genResponseMetadata(t *rapid.T) *datahub.ResponseMetadata {
	isNil := rapid.Bool().Draw(t, "metadataNil")
	if isNil {
		return nil
	}
	// Optionally include schema version (it has omitempty)
	includeSchemaVersion := rapid.Bool().Draw(t, "includeSchemaVersion")
	schemaVersion := ""
	if includeSchemaVersion {
		schemaVersion = genSchemaVersion(t)
	}
	return &datahub.ResponseMetadata{
		SchemaVersion: schemaVersion,
		Timestamp:     genTimestamp(t),
		Duration:      genDuration(t),
	}
}

// genDataPayload generates a random Data payload that round-trips correctly
// through JSON marshal/unmarshal. We use types that JSON handles deterministically:
// maps with string keys, slices, strings, float64 numbers, booleans, and nil.
func genDataPayload(t *rapid.T) interface{} {
	payloadType := rapid.IntRange(0, 5).Draw(t, "payloadType")
	switch payloadType {
	case 0:
		// nil data
		return nil
	case 1:
		// string data
		return rapid.StringMatching(`[a-zA-Z0-9 ]{1,30}`).Draw(t, "stringData")
	case 2:
		// number data (JSON numbers unmarshal to float64)
		return rapid.Float64Range(-1e6, 1e6).Draw(t, "numberData")
	case 3:
		// boolean data
		return rapid.Bool().Draw(t, "boolData")
	case 4:
		// map data with string keys and various value types
		return genDataMap(t)
	case 5:
		// slice data
		return genDataSlice(t)
	default:
		return nil
	}
}

// genDataMap generates a map[string]interface{} with JSON-safe values.
func genDataMap(t *rapid.T) map[string]interface{} {
	size := rapid.IntRange(1, 5).Draw(t, "mapSize")
	m := make(map[string]interface{}, size)
	for i := 0; i < size; i++ {
		key := rapid.StringMatching(`[a-z_]{2,10}`).Draw(t, fmt.Sprintf("mapKey_%d", i))
		valueType := rapid.IntRange(0, 4).Draw(t, fmt.Sprintf("mapValType_%d", i))
		switch valueType {
		case 0:
			m[key] = rapid.StringMatching(`[a-zA-Z0-9]{1,20}`).Draw(t, fmt.Sprintf("mapStrVal_%d", i))
		case 1:
			m[key] = rapid.Float64Range(-1000, 1000).Draw(t, fmt.Sprintf("mapNumVal_%d", i))
		case 2:
			m[key] = rapid.Bool().Draw(t, fmt.Sprintf("mapBoolVal_%d", i))
		case 3:
			m[key] = nil
		case 4:
			// nested slice of strings
			sliceSize := rapid.IntRange(0, 3).Draw(t, fmt.Sprintf("mapSliceSize_%d", i))
			slice := make([]interface{}, sliceSize)
			for j := range slice {
				slice[j] = rapid.StringMatching(`[a-z]{1,8}`).Draw(t, fmt.Sprintf("mapSliceVal_%d_%d", i, j))
			}
			m[key] = slice
		}
	}
	return m
}

// genDataSlice generates a []interface{} with JSON-safe values.
func genDataSlice(t *rapid.T) []interface{} {
	size := rapid.IntRange(0, 5).Draw(t, "sliceSize")
	slice := make([]interface{}, size)
	for i := range slice {
		elemType := rapid.IntRange(0, 3).Draw(t, fmt.Sprintf("sliceElemType_%d", i))
		switch elemType {
		case 0:
			slice[i] = rapid.StringMatching(`[a-zA-Z0-9]{1,15}`).Draw(t, fmt.Sprintf("sliceStr_%d", i))
		case 1:
			slice[i] = rapid.Float64Range(-1000, 1000).Draw(t, fmt.Sprintf("sliceNum_%d", i))
		case 2:
			slice[i] = rapid.Bool().Draw(t, fmt.Sprintf("sliceBool_%d", i))
		case 3:
			slice[i] = nil
		}
	}
	return slice
}

// genResponse generates a complete random Response struct.
func genResponse(t *rapid.T) datahub.Response {
	return datahub.Response{
		Data:     genDataPayload(t),
		Errors:   genResponseErrors(t),
		Metadata: genResponseMetadata(t),
	}
}

// --- Property Tests ---

// TestProperty18_ResponseRoundTrip verifies that for any randomly generated
// Response struct, JSON marshal → unmarshal produces an equivalent struct.
func TestProperty18_ResponseRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		original := genResponse(t)

		// Serialize to JSON
		jsonBytes, err := json.Marshal(original)
		if err != nil {
			t.Fatalf("failed to marshal Response: %v", err)
		}

		// Deserialize back
		var restored datahub.Response
		if err := json.Unmarshal(jsonBytes, &restored); err != nil {
			t.Fatalf("failed to unmarshal Response: %v", err)
		}

		// Property: round-trip produces equivalent struct
		if !responseEqual(original, restored) {
			t.Fatalf("round-trip failed:\noriginal: %+v\nrestored: %+v\njson: %s",
				original, restored, string(jsonBytes))
		}
	})
}

// TestProperty18_DataFieldRoundTrip verifies that the Data field (interface{})
// round-trips correctly for various types (maps, slices, strings, numbers, nil).
func TestProperty18_DataFieldRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		data := genDataPayload(t)
		original := datahub.Response{Data: data}

		jsonBytes, err := json.Marshal(original)
		if err != nil {
			t.Fatalf("failed to marshal Response with data %v: %v", data, err)
		}

		var restored datahub.Response
		if err := json.Unmarshal(jsonBytes, &restored); err != nil {
			t.Fatalf("failed to unmarshal Response: %v", err)
		}

		// Property: Data field round-trips correctly
		if !dataEqual(original.Data, restored.Data) {
			t.Fatalf("Data round-trip failed:\noriginal: %v (%T)\nrestored: %v (%T)\njson: %s",
				original.Data, original.Data, restored.Data, restored.Data, string(jsonBytes))
		}
	})
}

// TestProperty18_ErrorsSliceRoundTrip verifies that the Errors slice round-trips
// correctly (including empty/nil).
func TestProperty18_ErrorsSliceRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		errors := genResponseErrors(t)
		original := datahub.Response{
			Data:   "placeholder",
			Errors: errors,
		}

		jsonBytes, err := json.Marshal(original)
		if err != nil {
			t.Fatalf("failed to marshal Response: %v", err)
		}

		var restored datahub.Response
		if err := json.Unmarshal(jsonBytes, &restored); err != nil {
			t.Fatalf("failed to unmarshal Response: %v", err)
		}

		// Property: Errors slice round-trips correctly
		if !errorsEqual(original.Errors, restored.Errors) {
			t.Fatalf("Errors round-trip failed:\noriginal: %+v\nrestored: %+v\njson: %s",
				original.Errors, restored.Errors, string(jsonBytes))
		}
	})
}

// TestProperty18_MetadataRoundTrip verifies that the Metadata pointer round-trips
// correctly (including nil).
func TestProperty18_MetadataRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		metadata := genResponseMetadata(t)
		original := datahub.Response{
			Data:     "placeholder",
			Metadata: metadata,
		}

		jsonBytes, err := json.Marshal(original)
		if err != nil {
			t.Fatalf("failed to marshal Response: %v", err)
		}

		var restored datahub.Response
		if err := json.Unmarshal(jsonBytes, &restored); err != nil {
			t.Fatalf("failed to unmarshal Response: %v", err)
		}

		// Property: Metadata pointer round-trips correctly
		if !metadataEqual(original.Metadata, restored.Metadata) {
			t.Fatalf("Metadata round-trip failed:\noriginal: %+v\nrestored: %+v\njson: %s",
				original.Metadata, restored.Metadata, string(jsonBytes))
		}
	})
}

// TestProperty18_OmitemptyHandling verifies that omitempty fields are handled
// correctly: nil/empty Errors and nil Metadata are omitted from JSON, and
// deserialization restores them as nil/empty.
func TestProperty18_OmitemptyHandling(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a response where omitempty fields may be nil/empty
		data := genDataPayload(t)
		useNilErrors := rapid.Bool().Draw(t, "nilErrors")
		useNilMetadata := rapid.Bool().Draw(t, "nilMetadata")

		original := datahub.Response{Data: data}
		if !useNilErrors {
			original.Errors = genResponseErrors(t)
		}
		if !useNilMetadata {
			original.Metadata = genResponseMetadata(t)
			// Ensure metadata is non-nil for this branch
			if original.Metadata == nil {
				original.Metadata = &datahub.ResponseMetadata{
					Timestamp: genTimestamp(t),
					Duration:  genDuration(t),
				}
			}
		}

		jsonBytes, err := json.Marshal(original)
		if err != nil {
			t.Fatalf("failed to marshal Response: %v", err)
		}

		// Verify omitempty behavior: nil/empty fields should not appear in JSON
		var rawMap map[string]json.RawMessage
		if err := json.Unmarshal(jsonBytes, &rawMap); err != nil {
			t.Fatalf("failed to unmarshal to raw map: %v", err)
		}

		if useNilErrors || len(original.Errors) == 0 {
			if _, exists := rawMap["errors"]; exists {
				t.Fatal("expected 'errors' to be omitted from JSON when nil/empty")
			}
		}
		if useNilMetadata {
			if _, exists := rawMap["metadata"]; exists {
				t.Fatal("expected 'metadata' to be omitted from JSON when nil")
			}
		}

		// Verify round-trip still works
		var restored datahub.Response
		if err := json.Unmarshal(jsonBytes, &restored); err != nil {
			t.Fatalf("failed to unmarshal Response: %v", err)
		}

		if !responseEqual(original, restored) {
			t.Fatalf("omitempty round-trip failed:\noriginal: %+v\nrestored: %+v\njson: %s",
				original, restored, string(jsonBytes))
		}
	})
}

// --- Comparison helpers ---

// responseEqual compares two Response structs for equivalence after JSON round-trip.
func responseEqual(a, b datahub.Response) bool {
	if !dataEqual(a.Data, b.Data) {
		return false
	}
	if !errorsEqual(a.Errors, b.Errors) {
		return false
	}
	if !metadataEqual(a.Metadata, b.Metadata) {
		return false
	}
	return true
}

// dataEqual compares two interface{} values for equivalence after JSON round-trip.
// JSON numbers always unmarshal to float64, so we normalize accordingly.
func dataEqual(a, b interface{}) bool {
	// Both nil
	if a == nil && b == nil {
		return true
	}
	// Normalize: marshal both to JSON and compare the JSON representations
	aJSON, err1 := json.Marshal(a)
	bJSON, err2 := json.Marshal(b)
	if err1 != nil || err2 != nil {
		return false
	}
	// Unmarshal both into interface{} for normalized comparison
	var aNorm, bNorm interface{}
	json.Unmarshal(aJSON, &aNorm)
	json.Unmarshal(bJSON, &bNorm)
	return reflect.DeepEqual(aNorm, bNorm)
}

// errorsEqual compares two ResponseError slices, treating nil and empty as equivalent
// (since omitempty causes nil to be omitted, and unmarshaling missing field gives nil).
func errorsEqual(a, b []datahub.ResponseError) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// metadataEqual compares two ResponseMetadata pointers.
func metadataEqual(a, b *datahub.ResponseMetadata) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
