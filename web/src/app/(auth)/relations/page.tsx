"use client";

import { useState, useMemo } from "react";
import { useSearchParams } from "next/navigation";
import { useRelations } from "@/features/relations/hooks/use-relations";
import { useServices } from "@/features/services/hooks/use-services";
import { useServiceEntities } from "@/features/entities/hooks/use-service-entities";
import { CrossServiceRelation, CreateRelationRequest } from "@/features/relations/domain/relation.entity";
import { useToast } from "@shared/components/toast";
import { Table } from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { Select } from "@/components/ui/select";
import { Modal } from "@/components/ui/modal";
import { Card } from "@/components/ui/card";
import { Pagination } from "@/components/ui/pagination";

export default function RelationsPage() {
  const searchParams = useSearchParams();
  const { addToast } = useToast();

  const [limit, setLimit] = useState(Number(searchParams.get("limit")) || 20);
  const [offset, setOffset] = useState(Number(searchParams.get("offset")) || 0);

  const paginationParams = useMemo(() => ({ limit, offset }), [limit, offset]);

  const { relations, pagination, loading, error, create, deleteRelation } = useRelations(paginationParams);
  const { services } = useServices();

  const [showCreateModal, setShowCreateModal] = useState(false);
  const [deleting, setDeleting] = useState<string | null>(null);

  // Form state
  const [formSourceServiceId, setFormSourceServiceId] = useState("");
  const [formSourceEntity, setFormSourceEntity] = useState("");
  const [formSourceField, setFormSourceField] = useState("");
  const [formTargetServiceId, setFormTargetServiceId] = useState("");
  const [formTargetEntity, setFormTargetEntity] = useState("");
  const [formTargetField, setFormTargetField] = useState("");
  const [formError, setFormError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  // Derive service names from IDs for the entity hooks
  const sourceServiceName = useMemo(
    () => services.find((s) => s.ID === formSourceServiceId)?.Name ?? null,
    [services, formSourceServiceId]
  );
  const targetServiceName = useMemo(
    () => services.find((s) => s.ID === formTargetServiceId)?.Name ?? null,
    [services, formTargetServiceId]
  );

  // Fetch entities for source and target services
  const {
    entities: sourceEntities,
    loading: sourceEntitiesLoading,
    error: sourceEntitiesError,
    retry: retrySourceEntities,
  } = useServiceEntities(sourceServiceName);

  const {
    entities: targetEntities,
    loading: targetEntitiesLoading,
    error: targetEntitiesError,
    retry: retryTargetEntities,
  } = useServiceEntities(targetServiceName);

  // Derive field options from selected entity
  const sourceFields = useMemo(() => {
    const entity = sourceEntities.find((e) => e.name === formSourceEntity);
    return entity?.fields ?? [];
  }, [sourceEntities, formSourceEntity]);

  const targetFields = useMemo(() => {
    const entity = targetEntities.find((e) => e.name === formTargetEntity);
    return entity?.fields ?? [];
  }, [targetEntities, formTargetEntity]);

  const serviceOptions = [
    { value: "", label: "Select a service..." },
    ...services.map((s) => ({ value: s.ID, label: s.Name })),
  ];

  const sourceEntityOptions = useMemo(() => [
    { value: "", label: sourceEntitiesLoading ? "Loading..." : "Select an entity..." },
    ...sourceEntities.map((e) => ({ value: e.name, label: e.name })),
  ], [sourceEntities, sourceEntitiesLoading]);

  const targetEntityOptions = useMemo(() => [
    { value: "", label: targetEntitiesLoading ? "Loading..." : "Select an entity..." },
    ...targetEntities.map((e) => ({ value: e.name, label: e.name })),
  ], [targetEntities, targetEntitiesLoading]);

  const sourceFieldOptions = useMemo(() => [
    { value: "", label: "Select a field..." },
    ...sourceFields.map((f) => ({ value: f.name, label: `${f.name} (${f.type})` })),
  ], [sourceFields]);

  const targetFieldOptions = useMemo(() => [
    { value: "", label: "Select a field..." },
    ...targetFields.map((f) => ({ value: f.name, label: `${f.name} (${f.type})` })),
  ], [targetFields]);

  const getServiceName = (id: string) => {
    return services.find((s) => s.ID === id)?.Name ?? id;
  };

  // Cascading reset handlers
  const handleSourceServiceChange = (serviceId: string) => {
    setFormSourceServiceId(serviceId);
    setFormSourceEntity("");
    setFormSourceField("");
  };

  const handleSourceEntityChange = (entityName: string) => {
    setFormSourceEntity(entityName);
    setFormSourceField("");
  };

  const handleTargetServiceChange = (serviceId: string) => {
    setFormTargetServiceId(serviceId);
    setFormTargetEntity("");
    setFormTargetField("");
  };

  const handleTargetEntityChange = (entityName: string) => {
    setFormTargetEntity(entityName);
    setFormTargetField("");
  };

  const openCreateModal = () => {
    handleSourceServiceChange("");
    handleTargetServiceChange("");
    setFormError(null);
    setShowCreateModal(true);
  };

  const handleCreate = async () => {
    if (
      !formSourceServiceId ||
      !formSourceEntity ||
      !formSourceField ||
      !formTargetServiceId ||
      !formTargetEntity ||
      !formTargetField
    ) {
      setFormError("All fields are required.");
      return;
    }

    setSaving(true);
    setFormError(null);
    try {
      const data: CreateRelationRequest = {
        source_service_id: formSourceServiceId,
        source_entity: formSourceEntity,
        source_field: formSourceField,
        target_service_id: formTargetServiceId,
        target_entity: formTargetEntity,
        target_field: formTargetField,
      };
      await create(data);
      setShowCreateModal(false);
      addToast("Relation created successfully", "success");
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : "Failed to create relation";
      setFormError(message);
      addToast(message, "error");
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (relation: CrossServiceRelation) => {
    const sourceName = getServiceName(relation.source_service_id);
    const targetName = getServiceName(relation.target_service_id);
    const confirmed = window.confirm(
      `Are you sure you want to delete the relation from ${sourceName}/${relation.source_entity}.${relation.source_field} → ${targetName}/${relation.target_entity}.${relation.target_field}?`
    );

    if (!confirmed) return;

    setDeleting(relation.id);
    try {
      await deleteRelation(relation.id);
      addToast("Relation deleted successfully", "success");
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : "Failed to delete relation";
      addToast(message, "error");
    } finally {
      setDeleting(null);
    }
  };

  const handlePageChange = (newOffset: number) => {
    setOffset(newOffset);
  };

  const handleLimitChange = (newLimit: number) => {
    setLimit(newLimit);
    setOffset(0);
  };

  const columns = [
    {
      key: "source",
      header: "Source",
      render: (r: CrossServiceRelation) => (
        <div className="text-sm">
          <span className="font-medium">{getServiceName(r.source_service_id)}</span>
          <span className="text-gray-500">
            {" "}/ {r.source_entity}.{r.source_field}
          </span>
        </div>
      ),
    },
    {
      key: "arrow",
      header: "",
      render: () => <span className="text-gray-400">→</span>,
    },
    {
      key: "target",
      header: "Target",
      render: (r: CrossServiceRelation) => (
        <div className="text-sm">
          <span className="font-medium">{getServiceName(r.target_service_id)}</span>
          <span className="text-gray-500">
            {" "}/ {r.target_entity}.{r.target_field}
          </span>
        </div>
      ),
    },
    {
      key: "created_at",
      header: "Created",
      render: (r: CrossServiceRelation) => (
        <span className="text-gray-500 text-xs">
          {new Date(r.created_at).toLocaleDateString()}
        </span>
      ),
    },
    {
      key: "actions",
      header: "",
      render: (r: CrossServiceRelation) => (
        <Button
          variant="danger"
          size="sm"
          onClick={() => handleDelete(r)}
          disabled={deleting === r.id}
        >
          {deleting === r.id ? "Deleting..." : "Delete"}
        </Button>
      ),
    },
  ];

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <p className="text-gray-500">Loading relations...</p>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold text-gray-900">Cross-Service Relations</h1>
          <p className="mt-1 text-sm text-gray-500">
            Define relationships between entities across different services.
          </p>
        </div>
        <div className="flex gap-2">
          <Button onClick={openCreateModal}>Add Relation</Button>
        </div>
      </div>

      {/* Error State */}
      {error && (
        <div className="bg-red-50 border border-red-200 rounded-md p-4">
          <p className="text-red-700">{error}</p>
        </div>
      )}

      <Card>
        <Table
          columns={columns}
          data={relations}
          keyExtractor={(r) => r.id}
          emptyMessage="No cross-service relations defined yet."
        />

        {pagination && (
          <Pagination
            pagination={pagination}
            onPageChange={handlePageChange}
            onLimitChange={handleLimitChange}
          />
        )}
      </Card>

      {/* Create Relation Modal */}
      <Modal
        isOpen={showCreateModal}
        onClose={() => setShowCreateModal(false)}
        title="Add Cross-Service Relation"
      >
        <div className="space-y-4">
          <div className="p-3 bg-gray-50 rounded-md space-y-3">
            <h4 className="text-sm font-medium text-gray-700">Source</h4>
            <Select
              label="Service"
              options={serviceOptions}
              value={formSourceServiceId}
              onChange={(e) => handleSourceServiceChange(e.target.value)}
            />
            {sourceEntitiesError && (
              <div className="flex items-center gap-2 text-sm text-red-600">
                <span>{sourceEntitiesError}</span>
                <button
                  type="button"
                  onClick={retrySourceEntities}
                  className="underline text-red-700 hover:text-red-800"
                >
                  Retry
                </button>
              </div>
            )}
            <Select
              label="Entity"
              options={sourceEntityOptions}
              value={formSourceEntity}
              onChange={(e) => handleSourceEntityChange(e.target.value)}
              disabled={!formSourceServiceId || sourceEntitiesLoading}
            />
            <Select
              label="Field"
              options={sourceFieldOptions}
              value={formSourceField}
              onChange={(e) => setFormSourceField(e.target.value)}
              disabled={!formSourceEntity}
            />
          </div>

          <div className="flex justify-center">
            <span className="text-gray-400 text-lg">↓</span>
          </div>

          <div className="p-3 bg-gray-50 rounded-md space-y-3">
            <h4 className="text-sm font-medium text-gray-700">Target</h4>
            <Select
              label="Service"
              options={serviceOptions}
              value={formTargetServiceId}
              onChange={(e) => handleTargetServiceChange(e.target.value)}
            />
            {targetEntitiesError && (
              <div className="flex items-center gap-2 text-sm text-red-600">
                <span>{targetEntitiesError}</span>
                <button
                  type="button"
                  onClick={retryTargetEntities}
                  className="underline text-red-700 hover:text-red-800"
                >
                  Retry
                </button>
              </div>
            )}
            <Select
              label="Entity"
              options={targetEntityOptions}
              value={formTargetEntity}
              onChange={(e) => handleTargetEntityChange(e.target.value)}
              disabled={!formTargetServiceId || targetEntitiesLoading}
            />
            <Select
              label="Field"
              options={targetFieldOptions}
              value={formTargetField}
              onChange={(e) => setFormTargetField(e.target.value)}
              disabled={!formTargetEntity}
            />
          </div>

          {formError && <p className="text-sm text-red-600">{formError}</p>}

          <div className="flex justify-end gap-3 pt-2">
            <Button variant="secondary" onClick={() => setShowCreateModal(false)}>
              Cancel
            </Button>
            <Button onClick={handleCreate} disabled={saving}>
              {saving ? "Creating..." : "Create Relation"}
            </Button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
