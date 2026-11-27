import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { forgetOpenAgency, openAgency } from "../../shared/wakala/openAgency";
import { askAssistant, offeredNames } from "./api";
import { agencyReadTools, agencyWriteTool, scriptedModel, toolInfo, type Call } from "./agencyFixtures";
import { ConfirmCard } from "./ConfirmCard";
import { cancelledResult, confirmWords, unconfirmedResult, writeLines } from "./confirm";

const mcp = vi.hoisted(() => ({ callTool: vi.fn(), listTools: vi.fn() }));

vi.mock("../../shared/wakala/mcp", () => ({ callTool: mcp.callTool, listTools: mcp.listTools, McpError: class extends Error {} }));

beforeEach(() => {
  openAgency("advisory");
  mcp.callTool.mockReset();
  mcp.listTools.mockReset();
  mcp.listTools.mockResolvedValue([...offeredNames, ...agencyReadTools, agencyWriteTool].map(toolInfo));
});

afterEach(() => forgetOpenAgency());

const logClient: Call = { id: "c1", name: agencyWriteTool, arguments: { step_id: "s2", answers: { "Client name": "Harbour Supplies Ltd" } } };

const run = async (call: Call, confirm?: (write: unknown, seen?: unknown) => Promise<boolean>) => {
  const model = scriptedModel([call]);
  mcp.callTool.mockImplementation(async (_hub: string, name: string, args: Record<string, unknown>) => model(name, args));
  return askAssistant("acc1", [{ role: "user", content: "log a client called Harbour Supplies Ltd" }], () => undefined, confirm as never);
};

const sent = () => mcp.callTool.mock.calls.filter(([, name]) => name === agencyWriteTool);

describe("sending a step's answers is a write that the person confirms", () => {
  it("is offered to the model with the send key and the extras hidden", async () => {
    mcp.listTools.mockResolvedValue([...offeredNames, ...agencyReadTools, agencyWriteTool].map((name) => ({ ...toolInfo(name), inputSchema: { type: "object", properties: { instance_id: {}, step_id: {}, answers: {}, order_id: {}, row_id: {}, send_key: {}, another_sheet: {}, place_refs: {} }, required: ["instance_id", "step_id", "answers"] } })));
    await run({ id: "c0", name: "agency_list_live_records", arguments: {} });
    const chat = mcp.callTool.mock.calls.find(([, name]) => name === "ai_chat_account");
    const write = (chat?.[2] as { tools: { name: string; parameters: { properties: Record<string, unknown> } }[] }).tools.find((tool) => tool.name === agencyWriteTool);
    expect(Object.keys(write?.parameters.properties ?? {}).sort()).toEqual(["answers", "order_id", "row_id", "step_id"]);
  });

  it("asks the person first, naming the form and each answer, and sends once with one send key", async () => {
    const confirm = vi.fn().mockResolvedValue(true);
    await run(logClient, confirm);
    expect(confirm).toHaveBeenCalledTimes(1);
    expect(confirm.mock.calls[0][0]).toMatchObject({ tool: agencyWriteTool, heading: "Client form", arguments: { step_id: "s2", answers: { "Client name": "Harbour Supplies Ltd" }, send_key: expect.any(String) } });
    expect(sent()).toHaveLength(1);
    expect(sent()[0][2]).toMatchObject({ step_id: "s2", answers: { "Client name": "Harbour Supplies Ltd" }, send_key: expect.any(String) });
  });

  it("sends nothing when the person cancels, and tells the model so", async () => {
    const answer = await run(logClient, async () => false);
    expect(sent()).toHaveLength(0);
    expect(answer.text).toContain(cancelledResult);
  });

  it("sends nothing when nothing can ask the person", async () => {
    const answer = await run(logClient);
    expect(sent()).toHaveLength(0);
    expect(answer.text).toContain(unconfirmedResult);
  });

  it("refuses before the card a step that is not open for the person", async () => {
    const confirm = vi.fn().mockResolvedValue(true);
    const answer = await run({ id: "c1", name: agencyWriteTool, arguments: { step_id: "nope", answers: {} } }, confirm);
    expect(confirm).not.toHaveBeenCalled();
    expect(sent()).toHaveLength(0);
    expect(answer.text).toContain("not open");
  });

  it("refuses before the card when a required answer is missing, naming the question", async () => {
    const confirm = vi.fn().mockResolvedValue(true);
    const answer = await run({ id: "c1", name: agencyWriteTool, arguments: { step_id: "s1", answers: { Budget: "12000" } } }, confirm);
    expect(confirm).not.toHaveBeenCalled();
    expect(sent()).toHaveLength(0);
    expect(answer.text).toContain("Tender name");
    expect(answer.text).toContain("Nothing was done");
  });

  it("refuses before the card an answer to a question the form does not have", async () => {
    const confirm = vi.fn().mockResolvedValue(true);
    const answer = await run({ id: "c1", name: agencyWriteTool, arguments: { step_id: "s2", answers: { "Client name": "Harbour Supplies Ltd", Colour: "red" } } }, confirm);
    expect(confirm).not.toHaveBeenCalled();
    expect(answer.text).toContain("Colour");
  });
});

describe("the card shows what will change", () => {
  const write = { tool: agencyWriteTool, heading: "Tender form", arguments: { step_id: "s1", answers: { "Tender name": "Water utility tariff review", Budget: "12000" }, send_key: "k" } };

  it("has a line for the form and a line for each answer", () => {
    expect(writeLines(write)).toEqual(['Send "Tender form"', "Tender name: Water utility tariff review", "Budget: 12000"]);
  });

  it("is a card with a Send button and a Cancel button", async () => {
    const settle = vi.fn();
    render(<ConfirmCard write={write} settle={settle} held={[]} client={{ backlogs: async () => [], issue: () => Promise.reject(new Error("none")) }} />);
    expect(screen.getByText("Tender name: Water utility tariff review")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: confirmWords[agencyWriteTool] }));
    expect(settle).toHaveBeenCalledWith(true);
  });
});
