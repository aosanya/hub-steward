import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { forgetOpenAgency, openAgency } from "../../shared/wakala/openAgency";
import { emptyWords } from "./AssistantPage";
import { askAssistant, offeredNames } from "./api";
import { agencyReadTools, scriptedModel, toolInfo, type Call } from "./agencyFixtures";
import { readsOnlyRule } from "./triager";

const mcp = vi.hoisted(() => ({ callTool: vi.fn(), listTools: vi.fn() }));

vi.mock("../../shared/wakala/mcp", () => ({ callTool: mcp.callTool, listTools: mcp.listTools, McpError: class extends Error {} }));

beforeEach(() => {
  openAgency("advisory");
  mcp.callTool.mockReset();
  mcp.listTools.mockReset();
});

afterEach(() => forgetOpenAgency());

const chatCalls = () => mcp.callTool.mock.calls.filter(([, name]) => name === "ai_chat_account").map(([, , args]) => args as { messages: { role: string; content: string }[]; tools?: { name: string; parameters: { properties: Record<string, unknown> } }[] });

const model = (calls: Call[]) => {
  const next = scriptedModel(calls);
  mcp.callTool.mockImplementation(async (_hub: string, name: string, args: Record<string, unknown>) => next(name, args));
};

const ask = (words: string) => askAssistant("acc1", [{ role: "user", content: words }]);

describe("the assistant in an agency", () => {
  it("offers the agency reads that the person's own tool list holds, beside the backlog reads", async () => {
    mcp.listTools.mockResolvedValue([...offeredNames, ...agencyReadTools].map(toolInfo));
    model([]);
    await ask("which tenders are open?");
    const names = (chatCalls()[0].tools ?? []).map((tool) => tool.name);
    expect(names).toEqual(expect.arrayContaining(agencyReadTools));
    expect(names).toContain("taskmanager_task_pending");
  });

  it("offers none of them to a person whose list holds none, and keeps the backlog-only rule", async () => {
    mcp.listTools.mockResolvedValue(offeredNames.map(toolInfo));
    model([]);
    await ask("which tenders are open?");
    const names = (chatCalls()[0].tools ?? []).map((tool) => tool.name);
    for (const name of agencyReadTools) expect(names).not.toContain(name);
    expect(chatCalls()[0].messages[0].content).toContain(readsOnlyRule);
  });

  it("tells the model it can read the agency's records and steps, and drops the rule that says it can read only the backlogs", async () => {
    mcp.listTools.mockResolvedValue([...offeredNames, ...agencyReadTools].map(toolInfo));
    model([]);
    await ask("which tenders are open?");
    const prompt = chatCalls()[0].messages[0].content;
    expect(prompt).not.toContain(readsOnlyRule);
    expect(prompt).toContain("agency_list_live_records");
    expect(prompt).toContain("agency_list_live_record_rows");
    expect(prompt).toContain("agency_list_my_open_steps");
  });

  it("reads the rows of a record by its code and hands the model the answers under their question prompts", async () => {
    mcp.listTools.mockResolvedValue([...offeredNames, ...agencyReadTools].map(toolInfo));
    model([{ id: "c1", name: "agency_list_live_record_rows", arguments: { record_code: "RC-1" } }]);
    const answer = await ask("which tenders are open?");
    expect(mcp.callTool).toHaveBeenCalledWith("", "agency_list_live_record_rows", expect.objectContaining({ record_code: "RC-1" }));
    expect(answer.text).toContain("Water utility tariff review");
    expect(answer.text).toContain("Tender name");
    expect(answer.text).not.toContain("not available");
  });

  it("hides the row read's history and order arguments from the model", async () => {
    mcp.listTools.mockResolvedValue([...offeredNames, ...agencyReadTools].map((name) => ({ ...toolInfo(name), inputSchema: { type: "object", properties: { instance_id: {}, record_code: {}, where: {}, history: {}, order_id: {} }, required: ["instance_id", "record_code"] } })));
    model([]);
    await ask("which tenders are open?");
    const rows = (chatCalls()[0].tools ?? []).find((tool) => tool.name === "agency_list_live_record_rows");
    expect(Object.keys(rows?.parameters.properties ?? {}).sort()).toEqual(["record_code", "where"]);
  });

  it("lists the person's open steps with their questions", async () => {
    mcp.listTools.mockResolvedValue([...offeredNames, ...agencyReadTools].map(toolInfo));
    model([{ id: "c1", name: "agency_list_my_open_steps", arguments: {} }]);
    const answer = await ask("what must I do next?");
    expect(answer.text).toContain("Describe the tender");
    expect(answer.text).toContain("Tender name");
    expect(answer.text).toContain("s1");
  });

  it("says in the empty chat that it reads the agency's records and the person's open steps", () => {
    expect(emptyWords).toMatch(/records/);
    expect(emptyWords).toMatch(/open steps/);
  });
});
