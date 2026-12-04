import type { TestGroup, TestReport } from "../engine/types";

/** The report's groups with display names, in a fixed order. */
export function testGroups(report: TestReport | undefined): [string, TestGroup][] {
  const groups: [string, TestGroup][] = [];
  if (report?.acl) groups.push(["Reachability", report.acl]);
  if (report?.ssh) groups.push(["SSH", report.ssh]);
  return groups;
}

/**
 * Counts for a test report. `failing` is the number of failed assertions plus
 * unattributed failure lines; it is at least 1 for any group the engine marked
 * failed, since `passed` is authoritative and per-case marks are best-effort.
 */
export function testCounts(report: TestReport | undefined) {
  let total = 0;
  let passed = 0;
  let failing = 0;
  for (const [, g] of testGroups(report)) {
    const ok = g.cases.filter((c) => c.pass).length;
    total += g.cases.length;
    passed += ok;
    if (!g.passed) {
      failing += Math.max(1, g.cases.length - ok + (g.rawFailures?.length ?? 0));
    }
  }
  return { total, passed, failing };
}

/** Pass/fail list of each assertion in `groups`, plus unattributed failures. */
export function TestGroupList({ groups }: { groups: [string, TestGroup][] }) {
  return (
    <>
      {groups.map(([name, g]) => (
        <div key={name} className="grading-group">
          {groups.length > 1 && <div className="eyebrow">{name}</div>}
          <ul>
            {g.cases.map((c, i) => (
              <li key={i} className={c.pass ? "ok" : "fail"}>
                <span className="mark">{c.pass ? "✓" : "✗"}</span>
                <span className="case-label">
                  {c.label} <span className="expect">— {c.expect}</span>
                </span>
                {c.detail && <span className="case-detail">{c.detail}</span>}
              </li>
            ))}
          </ul>
          {g.rawFailures?.map((f, i) => (
            <div key={i} className="raw-failure">
              {f}
            </div>
          ))}
        </div>
      ))}
    </>
  );
}

/**
 * Body of the policy-tests panel: the outcome of the policy's own `tests` /
 * `sshTests` blocks. Wrapped by `AnalysisStrip` in a collapsible `<Panel>`;
 * rendered wherever the matrix or graph is shown, when the policy declares
 * tests. Failing assertions are also flagged in the editor.
 */
export function TestsPanel({ report }: { report: TestReport }) {
  const { failing } = testCounts(report);
  return (
    <div className="grading tests-panel">
      {failing > 0 && (
        <p className="tests-reject">
          Tailscale rejects a policy whose tests fail. Fix the policy or the
          assertion flagged in the editor.
        </p>
      )}
      <TestGroupList groups={testGroups(report)} />
    </div>
  );
}
