import { AuditRepository } from "../domain/audit.repository";
import { AuditFilter } from "../domain/audit.entity";
import { PaginatedResponse } from "@shared/lib/types";
import { AuditLog } from "../domain/audit.entity";

export async function listAuditLogs(
  repository: AuditRepository,
  filter: AuditFilter,
  params?: { limit?: number; offset?: number }
): Promise<PaginatedResponse<AuditLog>> {
  return repository.listAuditLogs(filter, params);
}
