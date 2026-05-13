import { GOVERNANCE_API_URL } from "@shared/config/env";

// --- JSend Response Types ---

interface JSendSuccessResponse<T> {
  status: "success";
  data: T;
}

interface JSendFailResponse {
  status: "fail";
  data: Record<string, string>;
}

interface JSendErrorResponse {
  status: "error";
  message: string;
  code?: number;
}

type JSendResponse<T> = JSendSuccessResponse<T> | JSendFailResponse | JSendErrorResponse;

// --- Error Classes ---

export class ValidationError extends Error {
  constructor(public fields: Record<string, string>) {
    super(Object.values(fields).join(", "));
    this.name = "ValidationError";
  }
}

export class ServerError extends Error {
  constructor(message: string, public code?: number) {
    super(message);
    this.name = "ServerError";
  }
}

export class HttpError extends Error {
  constructor(
    public status: number,
    public statusText: string,
    public body?: unknown
  ) {
    super(`HTTP ${status}: ${statusText}`);
    this.name = "HttpError";
  }
}

// --- HTTP Client ---

function unwrapJSendResponse<T>(json: JSendResponse<T>): T {
  switch (json.status) {
    case "success":
      return json.data;
    case "fail":
      throw new ValidationError(json.data);
    case "error":
      throw new ServerError(json.message, json.code);
    default:
      throw new Error("Unknown response format");
  }
}

async function request<T>(
  method: string,
  path: string,
  body?: unknown
): Promise<T> {
  const url = `${GOVERNANCE_API_URL}${path}`;

  const headers: Record<string, string> = {
    "Content-Type": "application/json",
    Accept: "application/json",
  };

  // Inject JWT token from localStorage if available
  const token = localStorage.getItem("auth_token");
  if (token) {
    headers["Authorization"] = `Bearer ${token}`;
  }

  const res = await fetch(url, {
    method,
    headers,
    body: body ? JSON.stringify(body) : undefined,
  });

  // Handle 401: clear token and redirect to login
  if (res.status === 401) {
    localStorage.removeItem("auth_token");
    window.location.href = "/login";
    throw new HttpError(res.status, res.statusText);
  }

  if (!res.ok) {
    let errorBody: unknown;
    try {
      errorBody = await res.json();
    } catch {
      errorBody = await res.text();
    }

    // Try to parse as JSend fail/error response
    if (errorBody && typeof errorBody === "object" && "status" in (errorBody as object)) {
      const jsend = errorBody as JSendResponse<T>;
      if (jsend.status === "fail") {
        throw new ValidationError((jsend as JSendFailResponse).data);
      }
      if (jsend.status === "error") {
        throw new ServerError((jsend as JSendErrorResponse).message, (jsend as JSendErrorResponse).code);
      }
    }

    throw new HttpError(res.status, res.statusText, errorBody);
  }

  if (res.status === 204) {
    return undefined as T;
  }

  const json = await res.json() as JSendResponse<T>;
  return unwrapJSendResponse(json);
}

export const httpClient = {
  get<T>(path: string): Promise<T> {
    return request<T>("GET", path);
  },

  post<T>(path: string, body?: unknown): Promise<T> {
    return request<T>("POST", path, body);
  },

  put<T>(path: string, body?: unknown): Promise<T> {
    return request<T>("PUT", path, body);
  },

  del<T>(path: string): Promise<T> {
    return request<T>("DELETE", path);
  },
};
