import { cleanup, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Meta } from "../types";
import { SHARED_FACTS } from "../sharedFacts.gen";
import { DAY_ONE_QUESTIONS } from "../sharedFacts";

const meta = {
  params: [
    {
      key: "safety.socReserveFloorPercent",
      unit: "%",
      kind: "safety-rule",
      label: "Backup reserve SoC floor",
      min: 10,
      max: 90,
      default: 20,
      source: "Assumption: 20 % held back",
      bool: false,
    },
  ],
} as unknown as Meta;

vi.mock("../store", async (orig) => ({
  ...(await orig<typeof import("../store")>()),
  loadMeta: async () => meta,
}));

import Assumptions from "./Assumptions";

afterEach(cleanup);
const open = () =>
  render(
    <MemoryRouter initialEntries={["/assumptions"]}>
      <Assumptions />
    </MemoryRouter>,
  );

describe("Assumptions page", () => {
  it("opens with the intro", async () => {
    open();
    expect(
      await screen.findByText(
        "In this model, every number is either taken from public reporting or assumed. Facts both apps use come from one shared file, and a test fails if either app disagrees with it.",
      ),
    ).toBeTruthy();
  });
  it("shows one row per shared fact with value, unit, source tag and consequence", async () => {
    open();
    for (const f of SHARED_FACTS.facts) {
      const row = await screen.findByTestId(`fact-${f.id}`);
      expect(row.textContent).toContain(f.id);
      expect(row.textContent).toContain(String(f.value));
      expect(row.textContent).not.toContain("NaN");
      if (f.unit) expect(row.textContent).toContain(f.unit);
      expect(row.textContent).toContain(f.source);
      expect(row.textContent).toContain(f.ifWrong);
    }
  });
  it("lists this app's own assumptions", async () => {
    open();
    const sec = await screen.findByRole("region", { name: "Assumptions only this app makes" });
    expect(within(sec).getByText("safety.socReserveFloorPercent")).toBeTruthy();
  });
  it("lists exactly the seven day-one questions, in order", async () => {
    open();
    const list = await screen.findByRole("list", { name: "Day-one questions" });
    expect(
      within(list)
        .getAllByRole("listitem")
        .map((li) => li.textContent),
    ).toEqual(DAY_ONE_QUESTIONS);
    expect(DAY_ONE_QUESTIONS).toHaveLength(7);
    expect(DAY_ONE_QUESTIONS[0]).toBe(
      "Who has dispatch authority during a utility flexibility request, and who can override it?",
    );
  });
});
