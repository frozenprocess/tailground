// @vitest-environment jsdom
import { afterEach, expect, it } from "vitest";
import type { TestReport } from "../engine/types";
import { render } from "../test/render";
import { TestsPanel, testCounts } from "./TestsPanel";

const failing: TestReport = {
  acl: {
    passed: false,
    cases: [
      { label: "alice → tag:web:443", expect: "reachable", pass: false, detail: "expected allowed, got denied" },
      { label: "alice → tag:db:5432", expect: "blocked", pass: true },
    ],
  },
  ssh: { passed: false, cases: [], rawFailures: ["unparsed failure"] },
};

let unmount: (() => Promise<void>) | undefined;
afterEach(async () => {
  await unmount?.();
  unmount = undefined;
});

it("counts failures, treating an engine-failed group as at least one", () => {
  expect(testCounts(failing)).toEqual({ total: 2, passed: 1, failing: 2 });
  expect(testCounts({ acl: { passed: false, cases: [{ label: "x", expect: "blocked", pass: true }] } }).failing).toBe(1);
  expect(testCounts({ acl: { passed: true, cases: [{ label: "x", expect: "blocked", pass: true }] } }).failing).toBe(0);
  expect(testCounts(undefined)).toEqual({ total: 0, passed: 0, failing: 0 });
});

it("renders each assertion and warns that the policy would be rejected", async () => {
  unmount = await render(<TestsPanel report={failing} />);
  const text = document.body.textContent ?? "";
  expect(text).toContain("Tailscale rejects a policy whose tests fail");
  expect(document.querySelectorAll("li.fail")).toHaveLength(1);
  expect(document.querySelectorAll("li.ok")).toHaveLength(1);
  expect(text).toContain("expected allowed, got denied");
  expect(text).toContain("unparsed failure");
});

it("omits the rejection warning when everything passes", async () => {
  unmount = await render(
    <TestsPanel report={{ acl: { passed: true, cases: [{ label: "a → b", expect: "reachable", pass: true }] } }} />,
  );
  expect(document.body.textContent).not.toContain("rejects");
});
