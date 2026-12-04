import { FormEvent, useState } from "react";
import { api, ApiError } from "../lib/api";

const REPORT_SAMPLE = `{
  "title": "Weekly Sales",
  "rows": [
    { "label": "Mon", "value": 120 },
    { "label": "Tue", "value": 95 },
    { "label": "Wed", "value": 140 }
  ]
}`;

const IMAGE_SAMPLE = `{
  "image_base64": "<base64-encoded PNG or JPEG>",
  "width": 200,
  "height": 200
}`;

export default function JobForm({ onSubmitted }: { onSubmitted: () => void }) {
  const [type, setType] = useState<"report_generate" | "image_resize">("report_generate");
  const [payload, setPayload] = useState(REPORT_SAMPLE);
  const [priority, setPriority] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  function handleTypeChange(next: "report_generate" | "image_resize") {
    setType(next);
    setPayload(next === "report_generate" ? REPORT_SAMPLE : IMAGE_SAMPLE);
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    let parsed: unknown;
    try {
      parsed = JSON.parse(payload);
    } catch {
      setError("Payload must be valid JSON");
      return;
    }

    setSubmitting(true);
    try {
      await api.createJob(type, parsed, priority);
      onSubmitted();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Failed to submit job");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <form onSubmit={handleSubmit} className="bg-white rounded-xl border border-slate-200 p-5 space-y-4">
      <h2 className="text-sm font-semibold text-slate-900">Submit a job</h2>

      <div className="flex gap-2">
        {(["report_generate", "image_resize"] as const).map((t) => (
          <button
            key={t}
            type="button"
            onClick={() => handleTypeChange(t)}
            className={`text-xs font-medium px-3 py-1.5 rounded-lg border transition ${
              type === t
                ? "bg-slate-900 text-white border-slate-900"
                : "bg-white text-slate-600 border-slate-300"
            }`}
          >
            {t === "report_generate" ? "Report generation" : "Image resize"}
          </button>
        ))}
      </div>

      <div>
        <label className="block text-xs font-medium text-slate-500 mb-1">Payload (JSON)</label>
        <textarea
          value={payload}
          onChange={(e) => setPayload(e.target.value)}
          rows={7}
          className="w-full font-mono text-xs rounded-lg border border-slate-300 p-3 focus:outline-none focus:ring-2 focus:ring-slate-900"
        />
      </div>

      <div className="flex items-center gap-3">
        <label className="flex items-center gap-2 text-xs text-slate-600">
          <input
            type="checkbox"
            checked={priority > 0}
            onChange={(e) => setPriority(e.target.checked ? 1 : 0)}
          />
          High priority
        </label>
      </div>

      {error && <p className="text-sm text-red-600">{error}</p>}

      <button
        type="submit"
        disabled={submitting}
        className="w-full bg-slate-900 text-white rounded-lg py-2 text-sm font-medium hover:bg-slate-800 disabled:opacity-50 transition"
      >
        {submitting ? "Submitting..." : "Submit job"}
      </button>
    </form>
  );
}
