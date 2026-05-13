// Package main demonstrates a second example API Source (Customer Service).
// This service is separate from the Merchant Service, showing how cross-service
// relations work in the Datahub Federation system.
//
// The Customer Service manages customer data. The Federation Engine can join
// Order.customer_id (from Merchant Service) with Customer.customer_id (from this service)
// via a cross-service relation defined in the Governance Registry admin API.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"

	"github.com/datahub-federation/datahub-federation/pkg/datahub"
	"github.com/graphql-go/graphql"
)

// =============================================================================
// Domain Entities
// =============================================================================

// Customer represents a customer in the system.
type Customer struct {
	CustomerID string `json:"customer_id" datahub:"id"`
	Name       string `json:"name" datahub:"field"`
	Email      string `json:"email" datahub:"field"`
	Phone      string `json:"phone" datahub:"field"`
	City       string `json:"city" datahub:"field"`
	Tier       string `json:"tier" datahub:"field"` // bronze, silver, gold, platinum
}

// CustomerAddress represents a customer's shipping address.
type CustomerAddress struct {
	AddressID  string `json:"address_id" datahub:"id"`
	CustomerID string `json:"customer_id" datahub:"field"`
	Label      string `json:"label" datahub:"field"` // home, office, etc.
	Street     string `json:"street" datahub:"field"`
	City       string `json:"city" datahub:"field"`
	PostalCode string `json:"postal_code" datahub:"field"`
	IsDefault  bool   `json:"is_default" datahub:"field"`
}

// =============================================================================
// Sample Data
// =============================================================================

var sampleCustomers = []Customer{
	{CustomerID: "c-001", Name: "Budi Santoso", Email: "budi@example.com", Phone: "081234567890", City: "Jakarta", Tier: "gold"},
	{CustomerID: "c-002", Name: "Siti Rahayu", Email: "siti@example.com", Phone: "082345678901", City: "Bandung", Tier: "silver"},
	{CustomerID: "c-003", Name: "Ahmad Hidayat", Email: "ahmad@example.com", Phone: "083456789012", City: "Surabaya", Tier: "bronze"},
	{CustomerID: "c-004", Name: "Dewi Lestari", Email: "dewi@example.com", Phone: "084567890123", City: "Yogyakarta", Tier: "platinum"},
}

var sampleAddresses = []CustomerAddress{
	{AddressID: "a-001", CustomerID: "c-001", Label: "home", Street: "Jl. Sudirman No. 1", City: "Jakarta", PostalCode: "10110", IsDefault: true},
	{AddressID: "a-002", CustomerID: "c-001", Label: "office", Street: "Jl. Thamrin No. 5", City: "Jakarta", PostalCode: "10230", IsDefault: false},
	{AddressID: "a-003", CustomerID: "c-002", Label: "home", Street: "Jl. Braga No. 10", City: "Bandung", PostalCode: "40111", IsDefault: true},
	{AddressID: "a-004", CustomerID: "c-003", Label: "home", Street: "Jl. Pemuda No. 20", City: "Surabaya", PostalCode: "60271", IsDefault: true},
	{AddressID: "a-005", CustomerID: "c-004", Label: "home", Street: "Jl. Malioboro No. 3", City: "Yogyakarta", PostalCode: "55213", IsDefault: true},
}

// =============================================================================
// Main
// =============================================================================

func main() {
	log.Println("=== Customer Service (Example API Source) ===")

	// Step 1: Register entities
	log.Println("[1/4] Registering entities...")
	if err := datahub.Register("Customer", Customer{}); err != nil {
		log.Fatalf("Failed to register Customer: %v", err)
	}
	if err := datahub.Register("CustomerAddress", CustomerAddress{}); err != nil {
		log.Fatalf("Failed to register CustomerAddress: %v", err)
	}
	log.Println("  ✓ Registered: Customer, CustomerAddress")

	// Step 2: Declare relations
	log.Println("[2/4] Declaring relations...")
	if err := datahub.Relate("CustomerAddress", "customer_id", "Customer", "customer_id"); err != nil {
		log.Fatalf("Failed to declare relation: %v", err)
	}
	log.Println("  ✓ Relations: CustomerAddress→Customer")

	// Step 3: Sync schema
	log.Println("[3/4] Syncing schema to Governance Registry...")
	governanceURL := getEnv("GOVERNANCE_URL", "http://localhost:8080")

	result, err := datahub.Sync(datahub.SyncConfig{
		GovernanceURL: governanceURL,
		RootPath:      "/api/v1",
		Services: []datahub.ServiceConfig{
			{
				Name:     "customer-service",
				Path:     "/customers",
				Entities: []string{"Customer", "CustomerAddress"},
			},
		},
		MaxRetries: 3,
	})
	if err != nil {
		log.Printf("  ⚠ Schema sync failed: %v", err)
		log.Println("  → Continuing without sync.")
	} else {
		log.Printf("  ✓ Schema synced! Version ID: %s", result.SchemaVersionID)
	}

	// Step 4: Start server
	port := getEnv("PORT", "8083")
	log.Printf("[4/4] Starting GraphQL server on :%s...", port)

	customerType, _ := datahub.BuildGraphQLType("Customer")
	addressType, _ := datahub.BuildGraphQLType("CustomerAddress")

	schema := buildSchema(customerType, addressType)

	http.HandleFunc("/graphql", func(w http.ResponseWriter, r *http.Request) {
		handleGraphQL(w, r, schema)
	})
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok", "service": "customer-service"})
	})

	log.Printf("  ✓ Customer Service ready at http://localhost:%s/graphql", port)
	log.Println("")
	log.Println("Cross-service relation setup (run after both services are synced):")
	log.Println(`  curl -X POST http://localhost:8080/admin/relations/cross-service \`)
	log.Println(`    -H "Content-Type: application/json" \`)
	log.Println(`    -d '{"source_service_id":"merchant-service","source_entity":"Order","source_field":"customer_id","target_service_id":"customer-service","target_entity":"Customer","target_field":"customer_id"}'`)

	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func buildSchema(customerType, addressType *graphql.Object) graphql.Schema {
	queryType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"customers": &graphql.Field{
				Type: graphql.NewList(customerType),
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					return toSlice(sampleCustomers), nil
				},
			},
			"customer_addresses": &graphql.Field{
				Type: graphql.NewList(addressType),
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					return toSlice(sampleAddresses), nil
				},
			},
		},
	})

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: queryType})
	if err != nil {
		log.Fatalf("Failed to create schema: %v", err)
	}
	return schema
}

func handleGraphQL(w http.ResponseWriter, r *http.Request, schema graphql.Schema) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Query     string                 `json:"query"`
		Variables map[string]interface{} `json:"variables"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	result := graphql.Do(graphql.Params{
		Schema:         schema,
		RequestString:  req.Query,
		VariableValues: req.Variables,
	})

	response := datahub.NewResponse(result.Data)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func toSlice[T any](items []T) []interface{} {
	result := make([]interface{}, len(items))
	for i, item := range items {
		b, _ := json.Marshal(item)
		var m map[string]interface{}
		json.Unmarshal(b, &m)
		result[i] = m
	}
	return result
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
