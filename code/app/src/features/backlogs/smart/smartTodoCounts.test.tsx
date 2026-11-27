import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { forgetOpenAgency, openAgency } from "../../../shared/wakala/openAgency";
import type { BacklogsClient, Issue, IssueDetail } from "../shared/api";
import type { TodoCountsClient } from "../todoCounts/api";
import { SmartBacklogPage } from "./SmartBacklogPage";
import type { SmartBacklogClient } from "./types";

vi.mock("../../../shared/wakala/mcp", async () => {
  const actual = await vi.importActual<typeof import("../../../shared/wakala/mcp")>("../../../shared/wakala/mcp");
  return { ...actual, callTool: async () => ({ items: [] }) };
});

beforeEach(() => openAgency("hub-1"));

afterEach(() => forgetOpenAgency());

const made = (n: number, title: string): Issue => ({
  id: `t${n}`,
  code: `SW${n}`,
  title,
  description: "d",
  status: "pending",
  step: "To do",
  repo: "repo-a",
  topics: [],
  backlog: "Backlog",
  backlogId: "backlog",
  mark: "Ready",
  rank: n,
});

const all = [made(1, "Hook the voice"), made(2, "Rename the cards")];

const issues: BacklogsClient = {
  backlogs: async () => [],
  issues: async () => all,
  issue: async () => ({ ...all[0], waitsOn: [], waitedOnBy: [] }) as IssueDetail,
};

const smart: SmartBacklogClient = {
  choices: async () => ({ tag: [], mark: [], backlog: [], step: [], priority: [] }),
  count: async () => 2,
  create: async () => "x",
  read: async (id) => ({ id, name: "Ready to start", set: { match: "all", rules: [] }, issues: 2 }),
  update: async () => undefined,
  mayManage: async () => false,
  remove: async () => undefined,
};

const open = (todoCounts: TodoCountsClient) =>
  render(
    <MemoryRouter initialEntries={["/a/hub-1/backlogs/ready/smart"]}>
      <Routes>
        <Route path="/a/:agencyId/backlogs/:backlogId/smart" element={<SmartBacklogPage client={smart} issues={issues} manage={{ mayManage: async () => false } as never} todoCounts={todoCounts} />} />
      </Routes>
    </MemoryRouter>,
  );

const cardOf = (title: string) => screen.getByText(title).closest(".issue-row") as HTMLElement;

describe("a smart backlog's board shows each card's todo count", () => {
  it("shows 2 of 5 on a card with todos and no pill on one without, from one read", async () => {
    const read = vi.fn(async (_ids: string[]) => ({ t1: { done: 2, total: 5 } }));
    open({ counts: read });
    await userEvent.click(await screen.findByRole("button", { name: "Board" }));
    expect(await within(cardOf("Hook the voice")).findByText("2 of 5")).toBeInTheDocument();
    expect(cardOf("Rename the cards")).not.toHaveTextContent(/\d+ of \d+/);
    expect(read).toHaveBeenCalledTimes(1);
    expect(read).toHaveBeenCalledWith(["t1", "t2"]);
  });

  it("the list rows show no pill and ask for nothing", async () => {
    const read = vi.fn(async (_ids: string[]) => ({ t1: { done: 2, total: 5 } }));
    open({ counts: read });
    await userEvent.click(await screen.findByRole("button", { name: "List" }));
    expect(cardOf("Hook the voice")).not.toHaveTextContent(/\d+ of \d+/);
    expect(read).not.toHaveBeenCalled();
  });
});
