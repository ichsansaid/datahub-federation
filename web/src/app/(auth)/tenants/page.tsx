"use client";

import { useState, useMemo } from "react";
import { useSearchParams } from "next/navigation";
import { useTenants } from "@/features/tenants/hooks/use-tenants";
import { Tenant } from "@/features/tenants/domain/tenant.entity";
import { Table } from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Modal } from "@/components/ui/modal";
import { Card } from "@/components/ui/card";
import { Pagination } from "@/components/ui/pagination";
import Link from "next/link";

export default function TenantsPage() {
  const searchParams = useSearchParams();

  const [limit, setLimit] = useState(Number(searchParams.get("limit")) || 20);
  const [offset, setOffset] = useState(Number(searchParams.get("offset")) || 0);

  const paginationParams = useMemo(() => ({ limit, offset }), [limit, offset]);

  const { tenants, pagination, loading, error, create, remove, refresh } = useTenants(paginationParams);

  const [showCreateModal, setShowCreateModal] = useState(false);
  const [newTenantName, setNewTenantName] = useState("");
  const [newTenantApiKey, setNewTenantApiKey] = useState("");
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);

  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [showDeleteConfirm, setShowDeleteConfirm] = useState(false);
  const [deletingTenant, setDeletingTenant] = useState<Tenant | null>(null);

  const handleCreate = async () => {
    if (!newTenantName.trim() || !newTenantApiKey.trim()) return;
    setCreating(true);
    setCreateError(null);
    try {
      await create(newTenantName.trim(), newTenantApiKey.trim());
      setNewTenantName("");
      setNewTenantApiKey("");
      setShowCreateModal(false);
    } catch (err: unknown) {
      setCreateError(err instanceof Error ? err.message : "Failed to create tenant");
    } finally {
      setCreating(false);
    }
  };

  const confirmDelete = (tenant: Tenant) => {
    setDeletingTenant(tenant);
    setShowDeleteConfirm(true);
  };

  const handleDelete = async () => {
    if (!deletingTenant) return;
    setDeletingId(deletingTenant.id);
    try {
      await remove(deletingTenant.id);
    } catch {
      // Error handled by hook
    } finally {
      setDeletingId(null);
      setShowDeleteConfirm(false);
      setDeletingTenant(null);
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
    { key: "name", header: "Tenant Name" },
    {
      key: "is_active",
      header: "Status",
      render: (tenant: Tenant) => (
        <span
          className={`inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium ${
            tenant.is_active
              ? "bg-green-100 text-green-800"
              : "bg-gray-100 text-gray-800"
          }`}
        >
          {tenant.is_active ? "Active" : "Inactive"}
        </span>
      ),
    },
    {
      key: "created_at",
      header: "Created",
      render: (tenant: Tenant) => (
        <span className="text-gray-500 text-xs">
          {new Date(tenant.created_at).toLocaleDateString()}
        </span>
      ),
    },
    {
      key: "actions",
      header: "Actions",
      render: (tenant: Tenant) => (
        <div className="flex gap-2">
          <Link href={`/tenants/${tenant.id}`}>
            <Button variant="ghost" size="sm">
              Manage Views
            </Button>
          </Link>
          <Button
            variant="danger"
            size="sm"
            onClick={() => confirmDelete(tenant)}
            disabled={deletingId === tenant.id}
          >
            {deletingId === tenant.id ? "Deleting..." : "Delete"}
          </Button>
        </div>
      ),
    },
  ];

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <p className="text-gray-500">Loading tenants...</p>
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
          <h1 className="text-2xl font-bold text-gray-900">Tenants</h1>
          <p className="mt-1 text-sm text-gray-500">
            Manage tenants and their API access configurations.
          </p>
        </div>
        <div className="flex gap-2">
          <Button onClick={refresh} variant="secondary" size="sm">
            Refresh
          </Button>
          <Button onClick={() => setShowCreateModal(true)}>
            Create Tenant
          </Button>
        </div>
      </div>

      <Card>
        <Table
          columns={columns}
          data={tenants}
          keyExtractor={(t) => t.id}
          emptyMessage="No tenants created yet."
        />

        {pagination && (
          <Pagination
            pagination={pagination}
            onPageChange={handlePageChange}
            onLimitChange={handleLimitChange}
          />
        )}
      </Card>

      {/* Create Tenant Modal */}
      <Modal
        isOpen={showCreateModal}
        onClose={() => setShowCreateModal(false)}
        title="Create New Tenant"
      >
        <div className="space-y-4">
          <Input
            label="Tenant Name"
            value={newTenantName}
            onChange={(e) => setNewTenantName(e.target.value)}
            placeholder="e.g., partner-app"
          />
          <Input
            label="API Key"
            value={newTenantApiKey}
            onChange={(e) => setNewTenantApiKey(e.target.value)}
            placeholder="e.g., sk-abc123..."
          />
          {createError && (
            <p className="text-sm text-red-600">{createError}</p>
          )}
          <div className="flex justify-end gap-3 pt-2">
            <Button variant="secondary" onClick={() => setShowCreateModal(false)}>
              Cancel
            </Button>
            <Button onClick={handleCreate} disabled={creating || !newTenantName.trim() || !newTenantApiKey.trim()}>
              {creating ? "Creating..." : "Create"}
            </Button>
          </div>
        </div>
      </Modal>

      {/* Delete Confirmation Modal */}
      <Modal
        isOpen={showDeleteConfirm}
        onClose={() => setShowDeleteConfirm(false)}
        title="Delete Tenant"
      >
        <div className="space-y-4">
          <p className="text-sm text-gray-600">
            Are you sure you want to delete tenant{" "}
            <strong>{deletingTenant?.name}</strong>? This action will soft-delete
            the tenant and retain audit logs.
          </p>
          <div className="flex justify-end gap-3 pt-2">
            <Button variant="secondary" onClick={() => setShowDeleteConfirm(false)}>
              Cancel
            </Button>
            <Button variant="danger" onClick={handleDelete}>
              Delete
            </Button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
