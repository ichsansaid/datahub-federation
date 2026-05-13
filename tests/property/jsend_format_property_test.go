package property

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	handler "github.com/datahub-federation/datahub-federation/internal/governance/adapter/http"
	"pgregory.net/rapid"
)

// **Validates: Requirements 6.3**
//
// Property 4: JSend Response Format Consistency (partial — response format aspect)
//
// FOR ALL success responses produced by JSendSuccess, the JSON body SHALL have
// the structure {"status":"success","data":...} where "status" is exactly "success"
// and "data" key is always present.
//
// FOR ALL fail responses produced by JSendFail, the JSON body SHALL have
// the structure {"status":"fail","data":...} where "status" is exactly "fail"
// and "data" key is always present.

func init() {
	gin.SetMode(gin.TestMode)
}

// --- Generators ---

// genHTTPSuccessStatusCode generates valid HTTP status codes for success responses (2xx).
func genHTTPSuccessStatusCode(t *rapid.T) int {
	codes := []int{http.StatusOK, http.StatusCreated}
	idx := rapid.IntRange(0, len(codes)-1).Draw(t, "successStatusCode")
	return codes[idx]
}

// genHTTPFailStatusCode generates valid HTTP status codes for fail responses (4xx).
func genHTTPFailStatusCode(t *rapid.T) int {
	codes := []int{
		http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusConflict,
	}
	idx := rapid.IntRange(0, len(codes)-1).Draw(t, "failStatusCode")
	return codes[idx]
}

// genJSendData generates arbitrary data payloads that can be passed to JSendSuccess or JSendFail.
// This includes nil, maps, slices, strings, and nested structures.
func genJSendData(t *rapid.T) interface{} {
	dataType := rapid.IntRange(0, 5).Draw(t, "dataType")
	switch dataType {
	case 0:
		// nil data (e.g., for delete responses)
		return nil
	case 1:
		// Simple map with string values (common for fail responses)
		return genStringMap(t)
	case 2:
		// Map with mixed values (common for success responses with single resource)
		return genMixedMap(t)
	case 3:
		// Map with nested array (common for list responses with pagination)
		return genListResponseData(t)
	case 4:
		// Simple string value
		return rapid.StringMatching(`[a-zA-Z0-9 ]{1,30}`).Draw(t, "stringData")
	case 5:
		// Slice of maps (array data)
		return genSliceOfMaps(t)
	default:
		return nil
	}
}

// genStringMap generates a map[string]string (typical for fail response data).
func genStringMap(t *rapid.T) map[string]string {
	size := rapid.IntRange(1, 4).Draw(t, "stringMapSize")
	m := make(map[string]string, size)
	for i := 0; i < size; i++ {
		key := rapid.StringMatching(`[a-z_]{2,12}`).Draw(t, fmt.Sprintf("strMapKey_%d", i))
		val := rapid.StringMatching(`[a-zA-Z0-9 .,]{5,40}`).Draw(t, fmt.Sprintf("strMapVal_%d", i))
		m[key] = val
	}
	return m
}

// genMixedMap generates a map[string]interface{} with various value types.
func genMixedMap(t *rapid.T) map[string]interface{} {
	size := rapid.IntRange(1, 5).Draw(t, "mixedMapSize")
	m := make(map[string]interface{}, size)
	for i := 0; i < size; i++ {
		key := rapid.StringMatching(`[a-z_]{2,12}`).Draw(t, fmt.Sprintf("mixedKey_%d", i))
		valType := rapid.IntRange(0, 3).Draw(t, fmt.Sprintf("mixedValType_%d", i))
		switch valType {
		case 0:
			m[key] = rapid.StringMatching(`[a-zA-Z0-9]{1,20}`).Draw(t, fmt.Sprintf("mixedStr_%d", i))
		case 1:
			m[key] = rapid.Float64Range(-1000, 1000).Draw(t, fmt.Sprintf("mixedNum_%d", i))
		case 2:
			m[key] = rapid.Bool().Draw(t, fmt.Sprintf("mixedBool_%d", i))
		case 3:
			m[key] = nil
		}
	}
	return m
}

// genListResponseData generates a map simulating a paginated list response.
func genListResponseData(t *rapid.T) map[string]interface{} {
	listKey := rapid.StringMatching(`[a-z_]{3,12}`).Draw(t, "listKey")
	itemCount := rapid.IntRange(0, 5).Draw(t, "itemCount")
	items := make([]interface{}, itemCount)
	for i := 0; i < itemCount; i++ {
		item := map[string]interface{}{
			"id":   rapid.StringMatching(`[a-f0-9]{8}`).Draw(t, fmt.Sprintf("itemId_%d", i)),
			"name": rapid.StringMatching(`[a-z]{3,10}`).Draw(t, fmt.Sprintf("itemName_%d", i)),
		}
		items[i] = item
	}

	total := rapid.IntRange(itemCount, itemCount+100).Draw(t, "total")
	limit := rapid.IntRange(1, 100).Draw(t, "limit")
	offset := rapid.IntRange(0, total).Draw(t, "offset")

	return map[string]interface{}{
		listKey: items,
		"pagination": map[string]interface{}{
			"total":    total,
			"limit":    limit,
			"offset":   offset,
			"has_next": offset+limit < total,
		},
	}
}

// genSliceOfMaps generates a slice of maps (array of objects).
func genSliceOfMaps(t *rapid.T) []map[string]interface{} {
	size := rapid.IntRange(0, 5).Draw(t, "sliceSize")
	slice := make([]map[string]interface{}, size)
	for i := 0; i < size; i++ {
		slice[i] = map[string]interface{}{
			"id":   rapid.StringMatching(`[a-f0-9]{8}`).Draw(t, fmt.Sprintf("sliceId_%d", i)),
			"name": rapid.StringMatching(`[a-z]{3,10}`).Draw(t, fmt.Sprintf("sliceName_%d", i)),
		}
	}
	return slice
}

// --- Property Tests ---

// TestProperty4_JSendSuccess_FormatConsistency verifies that for any data payload
// and any valid success HTTP status code, JSendSuccess always produces a response
// with exactly {"status":"success","data":...} structure.
func TestProperty4_JSendSuccess_FormatConsistency(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		statusCode := genHTTPSuccessStatusCode(t)
		data := genJSendData(t)

		// Create a gin context with a response recorder
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)

		// Call JSendSuccess
		handler.JSendSuccess(c, statusCode, data)

		// Parse the response body
		var body map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("JSendSuccess produced invalid JSON: %v\nbody: %s", err, w.Body.String())
		}

		// Property 1: "status" field MUST exist and equal "success"
		status, hasStatus := body["status"]
		if !hasStatus {
			t.Fatalf("JSendSuccess response missing 'status' field: %s", w.Body.String())
		}
		if status != "success" {
			t.Fatalf("JSendSuccess response 'status' is %q, expected 'success': %s", status, w.Body.String())
		}

		// Property 2: "data" key MUST exist (value can be null)
		_, hasData := body["data"]
		if !hasData {
			t.Fatalf("JSendSuccess response missing 'data' field: %s", w.Body.String())
		}

		// Property 3: Response MUST NOT contain "message" or "code" fields (those are for error responses)
		if _, hasMessage := body["message"]; hasMessage {
			t.Fatalf("JSendSuccess response should not contain 'message' field: %s", w.Body.String())
		}
		if _, hasCode := body["code"]; hasCode {
			t.Fatalf("JSendSuccess response should not contain 'code' field: %s", w.Body.String())
		}

		// Property 4: HTTP status code matches what was requested
		if w.Code != statusCode {
			t.Fatalf("JSendSuccess HTTP status is %d, expected %d", w.Code, statusCode)
		}

		// Property 5: Response has exactly 2 top-level keys: "status" and "data"
		if len(body) != 2 {
			t.Fatalf("JSendSuccess response has %d top-level keys, expected exactly 2 (status, data): %s",
				len(body), w.Body.String())
		}
	})
}

// TestProperty4_JSendFail_FormatConsistency verifies that for any data payload
// and any valid fail HTTP status code, JSendFail always produces a response
// with exactly {"status":"fail","data":...} structure.
func TestProperty4_JSendFail_FormatConsistency(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		statusCode := genHTTPFailStatusCode(t)
		data := genJSendData(t)

		// Create a gin context with a response recorder
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)

		// Call JSendFail
		handler.JSendFail(c, statusCode, data)

		// Parse the response body
		var body map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("JSendFail produced invalid JSON: %v\nbody: %s", err, w.Body.String())
		}

		// Property 1: "status" field MUST exist and equal "fail"
		status, hasStatus := body["status"]
		if !hasStatus {
			t.Fatalf("JSendFail response missing 'status' field: %s", w.Body.String())
		}
		if status != "fail" {
			t.Fatalf("JSendFail response 'status' is %q, expected 'fail': %s", status, w.Body.String())
		}

		// Property 2: "data" key MUST exist (value can be null)
		_, hasData := body["data"]
		if !hasData {
			t.Fatalf("JSendFail response missing 'data' field: %s", w.Body.String())
		}

		// Property 3: Response MUST NOT contain "message" or "code" fields (those are for error responses)
		if _, hasMessage := body["message"]; hasMessage {
			t.Fatalf("JSendFail response should not contain 'message' field: %s", w.Body.String())
		}
		if _, hasCode := body["code"]; hasCode {
			t.Fatalf("JSendFail response should not contain 'code' field: %s", w.Body.String())
		}

		// Property 4: HTTP status code matches what was requested
		if w.Code != statusCode {
			t.Fatalf("JSendFail HTTP status is %d, expected %d", w.Code, statusCode)
		}

		// Property 5: Response has exactly 2 top-level keys: "status" and "data"
		if len(body) != 2 {
			t.Fatalf("JSendFail response has %d top-level keys, expected exactly 2 (status, data): %s",
				len(body), w.Body.String())
		}
	})
}

// TestProperty4_JSendSuccess_DataPreservation verifies that the data passed to
// JSendSuccess is faithfully preserved in the response body (no data corruption).
func TestProperty4_JSendSuccess_DataPreservation(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		statusCode := genHTTPSuccessStatusCode(t)
		data := genMixedMap(t)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)

		handler.JSendSuccess(c, statusCode, data)

		var body map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("JSendSuccess produced invalid JSON: %v", err)
		}

		// Unmarshal the data field
		var responseData map[string]interface{}
		if err := json.Unmarshal(body["data"], &responseData); err != nil {
			t.Fatalf("failed to unmarshal data field: %v", err)
		}

		// Verify each key from the original data exists in the response
		for key := range data {
			if _, exists := responseData[key]; !exists {
				t.Fatalf("data key %q missing from response data. Original: %v, Response: %v",
					key, data, responseData)
			}
		}

		// Verify key count matches
		if len(responseData) != len(data) {
			t.Fatalf("response data has %d keys, expected %d. Original: %v, Response: %v",
				len(responseData), len(data), data, responseData)
		}
	})
}

// TestProperty4_JSendFail_DataPreservation verifies that the data passed to
// JSendFail is faithfully preserved in the response body (no data corruption).
func TestProperty4_JSendFail_DataPreservation(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		statusCode := genHTTPFailStatusCode(t)
		data := genStringMap(t)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)

		handler.JSendFail(c, statusCode, data)

		var body map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("JSendFail produced invalid JSON: %v", err)
		}

		// Unmarshal the data field
		var responseData map[string]string
		if err := json.Unmarshal(body["data"], &responseData); err != nil {
			t.Fatalf("failed to unmarshal data field: %v", err)
		}

		// Verify each key-value pair from the original data is preserved
		for key, val := range data {
			responseVal, exists := responseData[key]
			if !exists {
				t.Fatalf("data key %q missing from response data", key)
			}
			if responseVal != val {
				t.Fatalf("data[%q] = %q in response, expected %q", key, responseVal, val)
			}
		}

		if len(responseData) != len(data) {
			t.Fatalf("response data has %d keys, expected %d", len(responseData), len(data))
		}
	})
}
