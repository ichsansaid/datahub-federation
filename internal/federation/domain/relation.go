package domain

// IntraRelation represents a relationship between entities within the same service.
type IntraRelation struct {
	SourceEntity string
	SourceField  string
	TargetEntity string
	TargetField  string
}

// CrossRelation represents a relationship between entities across different services.
type CrossRelation struct {
	SourceServiceName string
	SourceEntity      string
	SourceField       string
	TargetServiceName string
	TargetEntity      string
	TargetField       string
}
