"use client";

import { useState, useEffect, useMemo } from "react";
import { useSearchParams } from "next/navigation";
import { useServices } from "@/features/services/hooks/use-services";
import { useSchemas } from "@/features/schemas/hooks/use-schemas";
import { useToast } from "@shared/components/toast";
import { Select } from "@/components/ui/select";
import { Card } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Pagination } from "@/components/ui/pagination";

export default function SchemasPage() {
  const searchParams = useSearchParams();
  const { services } = useServices();
  const { addToast } = useToast();

  const [selectedService, setSelectedService] = useState(
    searchParams.get("service") || ""
  );
  const [limit, setLimit] = useState(
    Number(searchParams.get("limit")) || 20
  );
  const [offset, setOffset] = useState(
    Number(searchParams.get("offset")) || 0
  );

  const paginationParams = useMemo(
    () => ({ limit, offset }),
    [limit, offset]
  );

  const { versions, pagination, loading, error } = useSchemas(
    selectedService,
    paginationParams
  );

  useEffect(() => {
    if (error) {
      addToast(error, "error");
    }
  }, [error, addToast]);

  const serviceOptions = [
    { value: "", label: "Select a service..." },
    ...services.map((s) => ({ value: s.Name, label: s.Name })),
  ];

  const handleServiceChange = (e: React.ChangeEvent<HTMLSelectElement>) => {
    setSelectedService(e.target.value);
    setOffset(0);
  };

  const handlePageChange = (newOffset: number) => {
    setOffset(newOffset);
  };

  const handleLimitChange = (newLimit: number) => {
    setLimit(newLimit);
    setOffset(0);
  };

  const formatDate = (dateStr: string) => {
    return new Date(dateStr).toLocaleString();
  };

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold text-gray-900">Schema Versions</h1>
          <p className="mt-1 text-sm text-gray-500">
            View schema version history, changes, and compatibility status per
            service.
          </p>
        </div>
      </div>

      <Card>
        <div className="flex items-end gap-4">
          <div className="flex-1 max-w-xs">
            <Select
              label="Service"
              options={serviceOptions}
              value={selectedService}
              onChange={handleServiceChange}
            />
          </div>
        </div>
      </Card>

      {!selectedService && (
        <Card>
          <div className="text-center py-12">
            <p className="text-gray-500">
              Select a service to view its schema version history.
            </p>
          </div>
        </Card>
      )}

      {selectedService && loading && (
        <Card>
          <div className="text-center py-12">
            <p className="text-gray-500">Loading schema versions...</p>
          </div>
        </Card>
      )}

      {selectedService && !loading && versions.length === 0 && !error && (
        <Card>
          <div className="text-center py-12">
            <p className="text-gray-500">
              No schema versions found for &quot;{selectedService}&quot;.
            </p>
            <p className="text-sm text-gray-400 mt-2">
              Schema versions are created when a service syncs its schema with
              the governance API.
            </p>
          </div>
        </Card>
      )}

      {selectedService && !loading && versions.length > 0 && (
        <Card>
          <div className="space-y-4">
            {versions.map((version) => (
              <div
                key={version.id}
                className="border border-gray-200 rounded-lg p-4"
              >
                <div className="flex items-center justify-between mb-2">
                  <div className="flex items-center gap-3">
                    <span className="text-lg font-semibold text-gray-900">
                      v{version.version}
                    </span>
                    <Badge variant="info">
                      {version.compatibility_mode}
                    </Badge>
                  </div>
                  <span className="text-sm text-gray-500">
                    {formatDate(version.created_at)}
                  </span>
                </div>

                {version.changes && version.changes.length > 0 && (
                  <div className="mt-3">
                    <p className="text-sm font-medium text-gray-700 mb-1">
                      Changes:
                    </p>
                    <ul className="space-y-1">
                      {version.changes.map((change, idx) => (
                        <li
                          key={idx}
                          className="text-sm text-gray-600 flex items-center gap-2"
                        >
                          <Badge
                            variant={
                              change.type === "added"
                                ? "success"
                                : change.type === "removed"
                                ? "error"
                                : "warning"
                            }
                          >
                            {change.type}
                          </Badge>
                          <span>
                            {change.entity}.{change.field}
                          </span>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}

                {(!version.changes || version.changes.length === 0) && (
                  <p className="text-sm text-gray-400 mt-2">
                    No changes recorded for this version.
                  </p>
                )}
              </div>
            ))}
          </div>

          {pagination && (
            <Pagination
              pagination={pagination}
              onPageChange={handlePageChange}
              onLimitChange={handleLimitChange}
            />
          )}
        </Card>
      )}
    </div>
  );
}
