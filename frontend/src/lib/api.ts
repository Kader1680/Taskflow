import type { AuthResponse, Job, JobEvent, Stats, Worker } from "../types";

const TOKEN_KEY = "taskflow_token";

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY);
}

export function setToken(token: string) {
  localStorage.setItem(TOKEN_KEY, token);
}

export function clearToken() {
  localStorage.removeItem(TOKEN_KEY);
}

class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const token = getToken();
  const headers = new Headers(options.headers);
  headers.set("Content-Type", "application/json");
  if (token) headers.set("Authorization", `Bearer ${token}`);

  const res = await fetch(`/api/v1${path}`, { ...options, headers });

  if (res.status === 401) {
    clearToken();
  }

  if (!res.ok) {
    let message = `Request failed with status ${res.status}`;
    try {
      const body = await res.json();
      if (body?.error) message = body.error;
    } catch {
      /* ignore non-JSON error bodies */
    }
    throw new ApiError(res.status, message);
  }

  if (res.status === 204) return undefined as T;
  return res.json() as Promise<T>;
}

export const api = {
  register: (email: string, password: string) =>
    request<AuthResponse>("/auth/register", {
      method: "POST",
      body: JSON.stringify({ email, password }),
    }),

  login: (email: string, password: string) =>
    request<AuthResponse>("/auth/login", {
      method: "POST",
      body: JSON.stringify({ email, password }),
    }),

  createJob: (type: string, payload: unknown, priority = 0, maxAttempts = 3) =>
    request<Job>("/jobs", {
      method: "POST",
      body: JSON.stringify({
        type,
        payload,
        priority,
        max_attempts: maxAttempts,
      }),
    }),

  listJobs: (status?: string) =>
    request<{ jobs: Job[] }>(`/jobs${status ? `?status=${status}` : ""}`),

  getJob: (id: string) => request<{ job: Job; events: JobEvent[] }>(`/jobs/${id}`),

  retryJob: (id: string) =>
    request<{ status: string }>(`/jobs/${id}/retry`, { method: "POST" }),

  stats: () => request<Stats>("/stats"),

  workers: () => request<{ workers: Worker[] }>("/workers"),
};

export { ApiError };
