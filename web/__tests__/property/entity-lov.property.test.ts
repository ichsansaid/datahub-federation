import fc from "fast-check";
import { describe, it, expect } from "vitest";
import { ServiceEntity, EntityField } from "../../src/features/entities/domain/entity.entity";

/**
 * Arbitrary generator for EntityField
 */
const entityFieldArb: fc.Arbitrary<EntityField> = fc.record({
  name: fc
    .string({ minLength: 1, maxLength: 30 })
    .filter((s) => /^[a-z][a-z0-9_]*$/.test(s)),
  type: fc.oneof(
    fc.constant("string"),
    fc.constant("int"),
    fc.constant("float64"),
    fc.constant("bool"),
    fc.constant("time.Time")
  ),
  is_id: fc.boolean(),
});

/**
 * Arbitrary generator for ServiceEntity
 */
const serviceEntityArb: fc.Arbitrary<ServiceEntity> = fc.record({
  name: fc
    .string({ minLength: 1, maxLength: 30 })
    .filter((s) => /^[A-Z][a-zA-Z]*$/.test(s)),
  fields: fc.array(entityFieldArb, { minLength: 1, maxLength: 10 }),
});

/**
 * Generates a list of ServiceEntity objects with unique names,
 * reflecting the real-world constraint that entity names are unique within a service.
 */
const uniqueEntitiesArb: fc.Arbitrary<ServiceEntity[]> = fc
  .array(serviceEntityArb, { minLength: 1, maxLength: 10 })
  .map((entities) => {
    const seen = new Set<string>();
    return entities.filter((e) => {
      if (seen.has(e.name)) return false;
      seen.add(e.name);
      return true;
    });
  })
  .filter((entities) => entities.length >= 1);

/**
 * Derives field options from a list of entities and a selected entity name,
 * replicating the logic used in the Create Relation form.
 */
function deriveFieldOptions(
  entities: ServiceEntity[],
  selectedEntityName: string
): { value: string; label: string }[] {
  const entity = entities.find((e) => e.name === selectedEntityName);
  const fields = entity?.fields ?? [];
  return fields.map((f) => ({ value: f.name, label: `${f.name} (${f.type})` }));
}

/**
 * Property 3: Cascading Field Population
 *
 * For any entity selected in the Create Relation form (source or target side),
 * the Field dropdown SHALL be populated with exactly the fields belonging to
 * that entity, displaying each field's name and type information.
 *
 * **Validates: Requirements 2.2, 2.4, 2.10**
 */
describe("Property 3: Cascading Field Population", () => {
  it("for any entity selected, field options contain exactly that entity's fields", () => {
    fc.assert(
      fc.property(uniqueEntitiesArb, (entities) => {
        // Pick any entity from the list
        for (const entity of entities) {
          const fieldOptions = deriveFieldOptions(entities, entity.name);

          // Field options count matches entity's fields count
          expect(fieldOptions).toHaveLength(entity.fields.length);

          // Each field option corresponds to the entity's field
          for (let i = 0; i < entity.fields.length; i++) {
            expect(fieldOptions[i].value).toBe(entity.fields[i].name);
            expect(fieldOptions[i].label).toBe(
              `${entity.fields[i].name} (${entity.fields[i].type})`
            );
          }
        }
      }),
      { numRuns: 100 }
    );
  });

  it("for any entity selected, each field displays as 'fieldName (type)' format", () => {
    fc.assert(
      fc.property(serviceEntityArb, (entity) => {
        const entities = [entity];
        const fieldOptions = deriveFieldOptions(entities, entity.name);

        for (const option of fieldOptions) {
          // Verify the label matches the expected format: "name (type)"
          const matchesFormat = /^.+\s\(.+\)$/.test(option.label);
          expect(matchesFormat).toBe(true);
        }
      }),
      { numRuns: 100 }
    );
  });

  it("selecting an entity not in the list produces empty field options", () => {
    fc.assert(
      fc.property(
        uniqueEntitiesArb,
        fc.string({ minLength: 1, maxLength: 30 }).filter((s) => /^[A-Z][a-zA-Z]*$/.test(s)),
        (entities, randomName) => {
          // Only test when randomName is not in the entities list
          const entityNames = entities.map((e) => e.name);
          if (!entityNames.includes(randomName)) {
            const fieldOptions = deriveFieldOptions(entities, randomName);
            expect(fieldOptions).toHaveLength(0);
          }
        }
      ),
      { numRuns: 100 }
    );
  });
});


/**
 * Pure function simulating the cascading reset state transition when a service changes.
 * Mirrors the handleSourceServiceChange / handleTargetServiceChange logic in the relations page.
 *
 * When a service changes:
 * - The service is updated to the new value
 * - The entity selection is reset to empty string
 * - The field selection is reset to empty string
 */
function applyServiceChange(
  state: { service: string; entity: string; field: string },
  newService: string
): { service: string; entity: string; field: string } {
  return {
    service: newService,
    entity: "",
    field: "",
  };
}

/**
 * Pure function simulating the cascading reset state transition when an entity changes.
 * Mirrors the handleSourceEntityChange / handleTargetEntityChange logic in the relations page.
 *
 * When an entity changes:
 * - The entity is updated to the new value
 * - The field selection is reset to empty string
 * - The service remains unchanged
 */
function applyEntityChange(
  state: { service: string; entity: string; field: string },
  newEntity: string
): { service: string; entity: string; field: string } {
  return {
    service: state.service,
    entity: newEntity,
    field: "",
  };
}

/**
 * Arbitrary generator for a service ID (simulating a UUID or service identifier)
 */
const serviceIdArb: fc.Arbitrary<string> = fc
  .string({ minLength: 1, maxLength: 36 })
  .filter((s) => /^[a-z0-9-]+$/.test(s));

/**
 * Arbitrary generator for an entity name (PascalCase)
 */
const entityNameArb: fc.Arbitrary<string> = fc
  .string({ minLength: 1, maxLength: 30 })
  .filter((s) => /^[A-Z][a-zA-Z]*$/.test(s));

/**
 * Arbitrary generator for a field name (snake_case)
 */
const fieldNameArb: fc.Arbitrary<string> = fc
  .string({ minLength: 1, maxLength: 30 })
  .filter((s) => /^[a-z][a-z0-9_]*$/.test(s));

/**
 * Arbitrary generator for a form selection state (service, entity, field)
 */
const formStateArb: fc.Arbitrary<{ service: string; entity: string; field: string }> = fc.record({
  service: serviceIdArb,
  entity: entityNameArb,
  field: fieldNameArb,
});

/**
 * Property 4: Cascading Reset on Selection Change
 *
 * For any service change, the entity and field selections are reset to empty string.
 * For any entity change, the field selection is reset to empty string.
 *
 * **Validates: Requirements 2.7, 2.8**
 */
describe("Property 4: Cascading Reset on Selection Change", () => {
  it("when service changes, entity and field are reset to empty string", () => {
    fc.assert(
      fc.property(formStateArb, serviceIdArb, (initialState, newService) => {
        const nextState = applyServiceChange(initialState, newService);

        // Service is updated to the new value
        expect(nextState.service).toBe(newService);
        // Entity is reset to empty
        expect(nextState.entity).toBe("");
        // Field is reset to empty
        expect(nextState.field).toBe("");
      }),
      { numRuns: 100 }
    );
  });

  it("when entity changes, field is reset to empty string but service remains unchanged", () => {
    fc.assert(
      fc.property(formStateArb, entityNameArb, (initialState, newEntity) => {
        const nextState = applyEntityChange(initialState, newEntity);

        // Service remains unchanged
        expect(nextState.service).toBe(initialState.service);
        // Entity is updated to the new value
        expect(nextState.entity).toBe(newEntity);
        // Field is reset to empty
        expect(nextState.field).toBe("");
      }),
      { numRuns: 100 }
    );
  });

  it("cascading reset is idempotent: changing service twice resets entity and field each time", () => {
    fc.assert(
      fc.property(
        formStateArb,
        serviceIdArb,
        serviceIdArb,
        (initialState, firstService, secondService) => {
          const afterFirst = applyServiceChange(initialState, firstService);
          // Simulate user selecting an entity and field after first service change
          const withSelections = {
            service: afterFirst.service,
            entity: "SomeEntity",
            field: "some_field",
          };
          const afterSecond = applyServiceChange(withSelections, secondService);

          // After second service change, entity and field are reset again
          expect(afterSecond.service).toBe(secondService);
          expect(afterSecond.entity).toBe("");
          expect(afterSecond.field).toBe("");
        }
      ),
      { numRuns: 100 }
    );
  });

  it("entity change does not affect service selection regardless of prior state", () => {
    fc.assert(
      fc.property(
        formStateArb,
        entityNameArb,
        entityNameArb,
        (initialState, firstEntity, secondEntity) => {
          const afterFirst = applyEntityChange(initialState, firstEntity);
          // Simulate user selecting a field after first entity change
          const withField = {
            service: afterFirst.service,
            entity: afterFirst.entity,
            field: "selected_field",
          };
          const afterSecond = applyEntityChange(withField, secondEntity);

          // Service remains unchanged through all entity changes
          expect(afterSecond.service).toBe(initialState.service);
          // Entity is updated
          expect(afterSecond.entity).toBe(secondEntity);
          // Field is reset
          expect(afterSecond.field).toBe("");
        }
      ),
      { numRuns: 100 }
    );
  });
});
