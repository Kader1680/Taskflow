import type { Worker } from "../types";
import { StatusDot } from "./StatsCards";

export default function WorkersPanel({ workers }: { workers: Worker[] }) {
  return (
    <div className="bg-white rounded-xl border border-slate-200 p-5">
      <h2 className="text-sm font-semibold text-slate-900 mb-3">Worker fleet</h2>
      {workers.length === 0 && (
        <p className="text-sm text-slate-400">No workers have reported in yet.</p>
      )}
      <ul className="space-y-3">
        {workers.map((w) => (
          <li key={w.id} className="flex items-center justify-between text-sm">
            <div className="flex items-center gap-2">
              <StatusDot status={w.status} />
              <span className="font-mono text-xs text-slate-700">{w.id}</span>
            </div>
            <div className="text-xs text-slate-500">
              {w.jobs_processed} ok · {w.jobs_failed} failed
            </div>
          </li>
        ))}
      </ul>
    </div>
  );
}
