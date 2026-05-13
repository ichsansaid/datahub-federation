import { Tenant, TenantView } from "../domain/tenant.entity";

/**
 * Maps API response JSON to Tenant domain entity.
 * The backend returns snake_case JSON fields (id, name, is_active, created_at, updated_at).
 */
export function mapTenant(raw: Record<string, unknown>): Tenant {
  return {
    id: raw.id as string,
    name: raw.name as string,
    is_active: raw.is_active as boolean,
    created_at: raw.created_at as string,
    updated_at: raw.updated_at as string,
  };
}

/**
 * Maps API response JSON to TenantView domain entity.
 * The backend returns snake_case JSON fields.
 */
export function mapTenantView(raw: Record<string, unknown>): TenantView {
  return {
    id: raw.id as string,
    tenant_id: raw.tenant_id as string,
    name: raw.name as string,
    response_format: raw.response_format as TenantView["response_format"],
    response_template: raw.response_template as TenantView["response_template"],
    restricted_fields: (raw.restricted_fields ?? []) as string[],
    is_valid: raw.is_valid as boolean,
    created_at: raw.created_at as string,
    updated_at: raw.updated_at as string,
  };
}
