// @vitest-environment jsdom
import { act } from "react";
import { afterEach, beforeEach, expect, it } from "vitest";
import { render } from "../test/render";
import { useStore } from "../state/store";
import { defaultProbes, type EngineResult, type ProbeGap } from "../engine/types";
import { ProbeGapNotice } from "./ProbeGapNotice";

const gap = (over: Partial<ProbeGap> = {}): ProbeGap => ({
  proto: "tcp",
  ports: "9000",
  suggested: { name: "tcp:9000", proto: "tcp", port: 9000 },
  dsts: [2, 3],
  ...over,
});

const result = (probeGaps?: ProbeGap[]): EngineResult => ({
  matrices: { https: {} },
  actors: [
    { id: 2, name: "web-1", kind: "tagged", ips: [] },
    { id: 3, name: "db-1", kind: "tagged", ips: [] },
  ],
  probeGaps,
  engine: { headscaleCommit: "t", tailscaleVersion: "t" },
});

const setStore = (patch: Partial<ReturnType<typeof useStore.getState>>) =>
  act(async () => useStore.setState(patch));
const click = (el: Element | null) => act(async () => void (el as HTMLElement).click());
const button = (label: string) =>
  [...document.querySelectorAll("button")].find((b) => b.textContent === label) ?? null;
const notice = () => document.querySelector(".probe-gap-notice");

beforeEach(() => useStore.setState(useStore.getInitialState(), true));

let unmount: (() => Promise<void>) | undefined;
afterEach(async () => {
  await unmount?.();
  unmount = undefined;
});

it("renders nothing when probeGaps is missing or empty", async () => {
  await setStore({ result: result(undefined) });
  unmount = await render(<ProbeGapNotice />);
  expect(notice()).toBeNull();
  await setStore({ result: result([]) });
  expect(notice()).toBeNull();
});

it("summarizes the gaps on one line and names them only on hover", async () => {
  await setStore({
    leftTab: "tailnet",
    result: result([gap(), gap({ ports: "8000-8999", suggested: { name: "tcp:8000", proto: "tcp", port: 8000 } })]),
  });
  unmount = await render(<ProbeGapNotice />);
  const text = document.body.textContent ?? "";
  expect(text).toContain("2 granted ports aren't probed, so their links aren't shown.");
  expect(text).not.toContain("tcp:9000");
  const title = notice()?.getAttribute("title") ?? "";
  expect(title).toContain("tcp:9000");
  expect(title).toContain("tcp:8000-8999 → probe 8000");
});

it("Add all adds every suggested probe without duplicates", async () => {
  // Two ranges suggesting the same first port must collapse into one probe.
  await setStore({
    leftTab: "tailnet",
    result: result([gap(), gap({ ports: "9000-9002", suggested: { name: "tcp:9000", proto: "tcp", port: 9000 } })]),
  });
  unmount = await render(<ProbeGapNotice />);
  await click(button("Add all"));
  const probes = useStore.getState().probes;
  expect(probes).toHaveLength(defaultProbes().length + 1);
  expect(probes.filter((p) => p.name === "tcp:9000")).toHaveLength(1);
});

it("Edit probes opens the probe editor popover", async () => {
  await setStore({ leftTab: "tailnet", result: result([gap()]) });
  unmount = await render(<ProbeGapNotice />);
  await click(button("Edit probes"));
  expect(useStore.getState().probeEditorOpen).toBe(true);
});

it("Dismiss hides the notice until a new gap appears", async () => {
  await setStore({ leftTab: "tailnet", result: result([gap()]) });
  unmount = await render(<ProbeGapNotice />);
  await click(notice()?.querySelector(".probe-gap-dismiss") ?? null);
  expect(notice()).toBeNull();
  expect(useStore.getState().dismissedProbeGaps).toEqual(["tcp:9000"]);

  // The dismissed range stays hidden; a new range brings the notice back.
  await setStore({
    result: result([gap(), gap({ ports: "9100", suggested: { name: "tcp:9100", proto: "tcp", port: 9100 } })]),
  });
  expect(document.body.textContent).toContain("1 granted port isn't probed, so its links aren't shown.");
  const title = notice()?.getAttribute("title") ?? "";
  expect(title).toContain("tcp:9100");
  expect(title).not.toContain("tcp:9000");
});

it("stays hidden while evaluating, in learn mode and on fatal diagnostics", async () => {
  await setStore({ result: result([gap()]), evaluating: true });
  unmount = await render(<ProbeGapNotice />);
  expect(notice()).toBeNull();

  await setStore({ evaluating: false, leftTab: "learn" });
  expect(notice()).toBeNull();

  await setStore({
    leftTab: "tailnet",
    result: {
      ...result([gap()]),
      diagnostics: [{ severity: "error", code: "parse", message: "broken" }],
    },
  });
  expect(notice()).toBeNull();
});
