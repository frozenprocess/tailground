import { useState } from "react";
import { useStore } from "../state/store";
import { parseProbe } from "./probeSpec";

export function ProbeEditor() {
  const probes = useStore((s) => s.probes);
  const setProbes = useStore((s) => s.setProbes);
  // Open state lives in the store so the probe-gap notice can open the popover
  // with its "Edit probes" action. MatrixView and GraphView never mount at the
  // same time, so at most one editor renders it.
  const open = useStore((s) => s.probeEditorOpen);
  const setOpen = useStore((s) => s.setProbeEditorOpen);
  const [draft, setDraft] = useState("");
  const [err, setErr] = useState(false);

  const add = () => {
    const p = parseProbe(draft);
    if (!p) {
      setErr(true);
      return;
    }
    if (!probes.some((x) => x.name === p.name)) setProbes([...probes, p]);
    setDraft("");
    setErr(false);
  };

  return (
    <div style={{ position: "relative" }}>
      <button className="btn" onClick={() => setOpen(!open)} title="Edit probes">
        probes ⋯
      </button>
      {open && (
        <div
          style={{
            position: "absolute",
            right: 0,
            top: "calc(100% + 4px)",
            zIndex: 10,
            background: "var(--surface)",
            border: "1px solid var(--border-strong)",
            borderRadius: "var(--radius-sm)",
            boxShadow: "var(--shadow-md)",
            padding: 10,
            width: 220,
          }}
        >
          <div style={{ display: "flex", flexDirection: "column", gap: 4, marginBottom: 8 }}>
            {probes.map((p) => (
              <div
                key={p.name}
                style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}
              >
                <code style={{ fontSize: 12 }}>{p.name}</code>
                <button
                  className="row-del"
                  onClick={() => setProbes(probes.filter((x) => x.name !== p.name))}
                  disabled={probes.length === 1}
                >
                  ✕
                </button>
              </div>
            ))}
          </div>
          <div style={{ display: "flex", gap: 4 }}>
            <input
              type="text"
              value={draft}
              placeholder="tcp:8080"
              style={{ flex: 1, borderColor: err ? "var(--accent)" : undefined }}
              onChange={(e) => {
                setDraft(e.target.value);
                setErr(false);
              }}
              onKeyDown={(e) => e.key === "Enter" && add()}
            />
            <button className="btn" onClick={add}>
              add
            </button>
          </div>
          <p
            style={{
              margin: "6px 0 0",
              fontSize: 11,
              lineHeight: 1.4,
              color: "var(--text-subtle)",
            }}
          >
            <code>tcp:443</code>, <code>udp:53</code>, <code>sctp:9899</code>,{" "}
            <code>icmp</code>, <code>gre</code>, <code>esp</code>,{" "}
            <code>ipv4</code> (IP-in-IP), or a raw number as <code>ip:47</code>.
          </p>
        </div>
      )}
    </div>
  );
}
