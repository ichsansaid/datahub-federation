"use client";

import { useState } from "react";
import { useParams } from "next/navigation";
import { useViews } from "@/features/tenants/hooks/use-views";
import { TenantView, TransformMode, ResponseTemplate } from "@/features/tenants/domain/tenant.entity";
import { Table } from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Modal } from "@/components/ui/modal";
import { Card } from "@/components/ui/card";
import { TemplateEditor } from "@/features/template-builder/components/template-editor";
import Link from "next/link";

const formatOptions = [
  { value: "flatten", label: "Flatten (pass-through)" },
  { value: "template", label: "Template (custom structure)" },
];

export default function TenantDetailPage() {
  const params = useParams();
  const tenantId = params.id as string;
  const { views, loading, error, create, update, remove, refresh } = useViews(tenantId);

  const [showCreateModal, setShowCreateModal] = useState(false);
  const [editingView, setEditingView] = useState<TenantView | null>(null);
  const [showDeleteConfirm, setShowDeleteConfirm] = useState(false);
  const [deletingView, setDeletingView] = useState<TenantView | null>(null);

  // Form state
  const [formName, setFormName] = useState("");
  const [formFormat, setFormFormat] = useState<TransformMode>("flatten");
  const [formTemplate, setFormTemplate] = useState<ResponseTemplate | undefined>(undefined);
  const [formRestrictedFields, setFormRestrictedFields] = useState("");
  const [formError, setFormError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const openCreateModal = () => {
    setFormName("");
    setFormFormat("flatten");
    setFormTemplate(undefined);
    setFormRestrictedFields("");
    setFormError(null);
    setShowCreateModal(true);
  };

  const openEditModal = (view: TenantView) => {
    setEditingView(view);
    setFormName(view.name);
    setFormFormat(view.response_format);
    setFormTemplate(view.response_template);
    setFormRestrictedFields(view.restricted_fields.join(", "));
    setFormError(null);
  };

  const closeModals = () => {
    setShowCreateModal(false);
    setEditingView(null);
    setFormError(null);
  };

  const handleCreate = async () => {
    if (!formName.trim()) return;
    setSaving(true);
    setFormError(null);
    try {
      const restrictedFields = formRestrictedFields
        .split(",")
        .map((f) => f.trim())
        .filter(Boolean);
      await create({
        name: formName.trim(),
        response_format: formFormat,
        response_template: formFormat === "template" ? formTemplate : undefined,
        restricted_fields: restrictedFields,
      });
      closeModals();
    } catch (err: unknown) {
      setFormError(err instanceof Error ? err.message : "Failed to create view");
    } finally {
      setSaving(false);
    }
  };

  const handleUpdate = async () => {
    if (!editingView) return;
    setSaving(true);
    setFormError(null);
    try {
      const restrictedFields = formRestrictedFields
        .split(",")
        .map((f) => f.trim())
        .filter(Boolean);
      await update(editingView.id, {
        name: formName.trim(),
        response_format: formFormat,
        response_template: formFormat === "template" ? formTemplate : undefined,
        restricted_fields: restrictedFields,
      });
      closeModals();
    } catch (err: unknown) {
      setFormError(err instanceof Error ? err.message : "Failed to update view");
    } finally {
      setSaving(false);
    }
  };

  const confirmDelete = (view: TenantView) => {
    setDeletingView(view);
    setShowDeleteConfirm(true);
  };

  const handleDelete = async () => {
    if (!deletingView) return;
    try {
      await remove(deletingView.id);
    } catch {
      // Error handled by hook
    } finally {
      setShowDeleteConfirm(false);
      setDeletingView(null);
    }
  };

  const columns = [
    { key: "name", header: "View Name" },
    {
      key: "response_format",
      header: "Format",
      render: (view: TenantView) => (
        <span className="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium bg-purple-100 text-purple-800">
          {view.response_format}
        </span>
      ),
    },
    {
      key: "restricted_fields",
      header: "Restricted Fields",
      render: (view: TenantView) => (
        <span className="text-gray-600 text-sm">
          {(view.restricted_fields?.length ?? 0) > 0
            ? `${view.restricted_fields.length} fields`
            : "None"}
        </span>
      ),
    },
    {
      key: "is_valid",
      header: "Status",
      render: (view: TenantView) => (
        <span
          className={`inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium ${
            view.is_valid
              ? "bg-green-100 text-green-800"
              : "bg-red-100 text-red-800"
          }`}
        >
          {view.is_valid ? "Valid" : "Invalid"}
        </span>
      ),
    },
    {
      key: "actions",
      header: "Actions",
      render: (view: TenantView) => (
        <div className="flex gap-2">
          <Button variant="ghost" size="sm" onClick={() => openEditModal(view)}>
            Edit
          </Button>
          <Button variant="danger" size="sm" onClick={() => confirmDelete(view)}>
            Delete
          </Button>
        </div>
      ),
    },
  ];

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <p className="text-gray-500">Loading views...</p>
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
          <div className="flex items-center gap-2 text-sm text-gray-500 mb-1">
            <Link href="/tenants" className="hover:text-blue-600">
              Tenants
            </Link>
            <span>/</span>
            <span>{tenantId}</span>
          </div>
          <h1 className="text-2xl font-bold text-gray-900">Views</h1>
          <p className="mt-1 text-sm text-gray-500">
            Manage views for this tenant — response format, templates, and field restrictions.
          </p>
        </div>
        <div className="flex gap-2">
          <Button onClick={refresh} variant="secondary" size="sm">
            Refresh
          </Button>
          <Button onClick={openCreateModal}>Create View</Button>
        </div>
      </div>

      <Card>
        <Table
          columns={columns}
          data={views}
          keyExtractor={(v) => v.id}
          emptyMessage="No views configured for this tenant."
        />
      </Card>

      {/* Create View Modal */}
      <Modal
        isOpen={showCreateModal}
        onClose={closeModals}
        title="Create New View"
      >
        <ViewForm
          name={formName}
          format={formFormat}
          template={formTemplate}
          restrictedFields={formRestrictedFields}
          error={formError}
          saving={saving}
          onNameChange={setFormName}
          onFormatChange={setFormFormat}
          onTemplateChange={setFormTemplate}
          onRestrictedFieldsChange={setFormRestrictedFields}
          onSubmit={handleCreate}
          onCancel={closeModals}
          submitLabel="Create"
        />
      </Modal>

      {/* Edit View Modal */}
      <Modal
        isOpen={!!editingView}
        onClose={closeModals}
        title={`Edit View: ${editingView?.name ?? ""}`}
      >
        <ViewForm
          name={formName}
          format={formFormat}
          template={formTemplate}
          restrictedFields={formRestrictedFields}
          error={formError}
          saving={saving}
          onNameChange={setFormName}
          onFormatChange={setFormFormat}
          onTemplateChange={setFormTemplate}
          onRestrictedFieldsChange={setFormRestrictedFields}
          onSubmit={handleUpdate}
          onCancel={closeModals}
          submitLabel="Save Changes"
        />
      </Modal>

      {/* Delete Confirmation */}
      <Modal
        isOpen={showDeleteConfirm}
        onClose={() => setShowDeleteConfirm(false)}
        title="Delete View"
      >
        <div className="space-y-4">
          <p className="text-sm text-gray-600">
            Are you sure you want to delete view{" "}
            <strong>{deletingView?.name}</strong>? This action cannot be undone.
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

interface ViewFormProps {
  name: string;
  format: TransformMode;
  template: ResponseTemplate | undefined;
  restrictedFields: string;
  error: string | null;
  saving: boolean;
  onNameChange: (name: string) => void;
  onFormatChange: (format: TransformMode) => void;
  onTemplateChange: (template: ResponseTemplate | undefined) => void;
  onRestrictedFieldsChange: (fields: string) => void;
  onSubmit: () => void;
  onCancel: () => void;
  submitLabel: string;
}

function ViewForm({
  name,
  format,
  template,
  restrictedFields,
  error,
  saving,
  onNameChange,
  onFormatChange,
  onTemplateChange,
  onRestrictedFieldsChange,
  onSubmit,
  onCancel,
  submitLabel,
}: ViewFormProps) {
  const [templateMode, setTemplateMode] = useState<"visual" | "json">("visual");
  const [jsonInput, setJsonInput] = useState(
    template ? JSON.stringify(template, null, 2) : ""
  );

  const handleJsonChange = (value: string) => {
    setJsonInput(value);
    try {
      const parsed = JSON.parse(value) as ResponseTemplate;
      onTemplateChange(parsed);
    } catch {
      // Invalid JSON, don't update
    }
  };

  return (
    <div className="space-y-4">
      <Input
        label="View Name"
        value={name}
        onChange={(e) => onNameChange(e.target.value)}
        placeholder="e.g., merchant-summary"
      />
      <Select
        label="Response Format"
        options={formatOptions}
        value={format}
        onChange={(e) => onFormatChange(e.target.value as TransformMode)}
      />

      {format === "template" && (
        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <label className="block text-sm font-medium text-gray-700">
              Response Template
            </label>
            <div className="flex gap-1">
              <button
                type="button"
                className={`px-2 py-1 text-xs rounded ${
                  templateMode === "visual"
                    ? "bg-blue-100 text-blue-700"
                    : "text-gray-500 hover:bg-gray-100"
                }`}
                onClick={() => setTemplateMode("visual")}
              >
                Visual
              </button>
              <button
                type="button"
                className={`px-2 py-1 text-xs rounded ${
                  templateMode === "json"
                    ? "bg-blue-100 text-blue-700"
                    : "text-gray-500 hover:bg-gray-100"
                }`}
                onClick={() => setTemplateMode("json")}
              >
                JSON
              </button>
            </div>
          </div>

          {templateMode === "visual" ? (
            <TemplateEditor
              template={template}
              onChange={onTemplateChange}
            />
          ) : (
            <textarea
              className="w-full h-48 px-3 py-2 text-sm font-mono border border-gray-300 rounded-md focus:outline-none focus:ring-2 focus:ring-blue-500"
              value={jsonInput}
              onChange={(e) => handleJsonChange(e.target.value)}
              placeholder='{"root": {"entity": "...", "joinOn": [], "children": []}}'
            />
          )}
        </div>
      )}

      <div className="space-y-1">
        <Input
          label="Restricted Fields"
          value={restrictedFields}
          onChange={(e) => onRestrictedFieldsChange(e.target.value)}
          placeholder="field1, field2, entity.field3"
        />
        <p className="text-xs text-gray-500">Comma-separated list of fields to mask from responses.</p>
      </div>

      {error && <p className="text-sm text-red-600">{error}</p>}

      <div className="flex justify-end gap-3 pt-2">
        <Button variant="secondary" onClick={onCancel}>
          Cancel
        </Button>
        <Button onClick={onSubmit} disabled={saving || !name.trim()}>
          {saving ? "Saving..." : submitLabel}
        </Button>
      </div>
    </div>
  );
}
