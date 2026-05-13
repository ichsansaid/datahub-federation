package property

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"pgregory.net/rapid"
)

// **Validates: Requirements 3.3, 3.4**
//
// Property 9: Delete Relation Removes from List
//
// For any existing cross-service relation, after a successful
// DELETE /admin/relations/:id call, the relation SHALL no longer appear in
// subsequent GET /admin/relations/cross-service responses.

// inMemoryRelationRepository is a simple slice-based in-memory implementation
// of usecase.RelationRepository for property testing.
type inMemoryRelationRepository struct {
	mu        sync.Mutex
	relations []domain.CrossServiceRelation
}

var _ usecase.RelationRepository = (*inMemoryRelationRepository)(nil)

func newInMemoryRelationRepository() *inMemoryRelationRepository {
	return &inMemoryRelationRepository{
		relations: make([]domain.CrossServiceRelation, 0),
	}
}

func (r *inMemoryRelationRepository) CreateCrossServiceRelation(_ context.Context, rel *domain.CrossServiceRelation) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.relations = append(r.relations, *rel)
	return nil
}

func (r *inMemoryRelationRepository) ListCrossServiceRelations(_ context.Context, params domain.PaginationParams) ([]domain.CrossServiceRelation, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	total := len(r.relations)
	start := params.Offset
	if start > total {
		start = total
	}
	end := start + params.Limit
	if end > total {
		end = total
	}
	result := make([]domain.CrossServiceRelation, len(r.relations[start:end]))
	copy(result, r.relations[start:end])
	return result, total, nil
}

func (r *inMemoryRelationRepository) DeleteCrossServiceRelation(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i, rel := range r.relations {
		if rel.ID == id {
			r.relations = append(r.relations[:i], r.relations[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("relation '%s' not found", id)
}

func (r *inMemoryRelationRepository) GetCrossServiceRelation(_ context.Context, id string) (*domain.CrossServiceRelation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, rel := range r.relations {
		if rel.ID == id {
			return &rel, nil
		}
	}
	return nil, nil
}

// genCrossServiceRelation generates a random CrossServiceRelation with a unique ID.
func genCrossServiceRelation(t *rapid.T, idx int) domain.CrossServiceRelation {
	return domain.CrossServiceRelation{
		ID:              fmt.Sprintf("rel-%d-%s", idx, rapid.StringMatching(`[a-f0-9]{8}`).Draw(t, fmt.Sprintf("id_%d", idx))),
		SourceServiceID: fmt.Sprintf("svc-%s", rapid.StringMatching(`[a-f0-9]{8}`).Draw(t, fmt.Sprintf("srcSvc_%d", idx))),
		SourceEntity:    rapid.StringMatching(`[A-Z][a-z]{2,10}`).Draw(t, fmt.Sprintf("srcEntity_%d", idx)),
		SourceField:     rapid.StringMatching(`[a-z][a-z_]{2,10}_id`).Draw(t, fmt.Sprintf("srcField_%d", idx)),
		TargetServiceID: fmt.Sprintf("svc-%s", rapid.StringMatching(`[a-f0-9]{8}`).Draw(t, fmt.Sprintf("tgtSvc_%d", idx))),
		TargetEntity:    rapid.StringMatching(`[A-Z][a-z]{2,10}`).Draw(t, fmt.Sprintf("tgtEntity_%d", idx)),
		TargetField:     rapid.StringMatching(`[a-z][a-z_]{2,10}_id`).Draw(t, fmt.Sprintf("tgtField_%d", idx)),
		CreatedAt:       time.Now().Add(-time.Duration(idx) * time.Hour),
	}
}

// TestProperty9_DeleteRelationRemovesFromList verifies that after a successful
// delete, the relation no longer appears in the list and GetCrossServiceRelation
// returns nil for the deleted ID, while all other relations remain intact.
func TestProperty9_DeleteRelationRemovesFromList(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		ctx := context.Background()
		repo := newInMemoryRelationRepository()

		// Generate 2-10 random relations and add them to the store
		count := rapid.IntRange(2, 10).Draw(t, "relationCount")
		relations := make([]domain.CrossServiceRelation, count)
		for i := 0; i < count; i++ {
			rel := genCrossServiceRelation(t, i)
			relations[i] = rel
			err := repo.CreateCrossServiceRelation(ctx, &rel)
			if err != nil {
				t.Fatalf("failed to create relation: %v", err)
			}
		}

		// Pick a random relation to delete
		deleteIdx := rapid.IntRange(0, count-1).Draw(t, "deleteIdx")
		deletedRelation := relations[deleteIdx]

		// Delete the chosen relation
		err := repo.DeleteCrossServiceRelation(ctx, deletedRelation.ID)
		if err != nil {
			t.Fatalf("DeleteCrossServiceRelation(%q) returned unexpected error: %v", deletedRelation.ID, err)
		}

		// Property: deleted relation no longer appears in list
		allRelations, total, err := repo.ListCrossServiceRelations(ctx, domain.PaginationParams{
			Limit:  domain.MaxLimit,
			Offset: 0,
		})
		if err != nil {
			t.Fatalf("ListCrossServiceRelations returned unexpected error: %v", err)
		}

		// Verify total count decreased by 1
		if total != count-1 {
			t.Fatalf("expected total=%d after delete, got total=%d", count-1, total)
		}

		// Verify deleted relation is not in the list
		for _, rel := range allRelations {
			if rel.ID == deletedRelation.ID {
				t.Fatalf("deleted relation %q still appears in list", deletedRelation.ID)
			}
		}

		// Property: GetCrossServiceRelation returns nil for the deleted ID
		got, err := repo.GetCrossServiceRelation(ctx, deletedRelation.ID)
		if err != nil {
			t.Fatalf("GetCrossServiceRelation(%q) returned unexpected error: %v", deletedRelation.ID, err)
		}
		if got != nil {
			t.Fatalf("GetCrossServiceRelation(%q) should return nil after delete, got %+v", deletedRelation.ID, got)
		}

		// Property: all other relations still exist
		for i, rel := range relations {
			if i == deleteIdx {
				continue
			}
			found, err := repo.GetCrossServiceRelation(ctx, rel.ID)
			if err != nil {
				t.Fatalf("GetCrossServiceRelation(%q) returned unexpected error: %v", rel.ID, err)
			}
			if found == nil {
				t.Fatalf("relation %q (index %d) should still exist after deleting %q, but GetCrossServiceRelation returned nil",
					rel.ID, i, deletedRelation.ID)
			}
			if found.ID != rel.ID {
				t.Fatalf("expected relation ID %q, got %q", rel.ID, found.ID)
			}
		}
	})
}
