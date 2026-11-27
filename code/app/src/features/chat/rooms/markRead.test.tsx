import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { forgetOpenAgency, openAgency } from "../../../shared/wakala/openAgency";
import { routes } from "../../../app/routes";
import type { ChatClient, Room } from "../api";
import type { RoomMessage, RoomThread, RoomsClient } from "./api";
import { RoomThreadPage } from "./RoomThreadPage";
import { forgetWidth, setWide } from "../../inbox/fakeWidth";

beforeEach(() => openAgency("farmers"));

afterEach(() => {
  forgetWidth();
  forgetOpenAgency();
});

const thread = (over: Partial<RoomThread> = {}): RoomThread => ({
  id: "t1",
  label: "General",
  audience: "group",
  requestedBy: "",
  askerName: "",
  questionRoom: false,
  takesQuestions: false,
  leader: false,
  declined: false,
  unread: 0,
  lastMessageAt: "",
  preview: "",
  ...over,
});

const message = (id: string, body: string): RoomMessage => ({ id, author: "Baraka", agent: false, mine: false, body, at: "2026-11-27T09:30:00Z", kind: "", targetId: "" });

const clientWith = (over: Partial<RoomsClient> = {}): RoomsClient => ({
  subject: vi.fn().mockResolvedValue("u1"),
  roomName: vi.fn().mockResolvedValue("Siaya farmers"),
  listThreads: vi.fn().mockResolvedValue([thread()]),
  listMessages: vi.fn().mockResolvedValue([message("m1", "Seed prices are up")]),
  post: vi.fn().mockResolvedValue(undefined),
  markRead: vi.fn().mockResolvedValue(undefined),
  startThread: vi.fn().mockResolvedValue("t2"),
  getOrder: vi.fn(),
  answerRevision: vi.fn(),
  getAsk: vi.fn().mockResolvedValue(null),
  setQuestionRoom: vi.fn().mockResolvedValue(undefined),
  ...over,
});

const room = (unread: number): Room => ({ id: "r1", name: "Siaya farmers", threadId: "t1", threadName: "General", unread });

const chatWith = (...counts: number[]): ChatClient => {
  const listRooms = vi.fn();
  counts.forEach((count, i) => (i === counts.length - 1 ? listRooms.mockResolvedValue([room(count)]) : listRooms.mockResolvedValueOnce([room(count)])));
  return { listRooms, listMessages: vi.fn(), getAsk: vi.fn(), answerAsk: vi.fn() };
};

const heldMarkRead = () => {
  let release: () => void = () => undefined;
  const markRead = vi.fn(() => new Promise<void>((resolve) => (release = resolve)));
  return { markRead, release: () => release() };
};

const show = (client: RoomsClient, chatClient: ChatClient = chatWith(0)) =>
  render(
    <MemoryRouter initialEntries={["/a/farmers/chat/r1/t1"]}>
      <Routes>
        <Route path={routes.roomThread.pattern} element={<RoomThreadPage client={client} chatClient={chatClient} heading="thread" />} />
      </Routes>
    </MemoryRouter>,
  );

describe("reading a thread marks it read", () => {
  beforeEach(() => setWide(false));

  it("marks the open thread read once its messages are shown", async () => {
    const client = clientWith();
    show(client);
    expect(await screen.findByText("Seed prices are up")).toBeInTheDocument();
    await waitFor(() => expect(client.markRead).toHaveBeenCalledWith("r1", "t1"));
    expect(client.markRead).toHaveBeenCalledTimes(1);
  });

  it("does not mark it read before the messages have loaded", async () => {
    let release: (messages: RoomMessage[]) => void = () => undefined;
    const client = clientWith({ listMessages: vi.fn(() => new Promise<RoomMessage[]>((resolve) => (release = resolve))) });
    show(client);
    await screen.findByRole("textbox", { name: "Write to Siaya farmers" });
    expect(client.markRead).not.toHaveBeenCalled();
    release([message("m1", "Seed prices are up")]);
    await waitFor(() => expect(client.markRead).toHaveBeenCalledTimes(1));
  });

  it("marks it read again when a message arrives while it is open", async () => {
    const listMessages = vi.fn().mockResolvedValueOnce([message("m1", "Seed prices are up")]).mockResolvedValue([message("m1", "Seed prices are up"), message("m2", "Delivery is on Friday")]);
    const client = clientWith({ listMessages });
    show(client);
    await screen.findByText("Seed prices are up");
    await waitFor(() => expect(client.markRead).toHaveBeenCalledTimes(1));
    await userEvent.type(screen.getByRole("textbox", { name: "Write to Siaya farmers" }), "Thanks{Enter}");
    expect(await screen.findByText("Delivery is on Friday")).toBeInTheDocument();
    await waitFor(() => expect(client.markRead).toHaveBeenCalledTimes(2));
    expect(client.markRead).toHaveBeenLastCalledWith("r1", "t1");
  });

  it("still shows the messages when marking read is refused", async () => {
    const client = clientWith({ markRead: vi.fn().mockRejectedValue(new Error("no")) });
    show(client);
    expect(await screen.findByText("Seed prices are up")).toBeInTheDocument();
    await waitFor(() => expect(client.markRead).toHaveBeenCalled());
    expect(screen.queryByText("The room could not be loaded.")).toBeNull();
  });
});

describe("the counts fall once the thread is read", () => {
  beforeEach(() => setWide(true));

  it("takes the unread count off the room row in the Chat list", async () => {
    const held = heldMarkRead();
    show(clientWith({ markRead: held.markRead }), chatWith(2, 0));
    const list = await screen.findByRole("region", { name: "Chat" });
    expect(await within(list).findByLabelText("2 unread")).toBeInTheDocument();
    held.release();
    await waitFor(() => expect(within(list).queryByLabelText("2 unread")).toBeNull());
    expect(within(list).getByRole("button", { name: /Siaya farmers/ })).toBeInTheDocument();
  });

  it("takes the unread count off the thread row", async () => {
    const listThreads = vi.fn().mockResolvedValueOnce([thread({ unread: 2 })]).mockResolvedValue([thread({ unread: 0 })]);
    const held = heldMarkRead();
    show(clientWith({ listThreads, markRead: held.markRead }));
    const threads = await screen.findByRole("region", { name: "Threads" });
    expect(await within(threads).findByText("2")).toBeInTheDocument();
    held.release();
    await waitFor(() => expect(within(threads).queryByText("2")).toBeNull());
  });

  it("keeps the rows on screen while the list reloads", async () => {
    let release: (rooms: Room[]) => void = () => undefined;
    const listRooms = vi.fn().mockResolvedValueOnce([room(2)]).mockImplementation(() => new Promise<Room[]>((resolve) => (release = resolve)));
    show(clientWith(), { listRooms, listMessages: vi.fn(), getAsk: vi.fn(), answerAsk: vi.fn() });
    const list = await screen.findByRole("region", { name: "Chat" });
    await within(list).findByLabelText("2 unread");
    await waitFor(() => expect(listRooms).toHaveBeenCalledTimes(2));
    expect(within(list).getByRole("button", { name: /Siaya farmers/ })).toBeInTheDocument();
    expect(within(list).queryByText("Loading Chat")).toBeNull();
    release([room(0)]);
    await waitFor(() => expect(within(list).queryByLabelText("2 unread")).toBeNull());
  });
});
