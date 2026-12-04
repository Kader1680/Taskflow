import { useCallback, useEffect, useState } from "react";
import { api, clearToken } from "../lib/api";
import type { Job, Stats, Worker } from "../types";
import StatsCards from "../components/StatsCards";
import JobForm from "../components/JobForm";
import JobsTable from "../components/JobsTable";
import WorkersPanel from "../components/WorkersPanel";

const POLL_INTERVAL_MS = 4000;

export default function Dashboard({ onLoggedOut }: { onLoggedOut: () => void }) {
  const [stats, setStats] = useState<Stats | null>(null);
  const [jobs, setJobs] = useState<Job[]>([]);
  const [workers, setWorkers] = useState<Worker[]>([]);

  const refresh = useCallback(async () => {
    try {
      const [statsResp, jobsResp, workersResp] = await Promise.all([
        api.stats(),
        api.listJobs(),
        api.workers(),
      ]);
      setStats(statsResp);
      setJobs(jobsResp.jobs);
      setWorkers(workersResp.workers);
    } catch {
      // Polling failures are not surfaced individually -- a single
      // missed refresh isn't actionable to the user, and the next tick
      // will usually recover on its own.
    }
  }, []);

  useEffect(() => {
    refresh();
    const id = setInterval(refresh, POLL_INTERVAL_MS);
    return () => clearInterval(id);
  }, [refresh]);

  function handleLogout() {
    clearToken();
    onLoggedOut();
  }

  return (
    <div className="min-h-screen">
      <header className="bg-white border-b border-slate-200">
        <div className="max-w-6xl mx-auto px-6 py-4 flex items-center justify-between">
          <h1 className="text-lg font-semibold text-slate-900">TaskFlow</h1>
          <button
            onClick={handleLogout}
            className="text-sm text-slate-500 hover:text-slate-900"
          >
            Sign out
          </button>
        </div>
      </header>

      <main className="max-w-6xl mx-auto px-6 py-8 space-y-6">
        <StatsCards stats={stats} />

        <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
          <div className="lg:col-span-2 space-y-6">
            <JobsTable jobs={jobs} onChanged={refresh} />
          </div>
          <div className="space-y-6">
            <JobForm onSubmitted={refresh} />
            <WorkersPanel workers={workers} />
          </div>
        </div>
      </main>
    </div>
  );
}
