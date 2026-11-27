import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { forgetOpenAgency, openAgency } from "../../../shared/wakala/openAgency";
import { routes } from "../../../app/routes";
import type { ChatClient } from "../api";
import type { RoomThread, RoomsClient } from "./api";
import { RoomThreadPage } from "./RoomThreadPage";
import { forgetWidth, setWide } from "../../inbox/fakeWidth";

beforeEach(() => {
  openAgency("farmers");
  setWide(true);
});

afterEach(() => {
  forgetWidth();
  forgetOpenAgency();
});

const thread = (over: Partial<RoomThread>): RoomThread => ({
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

const started = thread({ id: "t2", label: "Water tariff review", audience: "leads", requestedBy: "u1" });

const clientWith = (): RoomsClient => {
  let begun = false;
  return {
    subject: vi.fn().mockResolvedValue("u1"),
    roomName: vi.fn().mockResolvedValue("Tender room"),
    listThreads: vi.fn(async () => (begun ? [thread({}), started] : [thread({})])),
    listMessages: vi.fn().mockResolvedValue([]),
    post: vi.fn().mockResolvedValue(undefined),
    markRead: vi.fn(() => new Promise<void>(() => undefined)),
    startThread: vi.fn(async () => {
      begun = true;
      return "t2";
    }),
    getOrder: vi.fn(),
    answerRevision: vi.fn(),
    getAsk: vi.fn().mockResolvedValue(null),
    setQuestionRoom: vi.fn().mockResolvedValue(undefined),
  };
};

const chat: ChatClient = { listRooms: vi.fn().mockResolvedValue([]), listMessages: vi.fn(), getAsk: vi.fn(), answerAsk: vi.fn() };

const startOne = async (client: RoomsClient) => {
  render(
    <MemoryRouter initialEntries={["/a/farmers/chat/r1/t1"]}>
      <Routes>
        <Route path={routes.roomThread.pattern} element={<RoomThreadPage client={client} chatClient={chat} heading="thread" />} />
      </Routes>
    </MemoryRouter>,
  );
  const threads = await screen.findByRole("region", { name: "Threads" });
  await userEvent.click(await within(threads).findByRole("button", { name: "Start a thread" }));
  await userEvent.type(screen.getByLabelText("What is the thread about?"), "Water tariff review");
  await userEvent.click(screen.getByRole("button", { name: "Start" }));
};

describe("right after a thread is started", () => {
  it("lists the new thread beside General without a reload", async () => {
    await startOne(clientWith());
    const threads = screen.getByRole("region", { name: "Threads" });
    expect(await within(threads).findByRole("button", { name: /Water tariff review/ })).toBeInTheDocument();
    expect(within(threads).getByRole("button", { name: /General/ })).toBeInTheDocument();
  });

  it("shows the new thread's title in the pane", async () => {
    await startOne(clientWith());
    const conversation = screen.getByRole("region", { name: "Messages" });
    expect(await within(conversation).findByText("Water tariff review", { selector: "header" })).toBeInTheDocument();
  });

  it("says a thread only the leaders can see is leaders only", async () => {
    await startOne(clientWith());
    expect(await screen.findByText("Leaders only · members cannot see this yet")).toBeInTheDocument();
  });

  it("closes the form and empties it", async () => {
    await startOne(clientWith());
    const threads = screen.getByRole("region", { name: "Threads" });
    expect(await within(threads).findByRole("button", { name: "Start a thread" })).toBeInTheDocument();
    expect(screen.queryByLabelText("What is the thread about?")).toBeNull();
  });
});
