import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { forgetOpenAgency, openAgency } from "../../shared/wakala/openAgency";
import { askAssistant, offeredNames } from "./api";
import { agencyReadTools, scriptedModel, toolInfo, type Call } from "./agencyFixtures";
import { ResultsPanel } from "./ResultsPanel";
import { questionOptions, withIds } from "./results";

const mcp = vi.hoisted(() => ({ callTool: vi.fn(), listTools: vi.fn() }));

vi.mock("../../shared/wakala/mcp", () => ({ callTool: mcp.callTool, listTools: mcp.listTools, McpError: class extends Error {} }));

beforeEach(() => {
  openAgency("advisory");
  mcp.callTool.mockReset();
  mcp.listTools.mockReset();
  mcp.listTools.mockResolvedValue([...offeredNames, ...agencyReadTools].map(toolInfo));
});

afterEach(() => forgetOpenAgency());

const answerTo = async (calls: Call[]) => {
  const model = scriptedModel(calls);
  mcp.callTool.mockImplementation(async (_hub: string, name: string, args: Record<string, unknown>) => model(name, args));
  return askAssistant("acc1", [{ role: "user", content: "show me" }]);
};

const tenders: Call = { id: "c1", name: "agency_list_live_record_rows", arguments: { record_code: "RC-1" } };

const steps: Call = { id: "c2", name: "agency_list_my_open_steps", arguments: {} };

function Where() {
  return <p>{useLocation().pathname}</p>;
}

const panel = (lists: ReturnType<typeof withIds>) =>
  render(
    <MemoryRouter initialEntries={["/a/advisory/chat/assistant"]}>
      <Routes>
        <Route path="/a/:agencyId/chat/assistant" element={<ResultsPanel results={lists} picked={lists[0]?.id ?? ""} onPick={() => undefined} />} />
        <Route path="*" element={<Where />} />
      </Routes>
    </MemoryRouter>,
  );

describe("what the assistant reads in an agency is shown in the Results", () => {
  it("makes a list of the record's rows, named after the record", async () => {
    const answer = await answerTo([tenders]);
    expect(answer.lists).toHaveLength(1);
    expect(answer.lists[0]).toMatchObject({ title: "Tenders", total: 2 });
  });

  it("shows each row with its title and the answers under their questions", async () => {
    const answer = await answerTo([tenders]);
    panel(withIds(answer.lists, 1));
    expect(screen.getByText("Water utility tariff review")).toBeInTheDocument();
    expect(screen.getByText("Rural road survey")).toBeInTheDocument();
    expect(screen.getAllByText("Budget")).toHaveLength(2);
    expect(screen.getByText("12000")).toBeInTheDocument();
  });

  it("makes a list of the open steps that opens a step's page", async () => {
    const answer = await answerTo([steps]);
    expect(answer.lists[0]).toMatchObject({ title: "Your open steps", total: 2 });
    panel(withIds(answer.lists, 1));
    await userEvent.click(screen.getByRole("button", { name: /Tender form/ }));
    expect(await screen.findByText("/a/advisory/steps/s1")).toBeInTheDocument();
  });

  it("keeps a list of no rows out of the Results", async () => {
    const answer = await answerTo([{ id: "c3", name: "agency_list_live_record_rows", arguments: { record_code: "RC-2" } }]);
    expect(answer.lists).toEqual([]);
  });

  it("offers the titles of two or three rows as buttons when it asks which one is meant", async () => {
    const answer = await answerTo([tenders]);
    expect(questionOptions("Which tender do you mean?", answer.lists)).toEqual(["Water utility tariff review", "Rural road survey"]);
  });
});
