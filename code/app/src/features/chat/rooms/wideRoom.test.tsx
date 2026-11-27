import { render, screen, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { forgetOpenAgency, openAgency } from "../../../shared/wakala/openAgency";
import { routes } from "../../../app/routes";
import type { ChatClient } from "../api";
import type { RoomsClient } from "./api";
import { RoomThreadPage } from "./RoomThreadPage";
import { forgetWidth, setWide } from "../../inbox/fakeWidth";

beforeEach(() => openAgency("farmers"));

afterEach(() => {
  forgetWidth();
  forgetOpenAgency();
});

const threadOf = (id: string, label: string) => ({ id, label, audience: "group", requestedBy: "", declined: false, unread: 0, lastMessageAt: "", preview: "", leader: false, questionRoom: false, takesQuestions: false });

const rooms = {
  subject: async () => "me",
  roomName: async () => "Siaya farmers",
  listThreads: async () => [threadOf("t1", "General"), threadOf("t2", "Urea")],
  listMessages: async () => [{ id: "m1", author: "Baraka", agent: false, mine: false, body: "Seed prices are up", at: "2026-11-27T09:30:00Z", kind: "", targetId: "" }],
  post: async () => undefined,
  markRead: async () => undefined,
  startThread: async () => "t3",
} as unknown as RoomsClient;

const chat = {
  listRooms: async () => [
    { id: "r1", name: "Siaya farmers", threadId: "t1", threadName: "General", unread: 0 },
    { id: "r2", name: "Suppliers", threadId: "t5", threadName: "General", unread: 0 },
  ],
} as unknown as ChatClient;

const show = () =>
  render(
    <MemoryRouter initialEntries={["/a/farmers/chat/r1/t1"]}>
      <Routes>
        <Route path={routes.roomThread.pattern} element={<RoomThreadPage client={rooms} chatClient={chat} heading="thread" />} />
      </Routes>
    </MemoryRouter>,
  );

describe("an opened room on a wide window", () => {
  beforeEach(() => setWide(true));

  it("keeps the room list on the left with the open room marked", async () => {
    show();
    const list = await screen.findByRole("region", { name: "Chat" });
    expect(within(list).getByRole("button", { name: /Siaya farmers/ })).toHaveAttribute("aria-pressed", "true");
    expect(within(list).getByRole("button", { name: /Suppliers/ })).toHaveAttribute("aria-pressed", "false");
  });

  it("lists the room's threads beside the messages and the message box", async () => {
    show();
    const threads = await screen.findByRole("region", { name: "Threads" });
    expect(within(threads).getByRole("button", { name: /Urea/ })).toBeInTheDocument();
    expect(within(threads).getByRole("button", { name: "Start a thread" })).toBeInTheDocument();
    const conversation = await screen.findByRole("region", { name: "Messages" });
    expect(await within(conversation).findByText("Seed prices are up")).toBeInTheDocument();
    expect(within(conversation).getByRole("textbox", { name: "Write to Siaya farmers" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Threads · 2/ })).toBeNull();
  });

  it("draws the list and the room as the two panes of one frame", async () => {
    show();
    const list = await screen.findByRole("region", { name: "Chat" });
    expect(list.closest(".wf-panes")).not.toBeNull();
    expect(screen.getByRole("region", { name: "Messages" }).closest(".wf-main")).not.toBeNull();
  });
});

describe("an opened room on a phone", () => {
  beforeEach(() => setWide(false));

  it("stays a single column with the collapsible thread card and no frame", async () => {
    show();
    await screen.findByRole("button", { name: /Threads/ });
    expect(document.querySelector(".wf")).toBeNull();
    expect(screen.queryByRole("region", { name: "Chat" })).toBeNull();
  });
});
