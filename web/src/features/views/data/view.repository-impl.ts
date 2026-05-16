import { httpClient } from "@shared/lib/http-client";
import { ViewRepository } from "../domain/view.repository";
import { ViewListItem, ViewListFilter } from "../domain/view.entity";
import { PaginatedResponse, PaginationMeta } from "@shared/lib/types";

export class ViewRepositoryImpl implements ViewRepository {
  async listAllViews(
    filter: ViewListFilter,
    params?: { limit?: number; offset?: number }
  ): Promise<PaginatedResponse<ViewListItem>> {
    const queryParams = new URLSearchParams();

    if (filter.tenant) queryParams.set("tenant", filter.tenant);
    if (filter.status) queryParams.set("status", filter.status);
    if (filter.search) queryParams.set("search", filter.search);
    if (params?.limit !== undefined)
      queryParams.set("limit", String(params.limit));
    if (params?.offset !== undefined)
      queryParams.set("offset", String(params.offset));

    const query = queryParams.toString();
    const path = `/admin/views${query ? `?${query}` : ""}`;

    const data = await httpClient.get<{
      views: ViewListItem[];
      pagination: PaginationMeta;
    }>(path);

    return { items: data.views, pagination: data.pagination };
  }
}
