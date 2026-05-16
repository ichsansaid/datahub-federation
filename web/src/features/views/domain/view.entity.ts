export interface ViewListItem {
  id: string;
  tenant_id: string;
  tenant_name: string;
  view_name: string;
  response_format: string;
  restricted_fields_count: number;
  is_valid: boolean;
  created_at: string;
}

export interface ViewListFilter {
  tenant?: string;
  status?: "valid" | "invalid";
  search?: string;
}
