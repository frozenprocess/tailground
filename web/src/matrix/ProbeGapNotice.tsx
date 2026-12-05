import { useStore } from "../state/store";
import type { ProbeGap } from "../engine/types";
import { isFatal } from "../engine/diagnostics";
import { addProbes } from "./probeSpec";

/** Stable identity of a gap for the dismiss state: the granted range, not the
 *  devices enforcing it. */
export function gapKey(g: ProbeGap): string {
  return `${g.proto}:${g.ports}`;
}

/** "tcp:9000", or "tcp:8000-8999 → probe 8000" when the suggested probe
 *  exercises only part of the granted range. */
export function gapLabel(g: ProbeGap): string {
  const base = `${g.proto}:${g.ports}`;
  if (g.suggested.port != null) {
    return String(g.suggested.port) === g.ports ? base : `${base} → probe ${g.suggested.port}`;
  }
  return `${base} → probe ${g.suggested.name}`;
}

/**
 * A one-line notice above the matrix and the graph while the compiled policy
 * grants a protocol/port no configured probe exercises: those pairs read as
 * denied even though the policy allows them, so the view is missing links.
 * The summary names only a count; hovering lists the missing ranges. Add all
 * adds a probe for every gap (the probes popover stays available for single
 * additions). Adding a probe re-evaluates, and the notice closes by itself
 * once nothing is missing. Dismissing hides the dismissed ranges for the
 * session — a new range brings it back. Hidden in learn mode, like the
 * policy-tests panel, so lessons keep their own script.
 */
export function ProbeGapNotice() {
  const result = useStore((s) => s.result);
  const evaluating = useStore((s) => s.evaluating);
  const inLearn = useStore((s) => s.leftTab === "learn");
  const probes = useStore((s) => s.probes);
  const setProbes = useStore((s) => s.setProbes);
  const dismissed = useStore((s) => s.dismissedProbeGaps);
  const dismissProbeGaps = useStore((s) => s.dismissProbeGaps);
  const setProbeEditorOpen = useStore((s) => s.setProbeEditorOpen);

  if (!result || evaluating || inLearn) return null;
  if ((result.diagnostics ?? []).some(isFatal)) return null;

  const gaps = (result.probeGaps ?? []).filter((g) => !dismissed.includes(gapKey(g)));
  if (gaps.length === 0) return null;

  return (
    <div className="probe-gap-notice" role="status" title={gaps.map(gapLabel).join(" · ")}>
      <p className="probe-gap-summary">
        {gaps.length === 1
          ? "1 granted port isn't probed, so its links aren't shown."
          : `${gaps.length} granted ports aren't probed, so their links aren't shown.`}
      </p>
      <button
        className="btn"
        onClick={() => setProbes(addProbes(probes, gaps.map((g) => g.suggested)))}
      >
        Add all
      </button>
      <button className="btn" onClick={() => setProbeEditorOpen(true)}>
        Edit probes
      </button>
      <button
        className="probe-gap-dismiss"
        aria-label="Dismiss"
        title="Dismiss until a new port shows up"
        onClick={() => dismissProbeGaps(gaps.map(gapKey))}
      >
        ✕
      </button>
    </div>
  );
}
