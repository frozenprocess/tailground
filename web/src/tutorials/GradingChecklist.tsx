import type { TestReport } from "../engine/types";
import { TestGroupList, testCounts, testGroups } from "../matrix/TestsPanel";

/** Live pass/fail of the lesson's `tests` / `sshTests` assertions. */
export function GradingChecklist({
  report,
  complete,
  graded,
}: {
  report: TestReport | undefined;
  complete: boolean;
  graded: boolean;
}) {
  const groups = testGroups(report);

  if (groups.length === 0) {
    return (
      <div className="grading empty-grading">
        {graded
          ? "Waiting for a valid policy — fix the error flagged in the editor."
          : "This lesson has no automated checks — follow the steps and watch the matrix."}
      </div>
    );
  }

  const { total, passed } = testCounts(report);

  return (
    <div className={`grading${complete ? " done" : ""}`}>
      <div className="grading-head">
        <span className="grading-score">
          {complete ? "✓ Lesson complete" : `${passed} / ${total} checks passing`}
        </span>
      </div>
      <TestGroupList groups={groups} />
    </div>
  );
}
