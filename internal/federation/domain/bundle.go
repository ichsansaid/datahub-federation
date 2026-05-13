package domain

import "time"

// BundleResponse represents the aggregated response from multiple API Sources.
type BundleResponse struct {
	// Entities maps entity name to a slice of entity records (each record is a map of field→value).
	Entities map[string][]map[string]interface{}
}

// FetchResult represents the result of fetching data from a single API Source.
type FetchResult struct {
	ServiceName string
	Data        map[string]interface{}
	Error       error
	Duration    time.Duration
}

// FetchTask represents a task to fetch data from an API Source.
type FetchTask struct {
	ServiceName string
	FullURL     string
	Query       string
	Variables   map[string]interface{}
}
