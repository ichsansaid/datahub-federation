import { PaginatedResponse } from "@shared/lib/types";
import { AuditLog, AuditFilter } from "./audit.entity";

export interface AuditRepository {
  listAuditLogs(
    filter: AuditFilter,
    params?: { limit?: number; offset?: number }
  ): Promise<PaginatedResponse<AuditLog>>;
}
