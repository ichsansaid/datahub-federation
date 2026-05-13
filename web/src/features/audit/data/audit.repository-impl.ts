import { httpClient } from "@shared/lib/http-client";
import { AuditRepository } from "../domain/audit.repository";
import { AuditLog, AuditFilter } from "../domain/audit.entity";
import { PaginatedResponse, PaginationMeta } from "@shared/lib/types";

export class AuditRepositoryImpl implements AuditRepository {
  async listAuditLogs(
    filter: AuditFilter,
    params?: { limit?: number; offset?: number }
  ): Promise<PaginatedResponse<AuditLog>> {
    const queryParams = new URLSearchParams();

    if (filter.tenant) queryParams.set("tenant", filter.tenant);
    if (filter.view) queryParams.set("view", filter.view);
    if (filter.start_date) queryParams.set("start_date", filter.start_date);
    if (filter.end_date) queryParams.set("end_date", filter.end_date);
    if (filter.status) queryParams.set("status", filter.status);

    if (params?.limit !== undefined) queryParams.set("limit", String(params.limit));
    if (params?.offset !== undefined) queryParams.set("offset", String(params.offset));

    const query = queryParams.toString();
    const path = `/admin/audit${query ? `?${query}` : ""}`;

    const data = await httpClient.get<{ audit_logs: AuditLog[]; pagination: PaginationMeta }>(path);
    return { items: data.audit_logs, pagination: data.pagination };
  }
}
