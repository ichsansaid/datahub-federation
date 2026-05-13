import { HttpError } from "./http-client";

export interface AppError {
  message: string;
  status?: number;
  details?: unknown;
}

export function toAppError(error: unknown): AppError {
  if (error instanceof HttpError) {
    return {
      message: error.message,
      status: error.status,
      details: error.body,
    };
  }

  if (error instanceof Error) {
    return { message: error.message };
  }

  return { message: "An unexpected error occurred" };
}
