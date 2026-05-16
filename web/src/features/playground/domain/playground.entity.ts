export type PlaygroundMode = "federation" | "direct";

export interface PlaygroundRequest {
  // Federation mode
  tenant_id?: string;
  view_name?: string;
  // Direct mode
  service_name?: string;
  // Common
  query: string;
  entities?: string[];
}

export interface PlaygroundResult {
  body: unknown;
  status_code: number;
  response_time_ms: number;
  error?: string;
}

export interface QueryHistoryEntry {
  id: string;
  query: string;
  mode: PlaygroundMode;
  target: string; // "tenant/view" or "service_name"
  timestamp: string;
  status_code: number;
}
