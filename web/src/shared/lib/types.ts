/**
 * PaginationMeta represents the pagination metadata returned by the backend.
 */
export interface PaginationMeta {
  total: number;
  limit: number;
  offset: number;
  has_next: boolean;
}

/**
 * PaginatedResponse wraps a list of items with pagination metadata.
 * Used by repository implementations that return paginated data.
 */
export interface PaginatedResponse<T> {
  items: T[];
  pagination: PaginationMeta;
}
