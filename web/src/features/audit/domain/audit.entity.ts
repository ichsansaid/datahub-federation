export interface AuditLog {
  id: string;
  tenant_id: string;
  view_name: string;
  entities: string[];
  status: number;
  duration_ms: number;
  request_path: string;
  created_at: string;
}

export interface AuditFilter {
  tenant?: string;
  view?: string;
  start_date?: string;
  end_date?: string;
  status?: string;
}
