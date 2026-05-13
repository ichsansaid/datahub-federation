package generators

import (
	"fmt"

	"pgregory.net/rapid"
)

// TemplateConfig holds generated response template configuration.
type TemplateConfig struct {
	Root TemplateNodeConfig
}

// TemplateNodeConfig represents a node in the response template tree.
type TemplateNodeConfig struct {
	Entity   string
	JoinOn   []JoinKeyConfig
	Children []TemplateNodeConfig
}

// JoinKeyConfig defines how a child entity joins to its parent entity.
type JoinKeyConfig struct {
	ParentField string
	ChildField  string
}

// GenJoinKey generates a random JoinKeyConfig with valid field names.
func GenJoinKey(t *rapid.T, label string) JoinKeyConfig {
	return JoinKeyConfig{
		ParentField: GenFieldName(t, label+"_parent_field"),
		ChildField:  GenFieldName(t, label+"_child_field"),
	}
}

// GenJoinKeys generates 1-3 join keys for a template node.
func GenJoinKeys(t *rapid.T, label string) []JoinKeyConfig {
	count := rapid.IntRange(1, 3).Draw(t, label+"_joinKeyCount")
	keys := make([]JoinKeyConfig, count)
	for i := 0; i < count; i++ {
		keys[i] = GenJoinKey(t, fmt.Sprintf("%s_jk_%d", label, i))
	}
	return keys
}

// GenResponseTemplate generates a random ResponseTemplate with 1-3 depth levels.
// availableEntities provides the pool of entity names to use in the template.
// If availableEntities is empty, random entity names are generated.
func GenResponseTemplate(t *rapid.T, availableEntities []string) TemplateConfig {
	maxDepth := rapid.IntRange(1, 3).Draw(t, "templateDepth")

	// If no entities provided, generate some
	if len(availableEntities) == 0 {
		numEntities := rapid.IntRange(2, 5).Draw(t, "genEntitiesCount")
		availableEntities = make([]string, numEntities)
		for i := 0; i < numEntities; i++ {
			availableEntities[i] = GenEntityName(t, fmt.Sprintf("tmpl_entity_%d", i))
		}
	}

	root := genTemplateNode(t, availableEntities, 0, maxDepth, "root")
	return TemplateConfig{Root: root}
}

// genTemplateNode recursively generates a TemplateNodeConfig up to maxDepth.
func genTemplateNode(t *rapid.T, entities []string, currentDepth, maxDepth int, label string) TemplateNodeConfig {
	// Pick an entity for this node
	entityIdx := rapid.IntRange(0, len(entities)-1).Draw(t, label+"_entityIdx")
	entity := entities[entityIdx]

	node := TemplateNodeConfig{
		Entity: entity,
	}

	// Root node has no join keys; children do
	if currentDepth > 0 {
		node.JoinOn = GenJoinKeys(t, label)
	}

	// Generate children if we haven't reached max depth
	if currentDepth < maxDepth {
		numChildren := rapid.IntRange(0, 3).Draw(t, label+"_numChildren")
		if numChildren > 0 {
			node.Children = make([]TemplateNodeConfig, numChildren)
			for i := 0; i < numChildren; i++ {
				node.Children[i] = genTemplateNode(
					t, entities, currentDepth+1, maxDepth,
					fmt.Sprintf("%s_child_%d", label, i),
				)
			}
		}
	}

	return node
}

// GenFlatTemplate generates a template with only a root node (no children).
func GenFlatTemplate(t *rapid.T, rootEntity string) TemplateConfig {
	return TemplateConfig{
		Root: TemplateNodeConfig{
			Entity: rootEntity,
		},
	}
}

// GenTemplateWithKnownJoinKeys generates a template where the join keys match
// specific field names. This is useful for testing with bundles that have known
// join fields.
func GenTemplateWithKnownJoinKeys(t *rapid.T, parentEntity, childEntity, parentField, childField string) TemplateConfig {
	return TemplateConfig{
		Root: TemplateNodeConfig{
			Entity: parentEntity,
			Children: []TemplateNodeConfig{
				{
					Entity: childEntity,
					JoinOn: []JoinKeyConfig{
						{
							ParentField: parentField,
							ChildField:  childField,
						},
					},
				},
			},
		},
	}
}

// GenTemplateWithCompositeJoinKeys generates a template with composite (multi-field)
// join keys between parent and child entities.
func GenTemplateWithCompositeJoinKeys(t *rapid.T, parentEntity, childEntity string, joinFields []string) TemplateConfig {
	joinKeys := make([]JoinKeyConfig, len(joinFields))
	for i, f := range joinFields {
		joinKeys[i] = JoinKeyConfig{
			ParentField: f,
			ChildField:  f,
		}
	}

	return TemplateConfig{
		Root: TemplateNodeConfig{
			Entity: parentEntity,
			Children: []TemplateNodeConfig{
				{
					Entity: childEntity,
					JoinOn: joinKeys,
				},
			},
		},
	}
}

// GenDeepTemplate generates a template with exactly the specified depth,
// using the provided entities in order (one per level).
func GenDeepTemplate(t *rapid.T, entities []string) TemplateConfig {
	if len(entities) == 0 {
		return TemplateConfig{Root: TemplateNodeConfig{Entity: "empty"}}
	}

	root := TemplateNodeConfig{Entity: entities[0]}
	current := &root

	for i := 1; i < len(entities); i++ {
		child := TemplateNodeConfig{
			Entity: entities[i],
			JoinOn: GenJoinKeys(t, fmt.Sprintf("deep_%d", i)),
		}
		current.Children = []TemplateNodeConfig{child}
		current = &current.Children[0]
	}

	return TemplateConfig{Root: root}
}

// Depth returns the maximum depth of the template tree.
func (tc TemplateConfig) Depth() int {
	return nodeDepth(tc.Root)
}

// nodeDepth recursively calculates the depth of a template node.
func nodeDepth(node TemplateNodeConfig) int {
	if len(node.Children) == 0 {
		return 1
	}
	maxChildDepth := 0
	for _, child := range node.Children {
		d := nodeDepth(child)
		if d > maxChildDepth {
			maxChildDepth = d
		}
	}
	return 1 + maxChildDepth
}

// AllEntities returns all entity names referenced in the template.
func (tc TemplateConfig) AllEntities() []string {
	var entities []string
	collectEntities(tc.Root, &entities)
	return entities
}

// collectEntities recursively collects entity names from template nodes.
func collectEntities(node TemplateNodeConfig, entities *[]string) {
	*entities = append(*entities, node.Entity)
	for _, child := range node.Children {
		collectEntities(child, entities)
	}
}
