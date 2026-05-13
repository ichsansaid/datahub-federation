"use client";

import { useState, useMemo } from "react";
import { useSearchParams } from "next/navigation";
import { useServices } from "@/features/services/hooks/use-services";
import { ServiceInfo, CompatibilityMode } from "@/features/services/domain/service.entity";
import { Table } from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Modal } from "@/components/ui/modal";
import { Card } from "@/components/ui/card";
import { Pagination } from "@/components/ui/pagination";

const compatibilityOptions = [
  { value: "BACKWARD", label: "Backward" },
  { value: "FORWARD", label: "Forward" },
  { value: "FULL", label: "Full" },
  { value: "NONE", label: "None" },
];

export default function ServicesPage() {
  const searchParams = useSearchParams();

  const [limit, setLimit] = useState(Number(searchParams.get("limit")) || 20);
  const [offset, setOffset] = useState(Number(searchParams.get("offset")) || 0);

  const paginationParams = useMemo(() => ({ limit, offset }), [limit, offset]);

  const { services, pagination, loading, error, updateBaseURL, updateCompatibility, refresh } = useServices(paginationParams);

  const [editingService, setEditingService] = useState<ServiceInfo | null>(null);
  const [editBaseURL, setEditBaseURL] = useState("");
  const [editCompatMode, setEditCompatMode] = useState<CompatibilityMode>("NONE");
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);

  const openEditModal = (service: ServiceInfo) => {
    setEditingService(service);
    setEditBaseURL(service.BaseURL);
    setEditCompatMode(service.CompatMode);
    setSaveError(null);
  };

  const closeEditModal = () => {
    setEditingService(null);
    setSaveError(null);
  };

  const handleSave = async () => {
    if (!editingService) return;
    setSaving(true);
    setSaveError(null);
    try {
      if (editBaseURL !== editingService.BaseURL) {
        await updateBaseURL(editingService.Name, editBaseURL);
      }
      if (editCompatMode !== editingService.CompatMode) {
        await updateCompatibility(editingService.Name, editCompatMode);
      }
      closeEditModal();
    } catch (err: unknown) {
      setSaveError(err instanceof Error ? err.message : "Failed to save changes");
    } finally {
      setSaving(false);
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
    { key: "Name", header: "Service Name" },
    { key: "BaseURL", header: "Base URL" },
    {
      key: "CompatMode",
      header: "Compatibility",
      render: (service: ServiceInfo) => (
        <span className="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium bg-blue-100 text-blue-800">
          {service.CompatMode}
        </span>
      ),
    },
    {
      key: "Entities",
      header: "Entities",
      render: (service: ServiceInfo) => (
        <span className="text-gray-600">{(service.Entities ?? []).length} entities</span>
      ),
    },
    {
      key: "UpdatedAt",
      header: "Last Updated",
      render: (service: ServiceInfo) => (
        <span className="text-gray-500 text-xs">
          {new Date(service.UpdatedAt).toLocaleDateString()}
        </span>
      ),
    },
    {
      key: "actions",
      header: "Actions",
      render: (service: ServiceInfo) => (
        <Button variant="ghost" size="sm" onClick={() => openEditModal(service)}>
          Edit
        </Button>
      ),
    },
  ];

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <p className="text-gray-500">Loading services...</p>
      </div>
    );
  }

  if (error) {
    return (
      <div className="space-y-4">
        <div className="bg-red-50 border border-red-200 rounded-md p-4">
          <p className="text-red-700">{error}</p>
        </div>
        <Button onClick={refresh}>Retry</Button>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold text-gray-900">Services</h1>
          <p className="mt-1 text-sm text-gray-500">
            Manage registered services, base URLs, and compatibility modes.
          </p>
        </div>
        <Button onClick={refresh} variant="secondary" size="sm">
          Refresh
        </Button>
      </div>

      <Card>
        <Table
          columns={columns}
          data={services}
          keyExtractor={(s) => s.ID}
          emptyMessage="No services registered yet. Services are registered via schema sync."
        />

        {pagination && (
          <Pagination
            pagination={pagination}
            onPageChange={handlePageChange}
            onLimitChange={handleLimitChange}
          />
        )}
      </Card>

      <Modal
        isOpen={!!editingService}
        onClose={closeEditModal}
        title={`Edit Service: ${editingService?.Name ?? ""}`}
      >
        <div className="space-y-4">
          <Input
            label="Base URL"
            value={editBaseURL}
            onChange={(e) => setEditBaseURL(e.target.value)}
            placeholder="https://api.example.com"
          />
          <Select
            label="Compatibility Mode"
            options={compatibilityOptions}
            value={editCompatMode}
            onChange={(e) => setEditCompatMode(e.target.value as CompatibilityMode)}
          />
          {saveError && (
            <p className="text-sm text-red-600">{saveError}</p>
          )}
          <div className="flex justify-end gap-3 pt-2">
            <Button variant="secondary" onClick={closeEditModal}>
              Cancel
            </Button>
            <Button onClick={handleSave} disabled={saving}>
              {saving ? "Saving..." : "Save Changes"}
            </Button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
