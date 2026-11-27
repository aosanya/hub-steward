import { render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { forgetOpenAgency, openAgency } from "../../shared/wakala/openAgency";
import { agencyReadTools, toolInfo } from "../assistant/agencyFixtures";
import { offeredNames } from "../assistant/api";
import { ChatList } from "./ChatList";
import type { ChatClient } from "./api";

const mcp = vi.hoisted(() => ({ callTool: vi.fn(), listTools: vi.fn() }));

vi.mock("../../shared/wakala/mcp", () => ({ callTool: mcp.callTool, listTools: mcp.listTools, McpError: class extends Error {} }));

const client: ChatClient = {
  listRooms: vi.fn().mockResolvedValue([{ id: "s1", name: "Kisumu Agro Supplies", threadId: "t1", threadName: "Suppliers", unread: 0 }]),
  listMessages: vi.fn().mockResolvedValue([]),
  getAsk: vi.fn(),
  answerAsk: vi.fn(),
};

const show = () =>
  render(
    <MemoryRouter initialEntries={["/chat"]}>
      <Routes>
        <Route path="/chat" element={<ChatList client={client} />} />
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

const assistantRow = (container: HTMLElement) => container.querySelector("button.row.room") as HTMLElement;

describe("the assistant row of the chat list", () => {
  it("is plainly named and invites records and steps for a person seated in an agency", async () => {
    mcp.listTools.mockResolvedValue([...offeredNames, ...agencyReadTools].map(toolInfo));
    const { container } = show();
    await screen.findByText("Ask about your records or steps");
    expect(assistantRow(container)).toHaveTextContent("Assistant");
    expect(assistantRow(container)).not.toHaveTextContent("Hub Steward");
    expect(assistantRow(container)).not.toHaveTextContent("backlogs");
  });

  it("keeps the board words for the hub's own issue assistant", async () => {
    mcp.listTools.mockResolvedValue(offeredNames.map(toolInfo));
    const { container } = show();
    await screen.findByText("Kisumu Agro Supplies");
    expect(assistantRow(container)).toHaveTextContent("Hub Steward");
    expect(assistantRow(container)).toHaveTextContent("Ask about the backlogs");
  });

  it("reads in the person's language", async () => {
    window.localStorage.setItem("hub.language", "sw");
    mcp.listTools.mockResolvedValue([...offeredNames, ...agencyReadTools].map(toolInfo));
    const { container } = show();
    await screen.findByText("Uliza kuhusu rekodi au hatua zako");
    expect(assistantRow(container)).toHaveTextContent("Msaidizi");
  });
});
