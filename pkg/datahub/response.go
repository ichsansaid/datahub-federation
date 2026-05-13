package datahub

// Response is the standard API response struct for DataHub Federation.
// It provides a consistent format containing data, errors, and metadata fields.
// Req 11.1: Standard Go struct for API response format.
// Req 11.16: Serialization/deserialization round-trip property.
type Response struct {
	Data     interface{}       `json:"data"`
	Errors   []ResponseError   `json:"errors,omitempty"`
	Metadata *ResponseMetadata `json:"metadata,omitempty"`
}

// ResponseError represents an error entry in the response.
type ResponseError struct {
	Source  string `json:"source"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

// ResponseMetadata holds metadata about the response.
type ResponseMetadata struct {
	SchemaVersion string `json:"schema_version,omitempty"`
	Timestamp     string `json:"timestamp"`
	Duration      int64  `json:"duration_ms"`
}

// NewResponse creates a Response with the given data payload.
func NewResponse(data interface{}) *Response {
	return &Response{
		Data: data,
	}
}

// NewErrorResponse creates a Response containing only errors and no data.
func NewErrorResponse(errors []ResponseError) *Response {
	return &Response{
		Data:   nil,
		Errors: errors,
	}
}

// NewPartialResponse creates a Response containing both data and errors,
// representing a partial success scenario (e.g., some API sources failed).
func NewPartialResponse(data interface{}, errors []ResponseError) *Response {
	return &Response{
		Data:   data,
		Errors: errors,
	}
}
