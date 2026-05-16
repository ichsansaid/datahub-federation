import { PaginatedResponse } from "@shared/lib/types";
import { ViewListItem, ViewListFilter } from "./view.entity";

export interface ViewRepository {
  listAllViews(
    filter: ViewListFilter,
    params?: { limit?: number; offset?: number }
  ): Promise<PaginatedResponse<ViewListItem>>;
}
