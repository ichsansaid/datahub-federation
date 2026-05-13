import { TenantView, TransformMode, ResponseTemplate } from "./tenant.entity";

export interface CreateViewRequest {
  tenantId: string;
  name: string;
  response_format: TransformMode;
  response_template?: ResponseTemplate;
  restricted_fields: string[];
}

export interface UpdateViewRequest {
  name?: string;
  response_format?: TransformMode;
  response_template?: ResponseTemplate;
  restricted_fields?: string[];
}

export type { TenantView };
