"use client";

import { useCallback } from "react";
import { useRouter, useSearchParams, usePathname } from "next/navigation";
import { PaginationMeta } from "@shared/lib/types";

interface PaginationProps {
  pagination: PaginationMeta;
  onPageChange?: (offset: number) => void;
  onLimitChange?: (limit: number) => void;
  pageSizeOptions?: number[];
}

export function Pagination({
  pagination,
  onPageChange,
  onLimitChange,
  pageSizeOptions = [10, 20, 50],
}: PaginationProps) {
  const router = useRouter();
  const searchParams = useSearchParams();
  const pathname = usePathname();

  const { total, limit, offset, has_next } = pagination;

  const currentPage = Math.floor(offset / limit) + 1;
  const totalPages = Math.ceil(total / limit);
  const rangeStart = total === 0 ? 0 : offset + 1;
  const rangeEnd = Math.min(offset + limit, total);

  const hasPrevious = offset > 0;

  const updateURL = useCallback(
    (newOffset: number, newLimit: number) => {
      const params = new URLSearchParams(searchParams.toString());
      params.set("offset", String(newOffset));
      params.set("limit", String(newLimit));
      router.push(`${pathname}?${params.toString()}`);
    },
    [router, searchParams, pathname]
  );

  const handlePrevious = () => {
    const newOffset = Math.max(0, offset - limit);
    if (onPageChange) {
      onPageChange(newOffset);
    } else {
      updateURL(newOffset, limit);
    }
  };

  const handleNext = () => {
    const newOffset = offset + limit;
    if (onPageChange) {
      onPageChange(newOffset);
    } else {
      updateURL(newOffset, limit);
    }
  };

  const handleLimitChange = (newLimit: number) => {
    if (onLimitChange) {
      onLimitChange(newLimit);
    } else {
      // Reset to first page when changing page size
      updateURL(0, newLimit);
    }
  };

  return (
    <nav
      className="flex items-center justify-between border-t border-gray-200 px-4 py-3 sm:px-6"
      aria-label="Pagination"
    >
      <div className="flex items-center gap-4">
        <p className="text-sm text-gray-700">
          Showing <span className="font-medium">{rangeStart}</span>
          {" - "}
          <span className="font-medium">{rangeEnd}</span>
          {" of "}
          <span className="font-medium">{total}</span>
        </p>

        <div className="flex items-center gap-2">
          <label htmlFor="page-size" className="text-sm text-gray-700">
            Per page:
          </label>
          <select
            id="page-size"
            value={limit}
            onChange={(e) => handleLimitChange(Number(e.target.value))}
            className="rounded-md border border-gray-300 px-2 py-1 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-blue-500"
          >
            {pageSizeOptions.map((size) => (
              <option key={size} value={size}>
                {size}
              </option>
            ))}
          </select>
        </div>
      </div>

      <div className="flex items-center gap-2">
        <span className="text-sm text-gray-700">
          Page {currentPage} of {totalPages || 1}
        </span>
        <button
          onClick={handlePrevious}
          disabled={!hasPrevious}
          className="relative inline-flex items-center rounded-md border border-gray-300 bg-white px-3 py-2 text-sm font-medium text-gray-700 hover:bg-gray-50 disabled:opacity-50 disabled:cursor-not-allowed"
          aria-label="Previous page"
        >
          Previous
        </button>
        <button
          onClick={handleNext}
          disabled={!has_next}
          className="relative inline-flex items-center rounded-md border border-gray-300 bg-white px-3 py-2 text-sm font-medium text-gray-700 hover:bg-gray-50 disabled:opacity-50 disabled:cursor-not-allowed"
          aria-label="Next page"
        >
          Next
        </button>
      </div>
    </nav>
  );
}
