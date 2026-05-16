"use client";

import { useState, useMemo, useEffect } from "react";
import { useSearchParams, useRouter } from "next/navigation";
import { useViewsList } from "@/features/views/hooks/use-views-list";
import { useTenants } from "@/features/tenants/hooks/use-tenants";
import { ViewListItem, ViewListFilter } from "@/features/views/domain/view.entity";
import { useToast } from "@shared/components/toast";
import { Button } from "@/components/ui/button";
import { Select } from "@/components/ui/select";
import { Input } from "@/components/ui/input";
import { Card } from "@/components/ui/card";
import { Pagination } from "@/components/ui/pagination";
import { formatDate } from "@shared/utils/format";

export default function ViewsListPage() {
  const searchParams = useSearchParams();
  const router = useRouter();
  const { addToast } = useToast();

  // Pagination state synced with URL query params
  const [limit, setLimit] = useState(Number(searchParams.get("limit")) || 20);
  const [offset, setOffset] = useState(Number(searchParams.get("offset")) || 0);

  // Filter state
  const [tenantFilter, setTenantFilter] = useState(searchParams.get("tenant") || "");
  const [statusFilter, setStatusFilter] = useState<"" | "valid" | "invalid">(
    (searchParams.get("status") as "" | "valid" | "invalid") || ""
  );
  const [searchInput, setSearchInput] = useState(searchParams.get("search") || "");

  // Build filter object for the hook
  const filter: ViewListFilter = useMemo(() => {
    const f: ViewListFilter = {};
    if (tenantFilter) f.tenant = tenantFilter;
    if (statusFilter) f.status = statusFilter;
    if (searchInput) f.search = searchInput;
    return f;
  }, [tenantFilter, statusFilter, searchInput]);

  const paginationParams = useMemo(() => ({ limit, offset }), [limit, offset]);

  // Fetch views
  const { views, pagination, loading, error, retry } = useViewsList(filter, paginationParams);

  // Fetch tenants for the filter dropdown (get all tenants with a large limit)
  const { tenants } = useTenants({ limit: 100, offset: 0 });

  // Show error toast when error occurs
  useEffect(() => {
    if (error) {
      addToast(error, "error");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [error]);

  // Tenant filter options
  const tenantOptions = useMemo(
    () => [
      { value: "", label: "All Tenants" },
      ...tenants.map((t) => ({ value: t.name, label: t.name })),
    ],
    [tenants]
  );

  // Status filter options
  const statusOptions = [
    { value: "", label: "All Status" },
    { value: "valid", label: "Valid" },
    { value: "invalid", label: "Invalid" },
  ];

  // Handle filter changes - reset pagination to first page
  const handleTenantFilterChange = (value: string) => {
    setTenantFilter(value);
    setOffset(0);
  };

  const handleStatusFilterChange = (value: string) => {
    setStatusFilter(value as "" | "valid" | "invalid");
    setOffset(0);
  };

  const handleSearchChange = (value: string) => {
    setSearchInput(value);
    setOffset(0);
  };

  const handlePageChange = (newOffset: number) => {
    setOffset(newOffset);
  };

  const handleLimitChange = (newLimit: number) => {
    setLimit(newLimit);
    setOffset(0);
  };

  // Row click navigation - navigate to tenant detail page
  const handleRowClick = (view: ViewListItem) => {
    router.push(`/tenants/${view.tenant_id}`);
  };

  const columns = [
    {
      key: "tenant_name",
      header: "Tenant Name",
      render: (view: ViewListItem) => (
        <span className="font-medium text-gray-900">{view.tenant_name}</span>
      ),
    },
    {
      key: "view_name",
      header: "View Name",
      render: (view: ViewListItem) => (
        <span className="text-sm text-gray-900">{view.view_name}</span>
      ),
    },
    {
      key: "response_format",
      header: "Response Format",
      render: (view: ViewListItem) => (
        <span className="text-sm text-gray-600 capitalize">{view.response_format}</span>
      ),
    },
    {
      key: "restricted_fields_count",
      header: "Restricted Fields",
      render: (view: ViewListItem) => (
        <span className="text-sm text-gray-600">{view.restricted_fields_count}</span>
      ),
    },
    {
      key: "status",
      header: "Status",
      render: (view: ViewListItem) => (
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
      key: "created_at",
      header: "Created At",
      render: (view: ViewListItem) => (
        <span className="text-gray-500 text-xs">{formatDate(view.created_at)}</span>
      ),
    },
  ];

  // Loading skeleton
  if (loading && views.length === 0) {
    return (
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-gray-900">Views</h1>
          <p className="mt-1 text-sm text-gray-500">
            All views across tenants with filtering and search.
          </p>
        </div>
        <Card>
          <div className="animate-pulse space-y-4">
            <div className="h-10 bg-gray-200 rounded w-full" />
            <div className="h-8 bg-gray-100 rounded w-full" />
            <div className="h-8 bg-gray-100 rounded w-full" />
            <div className="h-8 bg-gray-100 rounded w-full" />
            <div className="h-8 bg-gray-100 rounded w-full" />
            <div className="h-8 bg-gray-100 rounded w-full" />
          </div>
        </Card>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold text-gray-900">Views</h1>
          <p className="mt-1 text-sm text-gray-500">
            All views across tenants with filtering and search.
          </p>
        </div>
      </div>

      {/* Filter Bar */}
      <div className="flex flex-wrap items-end gap-4">
        <div className="w-48">
          <Select
            label="Tenant"
            options={tenantOptions}
            value={tenantFilter}
            onChange={(e) => handleTenantFilterChange(e.target.value)}
          />
        </div>
        <div className="w-40">
          <Select
            label="Status"
            options={statusOptions}
            value={statusFilter}
            onChange={(e) => handleStatusFilterChange(e.target.value)}
          />
        </div>
        <div className="w-64">
          <Input
            label="Search View Name"
            placeholder="Search by view name..."
            value={searchInput}
            onChange={(e) => handleSearchChange(e.target.value)}
          />
        </div>
      </div>

      {/* Error state with retry */}
      {error && views.length === 0 && (
        <div className="bg-red-50 border border-red-200 rounded-md p-4 flex items-center justify-between">
          <p className="text-red-700">{error}</p>
          <Button variant="secondary" size="sm" onClick={retry}>
            Retry
          </Button>
        </div>
      )}

      <Card>
        <div className="overflow-x-auto">
          <table className="min-w-full divide-y divide-gray-200">
            <thead className="bg-gray-50">
              <tr>
                {columns.map((col) => (
                  <th
                    key={col.key}
                    className="px-6 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider"
                  >
                    {col.header}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="bg-white divide-y divide-gray-200">
              {views.length === 0 ? (
                <tr>
                  <td
                    colSpan={columns.length}
                    className="px-6 py-8 text-center text-gray-500"
                  >
                    No views found.
                  </td>
                </tr>
              ) : (
                views.map((view) => (
                  <tr
                    key={view.id}
                    onClick={() => handleRowClick(view)}
                    className="cursor-pointer hover:bg-gray-50 transition-colors"
                  >
                    {columns.map((col) => (
                      <td
                        key={col.key}
                        className="px-6 py-4 whitespace-nowrap text-sm text-gray-900"
                      >
                        {col.render(view)}
                      </td>
                    ))}
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>

        {pagination && (
          <Pagination
            pagination={pagination}
            onPageChange={handlePageChange}
            onLimitChange={handleLimitChange}
            pageSizeOptions={[10, 20, 50]}
          />
        )}
      </Card>
    </div>
  );
}
