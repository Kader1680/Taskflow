export type JobStatus =
  | "pending"
  | "processing"
  | "completed"
  | "failed"
  | "dead_letter";

export type JobType = "image_resize" | "report_generate";

export interface Job {
  id: string;
  user_id: string;
  type: JobType;
  status: JobStatus;
  payload: unknown;
  result?: unknown;
  error_message?: string;
  attempts: number;
  max_attempts: number;
  priority: number;
  created_at: string;
  updated_at: string;
  started_at?: string;
  finished_at?: string;
}

export interface JobEvent {
  id: number;
  job_id: string;
  event: string;
  detail?: string;
  created_at: string;
}

export interface Worker {
  id: string;
  hostname: string;
  status: string;
  jobs_processed: number;
  jobs_failed: number;
  last_heartbeat: string;
  started_at: string;
}

export interface Stats {
  total_jobs: number;
  count_by_status: Record<string, number>;
  count_by_type: Record<string, number>;
  avg_duration_ms: number;
  active_workers: number;
  jobs_last_24h: number;
}

export interface AuthResponse {
  token: string;
  user: { id: string; email: string };
}
