import { render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { forgetOpenAgency, openAgency } from "../../shared/wakala/openAgency";
import { routes } from "../../app/routes";
import { AssistantPage } from "./AssistantPage";
import { agencyReadTools, toolInfo } from "./agencyFixtures";
import { offeredNames, type AssistantClient } from "./api";

const mcp = vi.hoisted(() => ({ callTool: vi.fn(), listTools: vi.fn() }));

vi.mock("../../shared/wakala/mcp", () => ({ callTool: mcp.callTool, listTools: mcp.listTools, McpError: class extends Error {} }));

const client: AssistantClient = { model: async () => "acc1", ask: async () => ({ text: "ok", lists: [] }) };

const show = () =>
  render(
    <MemoryRouter initialEntries={["/a/advisory/chat/assistant"]}>
      <Routes>
        <Route path={routes.assistant.pattern} element={<AssistantPage client={client} />} />
      </Routes>
    </MemoryRouter>,
  );

beforeEach(() => {
  openAgency("advisory");
  mcp.listTools.mockReset();
  window.localStorage.removeItem("hub.language");
});

afterEach(() => {
  forgetOpenAgency();
  window.localStorage.removeItem("hub.language");
});

describe("the words of the assistant page", () => {
  it("name the assistant plainly and invite records and steps for a person seated in an agency", async () => {
    mcp.listTools.mockResolvedValue([...offeredNames, ...agencyReadTools].map(toolInfo));
    show();
    expect(await screen.findByRole("textbox", { name: "Ask about your records or steps" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Assistant" })).toBeInTheDocument();
    expect(screen.queryByText("Hub Steward")).toBeNull();
  });

  it("keep the board words for the hub's own issue assistant", async () => {
    mcp.listTools.mockResolvedValue(offeredNames.map(toolInfo));
    show();
    expect(await screen.findByRole("textbox", { name: "Ask about the backlogs" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Hub Steward" })).toBeInTheDocument();
  });

  it("read in the person's language", async () => {
    window.localStorage.setItem("hub.language", "hu");
    mcp.listTools.mockResolvedValue([...offeredNames, ...agencyReadTools].map(toolInfo));
    show();
    expect(await screen.findByRole("textbox", { name: "Kérdezzen a nyilvántartásairól vagy a lépéseiről" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Asszisztens" })).toBeInTheDocument();
  });
});
