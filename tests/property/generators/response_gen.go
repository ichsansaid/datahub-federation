package generators

import (
	"fmt"

	"pgregory.net/rapid"
)

// ResponseConfig holds generated datahub.Response configuration.
type ResponseConfig struct {
	Data     interface{}
	Errors   []ErrorConfig
	Metadata *MetadataConfig
}

// ErrorConfig holds generated error entry data.
type ErrorConfig struct {
	Source  string
	Type    string
	Message string
}

// MetadataConfig holds generated response metadata.
type MetadataConfig struct {
	SchemaVersion string
	Timestamp     string
	DurationMs    int64
}

// GenResponse generates a random ResponseConfig with random data, errors, and metadata.
func GenResponse(t *rapid.T) ResponseConfig {
	return ResponseConfig{
		Data:     GenDataPayload(t),
		Errors:   GenErrors(t),
		Metadata: GenMetadata(t),
	}
}

// GenDataPayload generates a random data payload (map, slice, scalar, or nil).
// All generated values are JSON-safe (round-trip through JSON marshal/unmarshal).
func GenDataPayload(t *rapid.T) interface{} {
	payloadType := rapid.IntRange(0, 5).Draw(t, "payloadType")
	switch payloadType {
	case 0:
		return nil
	case 1:
		return rapid.StringMatching(`[a-zA-Z0-9 ]{1,30}`).Draw(t, "stringData")
	case 2:
		// JSON numbers unmarshal to float64
		return rapid.Float64Range(-1e6, 1e6).Draw(t, "numberData")
	case 3:
		return rapid.Bool().Draw(t, "boolData")
	case 4:
		return GenDataMap(t, "payload")
	case 5:
		return GenDataSlice(t, "payload")
	default:
		return nil
	}
}

// GenDataMap generates a map[string]interface{} with JSON-safe values.
// Supports nested maps and slices up to 1 level deep.
func GenDataMap(t *rapid.T, label string) map[string]interface{} {
	size := rapid.IntRange(1, 6).Draw(t, label+"_mapSize")
	m := make(map[string]interface{}, size)

	for i := 0; i < size; i++ {
		key := rapid.StringMatching(`[a-z_]{2,10}`).Draw(t, fmt.Sprintf("%s_key_%d", label, i))
		valueType := rapid.IntRange(0, 5).Draw(t, fmt.Sprintf("%s_valType_%d", label, i))

		switch valueType {
		case 0:
			m[key] = rapid.StringMatching(`[a-zA-Z0-9]{1,20}`).Draw(t, fmt.Sprintf("%s_str_%d", label, i))
		case 1:
			m[key] = rapid.Float64Range(-1000, 1000).Draw(t, fmt.Sprintf("%s_num_%d", label, i))
		case 2:
			m[key] = rapid.Bool().Draw(t, fmt.Sprintf("%s_bool_%d", label, i))
		case 3:
			m[key] = nil
		case 4:
			// Nested slice of simple values
			sliceSize := rapid.IntRange(0, 4).Draw(t, fmt.Sprintf("%s_sliceSize_%d", label, i))
			slice := make([]interface{}, sliceSize)
			for j := range slice {
				slice[j] = rapid.StringMatching(`[a-z]{1,8}`).Draw(t, fmt.Sprintf("%s_sliceVal_%d_%d", label, i, j))
			}
			m[key] = slice
		case 5:
			// Nested map (1 level deep only to avoid infinite recursion)
			nestedSize := rapid.IntRange(1, 3).Draw(t, fmt.Sprintf("%s_nestedSize_%d", label, i))
			nested := make(map[string]interface{}, nestedSize)
			for j := 0; j < nestedSize; j++ {
				nk := rapid.StringMatching(`[a-z]{2,6}`).Draw(t, fmt.Sprintf("%s_nk_%d_%d", label, i, j))
				nested[nk] = rapid.StringMatching(`[a-z0-9]{1,10}`).Draw(t, fmt.Sprintf("%s_nv_%d_%d", label, i, j))
			}
			m[key] = nested
		}
	}
	return m
}

// GenDataSlice generates a []interface{} with JSON-safe values.
func GenDataSlice(t *rapid.T, label string) []interface{} {
	size := rapid.IntRange(0, 6).Draw(t, label+"_sliceSize")
	slice := make([]interface{}, size)

	for i := range slice {
		elemType := rapid.IntRange(0, 4).Draw(t, fmt.Sprintf("%s_elemType_%d", label, i))
		switch elemType {
		case 0:
			slice[i] = rapid.StringMatching(`[a-zA-Z0-9]{1,15}`).Draw(t, fmt.Sprintf("%s_str_%d", label, i))
		case 1:
			slice[i] = rapid.Float64Range(-1000, 1000).Draw(t, fmt.Sprintf("%s_num_%d", label, i))
		case 2:
			slice[i] = rapid.Bool().Draw(t, fmt.Sprintf("%s_bool_%d", label, i))
		case 3:
			slice[i] = nil
		case 4:
			// Nested map in slice
			nestedSize := rapid.IntRange(1, 3).Draw(t, fmt.Sprintf("%s_nestedSize_%d", label, i))
			nested := make(map[string]interface{}, nestedSize)
			for j := 0; j < nestedSize; j++ {
				nk := rapid.StringMatching(`[a-z]{2,6}`).Draw(t, fmt.Sprintf("%s_nk_%d_%d", label, i, j))
				nested[nk] = rapid.StringMatching(`[a-z0-9]{1,10}`).Draw(t, fmt.Sprintf("%s_nv_%d_%d", label, i, j))
			}
			slice[i] = nested
		}
	}
	return slice
}

// GenErrors generates a slice of 0-5 ErrorConfig entries.
func GenErrors(t *rapid.T) []ErrorConfig {
	count := rapid.IntRange(0, 5).Draw(t, "errCount")
	if count == 0 {
		return nil
	}
	errors := make([]ErrorConfig, count)
	for i := range errors {
		errors[i] = GenError(t, fmt.Sprintf("err_%d", i))
	}
	return errors
}

// GenError generates a single random ErrorConfig.
func GenError(t *rapid.T, label string) ErrorConfig {
	sources := []string{"service-a", "service-b", "gateway", "auth", "cache", "database"}
	types := []string{"timeout", "connection_error", "not_found", "unauthorized", "internal_error", "validation_error"}

	srcIdx := rapid.IntRange(0, len(sources)-1).Draw(t, label+"_source")
	typeIdx := rapid.IntRange(0, len(types)-1).Draw(t, label+"_type")

	return ErrorConfig{
		Source:  sources[srcIdx],
		Type:    types[typeIdx],
		Message: rapid.StringMatching(`[a-zA-Z0-9 .,!?]{5,50}`).Draw(t, label+"_msg"),
	}
}

// GenMetadata generates a nil or populated MetadataConfig pointer.
func GenMetadata(t *rapid.T) *MetadataConfig {
	isNil := rapid.Bool().Draw(t, "metadataNil")
	if isNil {
		return nil
	}

	includeSchemaVersion := rapid.Bool().Draw(t, "includeSchemaVersion")
	schemaVersion := ""
	if includeSchemaVersion {
		schemaVersion = GenSchemaVersion(t)
	}

	return &MetadataConfig{
		SchemaVersion: schemaVersion,
		Timestamp:     GenTimestamp(t),
		DurationMs:    int64(rapid.IntRange(0, 100000).Draw(t, "durationMs")),
	}
}

// GenSchemaVersion generates a semver-like string (e.g., "1.2.3").
func GenSchemaVersion(t *rapid.T) string {
	major := rapid.IntRange(0, 99).Draw(t, "major")
	minor := rapid.IntRange(0, 99).Draw(t, "minor")
	patch := rapid.IntRange(0, 99).Draw(t, "patch")
	return fmt.Sprintf("%d.%d.%d", major, minor, patch)
}

// GenTimestamp generates a valid RFC3339 timestamp string.
func GenTimestamp(t *rapid.T) string {
	year := rapid.IntRange(2000, 2030).Draw(t, "year")
	month := rapid.IntRange(1, 12).Draw(t, "month")
	day := rapid.IntRange(1, 28).Draw(t, "day")
	hour := rapid.IntRange(0, 23).Draw(t, "hour")
	minute := rapid.IntRange(0, 59).Draw(t, "minute")
	second := rapid.IntRange(0, 59).Draw(t, "second")
	return fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:%02dZ", year, month, day, hour, minute, second)
}

// GenNestedJSON generates arbitrary nested JSON-safe data with controlled depth.
// maxDepth controls how deep the nesting can go.
func GenNestedJSON(t *rapid.T, maxDepth int, label string) interface{} {
	if maxDepth <= 0 {
		// At max depth, only generate scalars
		scalarType := rapid.IntRange(0, 3).Draw(t, label+"_scalar")
		switch scalarType {
		case 0:
			return rapid.StringMatching(`[a-z0-9]{1,10}`).Draw(t, label+"_str")
		case 1:
			return rapid.Float64Range(-100, 100).Draw(t, label+"_num")
		case 2:
			return rapid.Bool().Draw(t, label+"_bool")
		default:
			return nil
		}
	}

	nodeType := rapid.IntRange(0, 4).Draw(t, label+"_nodeType")
	switch nodeType {
	case 0:
		return rapid.StringMatching(`[a-z0-9]{1,10}`).Draw(t, label+"_str")
	case 1:
		return rapid.Float64Range(-100, 100).Draw(t, label+"_num")
	case 2:
		// Nested map
		size := rapid.IntRange(1, 4).Draw(t, label+"_mapSize")
		m := make(map[string]interface{}, size)
		for i := 0; i < size; i++ {
			key := rapid.StringMatching(`[a-z_]{2,8}`).Draw(t, fmt.Sprintf("%s_key_%d", label, i))
			m[key] = GenNestedJSON(t, maxDepth-1, fmt.Sprintf("%s_val_%d", label, i))
		}
		return m
	case 3:
		// Nested slice
		size := rapid.IntRange(0, 3).Draw(t, label+"_sliceSize")
		slice := make([]interface{}, size)
		for i := range slice {
			slice[i] = GenNestedJSON(t, maxDepth-1, fmt.Sprintf("%s_elem_%d", label, i))
		}
		return slice
	default:
		return nil
	}
}
