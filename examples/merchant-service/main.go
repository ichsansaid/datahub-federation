// Package main demonstrates an example API Source (Merchant Service) that uses
// the Base Contract Library to register entities, declare relations, sync schema
// to the Governance Registry, and serve data via GraphQL.
//
// This is a complete working example showing how a Backend Engineer would
// integrate their service with the Datahub Federation system.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/datahub-federation/datahub-federation/pkg/datahub"
	"github.com/graphql-go/graphql"
)

// =============================================================================
// Domain Entities — Defined by the Backend Engineer with datahub struct tags
// =============================================================================

// Merchant represents a merchant/store in the system.
type Merchant struct {
	MerchantID string `json:"merchant_id" datahub:"id"`
	Name       string `json:"name" datahub:"field"`
	Email      string `json:"email" datahub:"field"`
	Address    string `json:"address" datahub:"field"`
	IsActive   bool   `json:"is_active" datahub:"field"`
}

// Product represents a product sold by a merchant.
type Product struct {
	ProductID  string  `json:"product_id" datahub:"id"`
	MerchantID string  `json:"merchant_id" datahub:"field"`
	Title      string  `json:"title" datahub:"field"`
	Price      float64 `json:"price" datahub:"field"`
	Category   string  `json:"category" datahub:"field"`
	Stock      int     `json:"stock" datahub:"field"`
}

// Order represents a customer order.
type Order struct {
	OrderID    string  `json:"order_id" datahub:"id"`
	MerchantID string  `json:"merchant_id" datahub:"field"`
	ProductID  string  `json:"product_id" datahub:"field"`
	CustomerID string  `json:"customer_id" datahub:"field"`
	Quantity   int     `json:"quantity" datahub:"field"`
	TotalPrice float64 `json:"total_price" datahub:"field"`
	Status     string  `json:"status" datahub:"field"`
}

// MerchantBundle is the bundle struct that groups related entities.
// The Base Contract Library auto-detects slice fields of registered entities
// as bundle fields for GraphQL type generation.
type MerchantBundle struct {
	MerchantID string    `json:"merchant_id" datahub:"id"`
	Merchants  []Merchant `json:"merchants"`
	Products   []Product  `json:"products"`
	Orders     []Order    `json:"orders"`
}

// =============================================================================
// Sample Data — In a real service, this would come from a database
// =============================================================================

var sampleMerchants = []Merchant{
	{MerchantID: "m-001", Name: "Toko Elektronik Jaya", Email: "jaya@example.com", Address: "Jakarta", IsActive: true},
	{MerchantID: "m-002", Name: "Warung Makan Sederhana", Email: "sederhana@example.com", Address: "Bandung", IsActive: true},
	{MerchantID: "m-003", Name: "Apotek Sehat Selalu", Email: "sehat@example.com", Address: "Surabaya", IsActive: false},
}

var sampleProducts = []Product{
	{ProductID: "p-001", MerchantID: "m-001", Title: "Laptop Gaming", Price: 15000000, Category: "electronics", Stock: 10},
	{ProductID: "p-002", MerchantID: "m-001", Title: "Mouse Wireless", Price: 250000, Category: "electronics", Stock: 50},
	{ProductID: "p-003", MerchantID: "m-002", Title: "Nasi Goreng Spesial", Price: 25000, Category: "food", Stock: 100},
	{ProductID: "p-004", MerchantID: "m-002", Title: "Es Teh Manis", Price: 8000, Category: "beverage", Stock: 200},
}

var sampleOrders = []Order{
	{OrderID: "o-001", MerchantID: "m-001", ProductID: "p-001", CustomerID: "c-001", Quantity: 1, TotalPrice: 15000000, Status: "completed"},
	{OrderID: "o-002", MerchantID: "m-001", ProductID: "p-002", CustomerID: "c-002", Quantity: 2, TotalPrice: 500000, Status: "completed"},
	{OrderID: "o-003", MerchantID: "m-002", ProductID: "p-003", CustomerID: "c-001", Quantity: 3, TotalPrice: 75000, Status: "pending"},
	{OrderID: "o-004", MerchantID: "m-002", ProductID: "p-004", CustomerID: "c-003", Quantity: 5, TotalPrice: 40000, Status: "processing"},
}

// =============================================================================
// Main — Register entities, declare relations, sync schema, serve GraphQL
// =============================================================================

func main() {
	log.Println("=== Merchant Service (Example API Source) ===")

	// -------------------------------------------------------------------------
	// Step 1: Register entities with the Base Contract Library
	// -------------------------------------------------------------------------
	log.Println("[1/5] Registering entities...")

	if err := datahub.Register("Merchant", Merchant{}); err != nil {
		log.Fatalf("Failed to register Merchant: %v", err)
	}
	if err := datahub.Register("Product", Product{}); err != nil {
		log.Fatalf("Failed to register Product: %v", err)
	}
	if err := datahub.Register("Order", Order{}); err != nil {
		log.Fatalf("Failed to register Order: %v", err)
	}

	log.Println("  ✓ Registered: Merchant, Product, Order")

	// -------------------------------------------------------------------------
	// Step 2: Declare intra-service relations
	// -------------------------------------------------------------------------
	log.Println("[2/5] Declaring relations...")

	// Product belongs to Merchant (via merchant_id)
	if err := datahub.Relate("Product", "merchant_id", "Merchant", "merchant_id"); err != nil {
		log.Fatalf("Failed to declare Product→Merchant relation: %v", err)
	}

	// Order belongs to Merchant (via merchant_id)
	if err := datahub.Relate("Order", "merchant_id", "Merchant", "merchant_id"); err != nil {
		log.Fatalf("Failed to declare Order→Merchant relation: %v", err)
	}

	// Order references Product (via product_id)
	if err := datahub.Relate("Order", "product_id", "Product", "product_id"); err != nil {
		log.Fatalf("Failed to declare Order→Product relation: %v", err)
	}

	log.Println("  ✓ Relations: Product→Merchant, Order→Merchant, Order→Product")

	// -------------------------------------------------------------------------
	// Step 3: Sync schema to Governance Registry
	// -------------------------------------------------------------------------
	log.Println("[3/5] Syncing schema to Governance Registry...")

	governanceURL := getEnv("GOVERNANCE_URL", "http://localhost:8080")

	result, err := datahub.Sync(datahub.SyncConfig{
		GovernanceURL: governanceURL,
		RootPath:      "/api/v1",
		Services: []datahub.ServiceConfig{
			{
				Name:     "merchant-service",
				Path:     "/merchants",
				Entities: []string{"Merchant", "Product", "Order"},
			},
		},
		MaxRetries:   3,
	})
	if err != nil {
		log.Printf("  ⚠ Schema sync failed (Governance Registry may not be running): %v", err)
		log.Println("  → Continuing without sync. Start Governance Registry and restart this service.")
	} else {
		log.Printf("  ✓ Schema synced! Version ID: %s", result.SchemaVersionID)
		for _, svc := range result.Services {
			log.Printf("    - %s: %s (version: %s)", svc.Name, svc.Status, svc.SchemaVersionID)
		}
	}

	// -------------------------------------------------------------------------
	// Step 4: Build GraphQL types from registered entities
	// -------------------------------------------------------------------------
	log.Println("[4/5] Building GraphQL schema...")

	merchantType, err := datahub.BuildGraphQLType("Merchant")
	if err != nil {
		log.Fatalf("Failed to build Merchant GraphQL type: %v", err)
	}

	productType, err := datahub.BuildGraphQLType("Product")
	if err != nil {
		log.Fatalf("Failed to build Product GraphQL type: %v", err)
	}

	orderType, err := datahub.BuildGraphQLType("Order")
	if err != nil {
		log.Fatalf("Failed to build Order GraphQL type: %v", err)
	}

	log.Println("  ✓ GraphQL types built: Merchant, Product, Order")

	// -------------------------------------------------------------------------
	// Step 5: Start GraphQL HTTP server
	// -------------------------------------------------------------------------
	port := getEnv("PORT", "8082")
	log.Printf("[5/5] Starting GraphQL server on :%s...", port)

	schema := buildGraphQLSchema(merchantType, productType, orderType)

	http.HandleFunc("/graphql", func(w http.ResponseWriter, r *http.Request) {
		handleGraphQL(w, r, schema)
	})

	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok", "service": "merchant-service"})
	})

	log.Printf("  ✓ Merchant Service ready at http://localhost:%s/graphql", port)
	log.Printf("  ✓ Health check at http://localhost:%s/health", port)
	log.Println("")
	log.Println("Example query:")
	log.Println(`  curl -X POST http://localhost:` + port + `/graphql \`)
	log.Println(`    -H "Content-Type: application/json" \`)
	log.Println(`    -d '{"query": "{ merchants { merchant_id name } products { product_id title price } }"}'`)

	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

// =============================================================================
// GraphQL Schema & Handler
// =============================================================================

func buildGraphQLSchema(merchantType, productType, orderType *graphql.Object) graphql.Schema {
	queryType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			// Bundle query: returns all entities in flat/sejajar format
			"merchants": &graphql.Field{
				Type: graphql.NewList(merchantType),
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					return toInterfaceSlice(sampleMerchants), nil
				},
			},
			"products": &graphql.Field{
				Type: graphql.NewList(productType),
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					return toInterfaceSlice(sampleProducts), nil
				},
			},
			"orders": &graphql.Field{
				Type: graphql.NewList(orderType),
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					return toInterfaceSlice(sampleOrders), nil
				},
			},
		},
	})

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: queryType,
	})
	if err != nil {
		log.Fatalf("Failed to create GraphQL schema: %v", err)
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
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	result := graphql.Do(graphql.Params{
		Schema:         schema,
		RequestString:  req.Query,
		VariableValues: req.Variables,
	})

	// Wrap in datahub.Response format
	response := datahub.NewResponse(result.Data)
	if len(result.Errors) > 0 {
		errors := make([]datahub.ResponseError, len(result.Errors))
		for i, e := range result.Errors {
			errors[i] = datahub.ResponseError{
				Source:  "merchant-service",
				Type:    "graphql_error",
				Message: e.Message,
			}
		}
		response.Errors = errors
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// =============================================================================
// Helpers
// =============================================================================

func toInterfaceSlice[T any](items []T) []interface{} {
	result := make([]interface{}, len(items))
	for i, item := range items {
		// Convert struct to map for GraphQL resolver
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

func init() {
	// Suppress unused import warning
	_ = fmt.Sprintf
}
