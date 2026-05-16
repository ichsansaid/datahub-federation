"use client";

import { useMemo } from "react";
import { usePlayground } from "@/features/playground/hooks/use-playground";
import { useTenants } from "@/features/tenants/hooks/use-tenants";
import { useViews } from "@/features/tenants/hooks/use-views";
import { useServices } from "@/features/services/hooks/use-services";
import { PlaygroundMode } from "@/features/playground/domain/playground.entity";
import { Card } from "@/components/ui/card";
import { Select } from "@/components/ui/select";
import { Button } from "@/components/ui/button";
import { CodeEditor } from "@/components/ui/code-editor";

const FEDERATION_QUERY_TEMPLATE = `{
  customers {
    id
    name
    orders {
      id
      total
    }
  }
}`;

const DIRECT_QUERY_TEMPLATE = `{
  merchants {
    merchant_id
    name
    email
  }
}`;

export default function PlaygroundPage() {
  const {
    mode,
    query,
    result,
    loading,
    error,
    history,
    tenantId,
    viewName,
    serviceName,
    entities,
    setMode,
    setQuery,
    setTenantId,
    setViewName,
    setServiceName,
    setEntities,
    executeQuery,
    clearResult,
    clearQueryHistory,
    loadFromHistory,
  } = usePlayground("federation");

  // Fetch tenants for federation mode
  const { tenants } = useTenants({ limit: 100, offset: 0 });

  // Fetch views filtered by selected tenant
  const { views: tenantViews, loading: viewsLoading } = useViews(tenantId);

  // Fetch services for direct mode
  const { services } = useServices({ limit: 100, offset: 0 });

  // Tenant dropdown options
  const tenantOptions = useMemo(
    () => [
      { value: "", label: "Select a tenant..." },
      ...tenants.map((t) => ({ value: t.id, label: t.name })),
    ],
    [tenants]
  );

  // View dropdown options (filtered by selected tenant)
  const viewOptions = useMemo(
    () => [
      { value: "", label: tenantId ? (viewsLoading ? "Loading views..." : "Select a view...") : "Select a tenant first" },
      ...tenantViews.map((v) => ({ value: v.name, label: v.name })),
    ],
    [tenantViews, tenantId, viewsLoading]
  );

  // Service dropdown options
  const serviceOptions = useMemo(
    () => [
      { value: "", label: "Select a service..." },
      ...services.map((s) => ({ value: s.Name, label: s.Name })),
    ],
    [services]
  );

  // Handle mode tab switch
  const handleModeChange = (newMode: PlaygroundMode) => {
    setMode(newMode);
    // Set default placeholder query based on mode
    if (!query || query === FEDERATION_QUERY_TEMPLATE || query === DIRECT_QUERY_TEMPLATE) {
      setQuery(newMode === "federation" ? FEDERATION_QUERY_TEMPLATE : DIRECT_QUERY_TEMPLATE);
    }
  };

  // Handle tenant change - reset view selection
  const handleTenantChange = (newTenantId: string) => {
    setTenantId(newTenantId);
    setViewName("");
    setEntities([]);
  };

  // Determine if execute button should be disabled
  const canExecute = useMemo(() => {
    if (loading) return false;
    if (!query.trim()) return false;
    if (mode === "federation") {
      return !!(tenantId && viewName);
    }
    return !!serviceName;
  }, [loading, query, mode, tenantId, viewName, serviceName]);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-gray-900">API Playground</h1>
        <p className="mt-1 text-sm text-gray-500">
          Test queries against the Federation Engine or directly against service endpoints.
        </p>
      </div>

      {/* Mode Tabs */}
      <div className="border-b border-gray-200">
        <nav className="-mb-px flex space-x-8" aria-label="Playground mode tabs">
          <button
            type="button"
            onClick={() => handleModeChange("federation")}
            className={`whitespace-nowrap py-3 px-1 border-b-2 font-medium text-sm transition-colors ${
              mode === "federation"
                ? "border-blue-500 text-blue-600"
                : "border-transparent text-gray-500 hover:text-gray-700 hover:border-gray-300"
            }`}
            aria-selected={mode === "federation"}
            role="tab"
          >
            Federation Query
          </button>
          <button
            type="button"
            onClick={() => handleModeChange("direct")}
            className={`whitespace-nowrap py-3 px-1 border-b-2 font-medium text-sm transition-colors ${
              mode === "direct"
                ? "border-blue-500 text-blue-600"
                : "border-transparent text-gray-500 hover:text-gray-700 hover:border-gray-300"
            }`}
            aria-selected={mode === "direct"}
            role="tab"
          >
            Direct Service
          </button>
        </nav>
      </div>

      {/* Target Selection */}
      <Card>
        <div className="space-y-4">
          {mode === "federation" ? (
            <div className="flex flex-wrap items-end gap-4">
              <div className="w-64">
                <Select
                  label="Tenant"
                  options={tenantOptions}
                  value={tenantId}
                  onChange={(e) => handleTenantChange(e.target.value)}
                />
              </div>
              <div className="w-64">
                <Select
                  label="View"
                  options={viewOptions}
                  value={viewName}
                  onChange={(e) => setViewName(e.target.value)}
                  disabled={!tenantId || viewsLoading}
                />
              </div>
            </div>
          ) : (
            <div className="flex flex-wrap items-end gap-4">
              <div className="w-64">
                <Select
                  label="Service"
                  options={serviceOptions}
                  value={serviceName}
                  onChange={(e) => setServiceName(e.target.value)}
                />
              </div>
            </div>
          )}
        </div>
      </Card>

      {/* Query Editor */}
      <Card>
        <div className="space-y-4">
          <div className="flex items-center justify-between">
            <label className="block text-sm font-medium text-gray-700">
              Query
            </label>
            <div className="flex gap-2">
              <Button variant="ghost" size="sm" onClick={clearResult}>
                Clear
              </Button>
              <Button
                size="sm"
                onClick={executeQuery}
                disabled={!canExecute}
              >
                {loading ? "Executing..." : "Execute"}
              </Button>
            </div>
          </div>
          <CodeEditor
            value={query}
            onChange={setQuery}
            language="graphql"
            height="200px"
            placeholder={mode === "federation" ? FEDERATION_QUERY_TEMPLATE : DIRECT_QUERY_TEMPLATE}
          />
        </div>
      </Card>

      {/* Result Panel */}
      {(result || error) && (
        <Card>
          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-medium text-gray-700">Result</h3>
              {result && (
                <div className="flex items-center gap-4 text-xs text-gray-500">
                  <span
                    className={`inline-flex items-center px-2 py-0.5 rounded-full font-medium ${
                      result.status_code >= 200 && result.status_code < 300
                        ? "bg-green-100 text-green-800"
                        : result.status_code >= 400
                        ? "bg-red-100 text-red-800"
                        : "bg-yellow-100 text-yellow-800"
                    }`}
                  >
                    {result.status_code}
                  </span>
                  <span>{result.response_time_ms}ms</span>
                  <span>
                    {new TextEncoder().encode(JSON.stringify(result.body)).length} bytes
                  </span>
                </div>
              )}
            </div>

            {error && (
              <div className="bg-red-50 border border-red-200 rounded-md p-3">
                <p className="text-sm text-red-700">{error}</p>
              </div>
            )}

            {result && result.error && (
              <div className="bg-red-50 border border-red-200 rounded-md p-3">
                <p className="text-sm text-red-700">{result.error}</p>
              </div>
            )}

            {result && result.body !== undefined && result.body !== null && (
              <pre className="bg-gray-900 text-green-400 p-4 rounded-md overflow-auto max-h-96 text-xs font-mono">
                <code>{JSON.stringify(result.body, null, 2)}</code>
              </pre>
            )}
          </div>
        </Card>
      )}

      {/* Query History */}
      {history.length > 0 && (
        <Card title="Query History">
          <div className="space-y-2">
            <div className="flex items-center justify-between mb-3">
              <h3 className="text-sm font-medium text-gray-700">Query History</h3>
              <Button variant="ghost" size="sm" onClick={clearQueryHistory}>
                Clear History
              </Button>
            </div>
            {history.map((entry) => (
              <button
                key={entry.id}
                type="button"
                onClick={() => loadFromHistory(entry)}
                className="w-full text-left p-3 rounded-md border border-gray-200 hover:bg-gray-50 transition-colors"
              >
                <div className="flex items-center justify-between">
                  <span className="text-xs font-medium text-gray-500 uppercase">
                    {entry.mode === "federation" ? "Federation" : "Direct"}
                  </span>
                  <span
                    className={`inline-flex items-center px-2 py-0.5 rounded-full text-xs font-medium ${
                      entry.status_code >= 200 && entry.status_code < 300
                        ? "bg-green-100 text-green-800"
                        : "bg-red-100 text-red-800"
                    }`}
                  >
                    {entry.status_code}
                  </span>
                </div>
                <p className="mt-1 text-sm text-gray-900 font-mono truncate">
                  {entry.query.length > 80 ? entry.query.slice(0, 80) + "..." : entry.query}
                </p>
                <div className="mt-1 flex items-center gap-2 text-xs text-gray-500">
                  <span>{entry.target}</span>
                  <span>·</span>
                  <span>{new Date(entry.timestamp).toLocaleString()}</span>
                </div>
              </button>
            ))}
          </div>
        </Card>
      )}
    </div>
  );
}
