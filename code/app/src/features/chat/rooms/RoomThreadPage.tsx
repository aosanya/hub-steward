import { useEffect, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { useLanguage } from "../../../shared/language/language";
import { useLoad } from "../../../features/forms/useLoad";
import { chatListPath, routes } from "../../../app/routes";
import { Card } from "../../../shared/ui/Card";
import { Chip } from "../../../shared/ui/Chip";
import { LoadFailed } from "../../../shared/ui/LoadState";
import { Shell } from "../../../app/Shell";
import { PaneFrame } from "../../../shared/ui/PaneFrame";
import { useWide } from "../../../shared/ui/useWide";
import { ChatList } from "../ChatList";
import { mcpChatClient, type ChatClient } from "../api";
import { generalOf, mcpRoomsClient, type RoomMessage, type RoomsClient } from "./api";
import { BacklogSummariesLoader } from "../../backlogs";
import { askPath } from "./cards";
import { Composer } from "./Composer";
import { questionWords, StartThread } from "./StartThread";
import { ThreadRows } from "./ThreadRows";
import { QuestionRoomSwitch } from "./QuestionRoomSwitch";
import { Timeline } from "./Timeline";
import "./rooms.css";
import "./roomPanes.css";

type Heading = "room" | "thread";

type Props = { client?: RoomsClient; chatClient?: ChatClient; heading?: Heading };

function useMessages(client: RoomsClient, roomId: string, threadId: string) {
  const [loaded, setLoaded] = useState<{ roomId: string; threadId: string; messages: RoomMessage[] } | null>(null);
  const [failed, setFailed] = useState(false);
  const [round, setRound] = useState(0);
  useEffect(() => {
    let live = true;
    client.listMessages(roomId, threadId).then(
      (found) => live && (setLoaded({ roomId, threadId, messages: found }), setFailed(false)),
      () => live && setFailed(true),
    );
    return () => {
      live = false;
    };
  }, [roomId, threadId, round]);
  const messages = loaded?.roomId === roomId && loaded.threadId === threadId ? loaded.messages : null;
  return { messages, failed, reload: () => setRound((n) => n + 1) };
}

export function RoomThreadPage({ client = mcpRoomsClient, chatClient = mcpChatClient, heading = "room" }: Props) {
  const wide = useWide();
  const { roomId = "", threadId = "" } = useParams();
  const navigate = useNavigate();
  const { words } = useLanguage();
  const { messages, failed, reload } = useMessages(client, roomId, threadId);
  const [listRound, setListRound] = useState(0);
  const threads = useLoad(() => client.listThreads(roomId), `threads/${roomId}/${listRound}`, undefined, roomId);
  const newestMessage = messages?.[messages.length - 1]?.id ?? "";
  const shownMessages = messages?.length ?? -1;
  useEffect(() => {
    if (messages === null) return;
    let live = true;
    client.markRead(roomId, threadId).then(
      () => live && setListRound((n) => n + 1),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [roomId, threadId, shownMessages, newestMessage]);
  const roomName = useLoad(() => client.roomName(roomId), `name/${roomId}`);
  const subject = useLoad(async () => client.subject(), "subject");
  const list = threads.state === "ready" ? threads.data : [];
  const thread = list.find((t) => t.id === threadId);
  const room = roomName.state === "ready" ? roomName.data : "";
  const label = thread?.label ?? "";
  const leader = list.some((t) => t.leader);
  const ownQuestion = thread?.audience === "leads" && thread.questionRoom && !leader;
  const memberAsking = !leader && list.some((t) => t.questionRoom);
  const roomFirst = !ownQuestion && (heading === "room" || (thread !== undefined && thread === generalOf(list)));
  const title = roomFirst ? room : label;
  const sub = roomFirst ? label : room;
  const me = subject.state === "ready" ? subject.data : "";
  const openAsk = thread?.audience === "group" && thread.questionRoom;
  const [switched, setSwitched] = useState<boolean | null>(null);
  const takesQuestions = switched ?? list.some((t) => t.takesQuestions);
  const setTakesQuestions = (on: boolean) => setSwitched(on);
  const send = async (body: string) => {
    await client.post(roomId, threadId, body);
    reload();
  };
  const open = (id: string) => navigate(routes.roomThread.path({ roomId, threadId: id }));
  const startHere = async (label: string) => {
    const id = await client.startThread(roomId, label);
    setListRound((n) => n + 1);
    open(id);
  };
  const rows = <ThreadRows threads={list} subject={me} onOpen={open} />;
  const start =
    memberAsking && openAsk ? null : (
      <div className="rm-start">
        <StartThread bare words={memberAsking ? questionWords : undefined} onStart={startHere} />
      </div>
    );
  const chip = sub ? (
    <div>
      <Chip>{sub}</Chip>
    </div>
  ) : null;
  const conversation = (
    <>
      {thread?.audience === "leads" ? <p className="rm-note">{thread.questionRoom ? "Only you and the room's leaders read this question." : leader && takesQuestions ? words.questionReadersLeader : "Leaders only · members cannot see this yet"}</p> : null}
      {leader ? <QuestionRoomSwitch on={takesQuestions} onChange={async (on) => { await client.setQuestionRoom(roomId, on); setTakesQuestions(on); }} /> : null}
      {failed ? <LoadFailed words="The room could not be loaded." /> : null}
      {messages ? (
        <BacklogSummariesLoader kinds={messages.map((m) => m.kind)}>
          <Timeline messages={messages} threadLabel={label} client={client} openAsk={(askId) => navigate(askPath(roomId, threadId, askId))} />
        </BacklogSummariesLoader>
      ) : null}
      {openAsk ? (
        <div className="rm-start">
          <p className="rm-note">This room takes questions. Only you and the room's leaders read yours.</p>
          <StartThread bare words={questionWords} onStart={startHere} />
        </div>
      ) : thread?.declined ? (
        <p className="rm-note">This request was declined. You can read it, not write in it.</p>
      ) : (
        <Composer placeholder={ownQuestion ? words.writeYourQuestion : `Write to ${room || "the room"}`} onSend={send} />
      )}
    </>
  );
  if (wide) {
    const main = (
      <div className="rm-room">
        <section className="rm-threads" aria-label="Threads">
          {threads.state === "ready" && list.length > 0 ? rows : null}
          {threads.state === "ready" ? start : null}
        </section>
        <section className="rm-conv" aria-label="Messages">
          <header className="wf-head">{title}</header>
          <div className="wf-content rm-conv-body">
            {chip}
            {conversation}
          </div>
        </section>
      </div>
    );
    return (
      <Shell title="Chat">
        <PaneFrame label="Chat" list={<ChatList client={chatClient} openRoomId={roomId} refreshKey={listRound} />} main={main} strip={false} />
      </Shell>
    );
  }
  return (
    <Shell title={title || "Chat"} backLabel="Chat" tabless onBack={() => navigate(chatListPath())}>
      {chip}
      {threads.state === "ready" && list.length > 0 ? (
        <Card title={`Threads · ${list.length}`} collapsible flush>
          {rows}
          {start}
        </Card>
      ) : null}
      {conversation}
    </Shell>
  );
}
