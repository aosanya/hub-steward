import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { forgetOpenAgency, openAgency } from "../../shared/wakala/openAgency";
import { loadDraft, stepDraftKey } from "../forms/answers";
import { routes } from "../../app/routes";
import { AssistantPage } from "./AssistantPage";
import { askAssistant, offeredNames, type AssistantClient } from "./api";
import { agencyReadTools, scriptedModel, toolInfo, type Call } from "./agencyFixtures";

const mcp = vi.hoisted(() => ({ callTool: vi.fn(), listTools: vi.fn() }));

vi.mock("../../shared/wakala/mcp", () => ({ callTool: mcp.callTool, listTools: mcp.listTools, McpError: class extends Error {} }));

beforeEach(() => {
  openAgency("advisory");
  sessionStorage.clear();
  mcp.callTool.mockReset();
  mcp.listTools.mockReset();
  mcp.listTools.mockResolvedValue([...offeredNames, ...agencyReadTools].map(toolInfo));
});

afterEach(() => forgetOpenAgency());

const showForm = (args: Record<string, unknown>): Call => ({ id: "c1", name: "assistant_show_step_form", arguments: args });

const answerTo = async (call: Call) => {
  const model = scriptedModel([call]);
  mcp.callTool.mockImplementation(async (_hub: string, name: string, args: Record<string, unknown>) => model(name, args));
  return askAssistant("acc1", [{ role: "user", content: "start a tender called Water utility tariff review with a budget of 12000" }]);
};

const savedTexts = () => Object.values(loadDraft(stepDraftKey("s1", ""))).map((given) => given.text);

describe("the assistant opens a step's form with the answers from the conversation", () => {
  it("offers the form tool beside the agency reads", async () => {
    const model = scriptedModel([]);
    mcp.callTool.mockImplementation(async (_hub: string, name: string, args: Record<string, unknown>) => model(name, args));
    await askAssistant("acc1", [{ role: "user", content: "hello" }]);
    const chat = mcp.callTool.mock.calls.find(([, name]) => name === "ai_chat_account");
    const offered = (chat?.[2] as { tools: { name: string }[] }).tools.map((tool) => tool.name);
    expect(offered).toContain("assistant_show_step_form");
  });

  it("keeps the answers as the step page's own draft, so the page opens filled", async () => {
    await answerTo(showForm({ step_id: "s1", answers: { "Tender name": "Water utility tariff review", Budget: "12000" } }));
    expect(savedTexts()).toEqual(["Water utility tariff review", "12000"]);
  });

  it("returns a form card naming the form and the answers given", async () => {
    const answer = await answerTo(showForm({ step_id: "s1", answers: { "Tender name": "Water utility tariff review" } }));
    expect(answer.forms).toEqual([{ stepId: "s1", orderId: "", title: "Tender form", answers: [{ prompt: "Tender name", answer: "Water utility tariff review" }] }]);
  });

  it("opens a form with no answers when none were given", async () => {
    const answer = await answerTo(showForm({ step_id: "s1" }));
    expect(answer.forms).toEqual([expect.objectContaining({ stepId: "s1", answers: [] })]);
    expect(savedTexts()).toEqual([]);
  });

  it("opens no form for a step that is not open for the person", async () => {
    const answer = await answerTo(showForm({ step_id: "nope", answers: {} }));
    expect(answer.forms ?? []).toEqual([]);
    expect(answer.text).toContain("not open");
  });

  it("opens no form and saves nothing when an answer names a question the form does not have", async () => {
    const answer = await answerTo(showForm({ step_id: "s1", answers: { Colour: "red" } }));
    expect(answer.forms ?? []).toEqual([]);
    expect(savedTexts()).toEqual([]);
    expect(answer.text).toContain("Colour");
  });
});

function Where() {
  const here = useLocation();
  return <p>{here.pathname + here.search}</p>;
}

const offer = { stepId: "s1", orderId: "", title: "Tender form", answers: [{ prompt: "Tender name", answer: "Water utility tariff review" }] };

const page = (client: AssistantClient) =>
  render(
    <MemoryRouter initialEntries={["/a/advisory/chat/assistant"]}>
      <Routes>
        <Route path={routes.assistant.pattern} element={<AssistantPage client={client} />} />
        <Route path="*" element={<Where />} />
      </Routes>
    </MemoryRouter>,
  );

describe("the chat shows the form as a card", () => {
  it("names the form, lists the answers filled in and opens the step page", async () => {
    page({ model: async () => "acc1", ask: async () => ({ text: "Here is the form.", lists: [], forms: [offer] }) });
    await userEvent.type(await screen.findByRole("textbox"), "start a tender");
    await userEvent.click(screen.getByRole("button", { name: "Send" }));
    expect(await screen.findByText("Tender form")).toBeInTheDocument();
    expect(screen.getByText("Tender name")).toBeInTheDocument();
    expect(screen.getByText("Water utility tariff review")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Open the form" }));
    expect(await screen.findByText("/a/advisory/steps/s1")).toBeInTheDocument();
  });

  it("opens a step that waits on its run with that run's order", async () => {
    page({ model: async () => "acc1", ask: async () => ({ text: "Here.", lists: [], forms: [{ ...offer, orderId: "o9" }] }) });
    await userEvent.type(await screen.findByRole("textbox"), "go on");
    await userEvent.click(screen.getByRole("button", { name: "Send" }));
    await userEvent.click(await screen.findByRole("button", { name: "Open the form" }));
    expect(await screen.findByText("/a/advisory/steps/s1?order=o9")).toBeInTheDocument();
  });
});
