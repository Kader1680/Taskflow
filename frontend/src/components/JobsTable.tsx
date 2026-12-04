import { useState } from "react";
import type { Job } from "../types";
import { StatusDot } from "./StatsCards";
import { api, ApiError } from "../lib/api";

function formatDate(d?: string) {
  if (!d) return "–";
  return new Date(d).toLocaleString();
}

export default function JobsTable({
  jobs,
  onChanged,
}: {
  jobs: Job[];
  onChanged: () => void;
}) {
  const [retryingId, setRetryingId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function handleRetry(id: string) {
    setRetryingId(id);
    setError(null);
    try {
      await api.retryJob(id);
      onChanged();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Failed to retry job");
    } finally {
      setRetryingId(null);
    }
  }

  return (
    <div className="bg-white rounded-xl border border-slate-200 overflow-hidden">
      <div className="px-5 py-4 border-b border-slate-200 flex items-center justify-between">
        <h2 className="text-sm font-semibold text-slate-900">Job history</h2>
        {error && <span className="text-xs text-red-600">{error}</span>}
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-xs text-slate-500 uppercase tracking-wide border-b border-slate-100">
              <th className="px-5 py-2 font-medium">Type</th>
              <th className="px-5 py-2 font-medium">Status</th>
              <th className="px-5 py-2 font-medium">Attempts</th>
              <th className="px-5 py-2 font-medium">Created</th>
              <th className="px-5 py-2 font-medium">Finished</th>
              <th className="px-5 py-2 font-medium"></th>
            </tr>
          </thead>
          <tbody>
            {jobs.length === 0 && (
              <tr>
                <td colSpan={6} className="px-5 py-8 text-center text-slate-400">
                  No jobs yet — submit one above to get started.
                </td>
              </tr>
            )}
            {jobs.map((job) => (
              <tr key={job.id} className="border-b border-slate-50 last:border-0">
                <td className="px-5 py-3 text-slate-700">{job.type.replace("_", " ")}</td>
                <td className="px-5 py-3">
                  <span className="inline-flex items-center gap-1.5">
                    <StatusDot status={job.status} />
                    <span className="capitalize text-slate-700">
                      {job.status.replace("_", " ")}
                    </span>
                  </span>
                  {job.error_message && (
                    <p className="text-xs text-red-500 mt-0.5 max-w-xs truncate" title={job.error_message}>
                      {job.error_message}
                    </p>
                  )}
                </td>
                <td className="px-5 py-3 text-slate-500">
                  {job.attempts}/{job.max_attempts}
                </td>
                <td className="px-5 py-3 text-slate-500">{formatDate(job.created_at)}</td>
                <td className="px-5 py-3 text-slate-500">{formatDate(job.finished_at)}</td>
                <td className="px-5 py-3 text-right">
                  {(job.status === "failed" || job.status === "dead_letter") && (
                    <button
                      onClick={() => handleRetry(job.id)}
                      disabled={retryingId === job.id}
                      className="text-xs font-medium text-slate-900 hover:underline disabled:opacity-50"
                    >
                      {retryingId === job.id ? "Retrying..." : "Retry"}
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
