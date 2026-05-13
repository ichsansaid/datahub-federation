export type Permission =
  | "manage_tenants"
  | "manage_views"
  | "manage_services"
  | "manage_relations"
  | "view_audit"
  | "manage_schemas"
  | "manage_users";

export interface User {
  id: string;
  username: string;
  display_name: string;
  roles: string[];
  permissions: Permission[];
}
