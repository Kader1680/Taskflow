import type { Stats } from "../types";

export default function StatsCards({ stats }: { stats: Stats | null }) {
  const cards = [
    { label: "Total jobs", value: stats?.total_jobs ?? "–" },
    { label: "Last 24h", value: stats?.jobs_last_24h ?? "–" },
    { label: "Active workers", value: stats?.active_workers ?? "–" },
    {
      label: "Avg duration",
      value: stats ? `${Math.round(stats.avg_duration_ms)} ms` : "–",
    },
  ];

  return (
    <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
      {cards.map((c) => (
        <div key={c.label} className="bg-white rounded-xl border border-slate-200 p-4">
          <p className="text-xs font-medium text-slate-500 uppercase tracking-wide">
            {c.label}
          </p>
          <p className="text-2xl font-semibold text-slate-900 mt-1">{c.value}</p>
        </div>
      ))}

      {stats && (
        <div className="col-span-2 md:col-span-4 bg-white rounded-xl border border-slate-200 p-4 flex flex-wrap gap-6">
          {Object.entries(stats.count_by_status).map(([status, count]) => (
            <div key={status} className="flex items-center gap-2">
              <StatusDot status={status} />
              <span className="text-sm text-slate-600 capitalize">
                {status.replace("_", " ")}
              </span>
              <span className="text-sm font-semibold text-slate-900">{count}</span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

export function StatusDot({ status }: { status: string }) {
  const colors: Record<string, string> = {
    pending: "bg-amber-400",
    processing: "bg-blue-500",
    completed: "bg-emerald-500",
    failed: "bg-red-500",
    dead_letter: "bg-slate-900",
    online: "bg-emerald-500",
    offline: "bg-slate-300",
  };
  return <span className={`inline-block w-2 h-2 rounded-full ${colors[status] ?? "bg-slate-300"}`} />;
}
