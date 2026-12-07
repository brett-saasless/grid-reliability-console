import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";

async function open(url: string) {
  vi.stubEnv("VITE_PLANT_DESK_URL", url);
  vi.resetModules();
  const { default: FrontDoor } = await import("./FrontDoor");
  return render(
    <MemoryRouter>
      <FrontDoor />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllEnvs();
});

const PIA = "Start here: Pia's 90-second path";
const SASHA = "Start here: Sasha's 90-second path";

describe("front door", () => {
  it("says what this is, then two cards that each lead with who the app is for", async () => {
    const { container } = await open("https://pd.example");
    expect(
      screen.getByRole("heading", {
        level: 1,
        name: "Plant Desk + Reliability Console: one plant, two customers",
      }),
    ).toBeTruthy();
    expect(
      screen.getByText(
        "Two working demos on one simulated plant: a customer-facing product, and an internal tool for the teams who run the plant.",
      ),
    ).toBeTruthy();
    const who = [...container.querySelectorAll(".door-who")].map((e) => e.textContent);
    expect(who).toEqual([
      "For the product managers who own a site from requirements to power-on date.",
      "For seven kinds of internal customer, from SREs to compliance.",
    ]);
    expect(
      screen.getByText(
        "Turn a tenant's request into a plant spec, a power-on date and the effect of every change. In this model, flexible load buys speed to power.",
      ),
    ).toBeTruthy();
    expect(
      screen.getByText(
        "An internal tool built as a product: test a utility flexibility request in a simulated plant, and approve a change only with evidence.",
      ),
    ).toBeTruthy();
  });

  it("makes Start here the one action in each card, Plant Desk's the primary", async () => {
    await open("https://pd.example");
    const pia = screen.getByRole("link", { name: PIA });
    const sasha = screen.getByRole("link", { name: SASHA });
    expect(pia.getAttribute("href")).toBe("https://pd.example/?guide=1");
    expect(sasha.getAttribute("href")).toBe("/console?guide=1");
    expect(pia.className).toBe("btn door-start primary");
    expect(sasha.className).toBe("btn door-start");
    // The brief is a side door, set quieter than the Start here button above it.
    const brief = screen.getByRole("link", { name: "Read the internal product brief" });
    expect(brief.getAttribute("href")).toBe("/brief");
    expect(brief.closest("p")?.className).toBe("door-aside");
  });

  it("keeps the decision trail off the front door, one quiet line away", async () => {
    const { container } = await open("https://pd.example");
    expect(screen.queryByRole("heading", { name: "What the reviews changed" })).toBeNull();
    expect(container.querySelector(".trail-list")).toBeNull();
    expect(screen.getByRole("link", { name: "How the product calls were made" }).getAttribute("href")).toBe(
      "/trail",
    );
    expect(screen.getByRole("link", { name: "One source of truth" }).getAttribute("href")).toBe(
      "/assumptions",
    );
    expect(container.querySelector(".door-foot a[href='/trail']")).toBeTruthy();
  });

  it("with no Plant Desk URL shows deploying soon, no empty link, and makes Sasha's path the primary", async () => {
    await open("");
    expect(screen.getByText("Plant Desk: deploying soon")).toBeTruthy();
    for (const a of screen.getAllByRole("link")) {
      const href = a.getAttribute("href");
      expect(href).toBeTruthy();
      expect(href).not.toMatch(/undefined/);
    }
    expect(screen.queryByRole("link", { name: PIA })).toBeNull();
    expect(screen.getByRole("link", { name: SASHA }).className).toBe("btn door-start primary");
  });
});
