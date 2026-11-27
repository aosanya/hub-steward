import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { useAssistantWords } from "../assistant/assistantWords";
import { joinGroupWorkflow } from "../../app/home/workflowScreens";
import { unreadLabel } from "./unread";
import "./unread.css";
import { mcpChatClient, type ChatClient, type Room } from "./api";
import { stampOf } from "./stamp";
import { useLoad } from "../../features/forms/useLoad";
import { Button } from "../../shared/ui/Button";
import { EmptyCard, LoadFailed, LoadingLine } from "../../shared/ui/LoadState";
import { ListRow, Rows } from "../../shared/ui/ListRow";
import { routes } from "../../app/routes";

type Props = { client?: ChatClient; openRoomId?: string; refreshKey?: number };

export function ChatList({ client = mcpChatClient, openRoomId, refreshKey = 0 }: Props) {
  const navigate = useNavigate();
  const assistant = useAssistantWords(null);
  const [attempt, setAttempt] = useState(0);
  const rooms = useLoad(() => client.listRooms(), `rooms:${attempt}:${refreshKey}`, undefined, "rooms");
  const empty = rooms.state === "ready" && rooms.data.length === 0;
  const join = <Button onClick={() => navigate(routes.join.path())}>{joinGroupWorkflow}</Button>;
  return (
    <>
      <Rows>
        <ListRow title={assistant.name} lead className="room" meta={assistant.ask} end={<span aria-hidden="true">›</span>} onClick={() => navigate(routes.assistant.path())} />
        {rooms.state === "ready"
          ? rooms.data.map((room) => (
              <ListRow
                key={`${room.id}-${room.threadId}`}
                title={room.name}
                lead
                className="room"
                pressed={openRoomId === undefined ? undefined : room.id === openRoomId}
                meta={room.preview || room.threadName || "No messages yet"}
                end={<RoomEnd room={room} />}
                onClick={() => navigate(room.threadId === "" ? routes.roomThreads.path({ roomId: room.id }) : routes.roomThread.path({ roomId: room.id, threadId: room.threadId }))}
              />
            ))
          : null}
      </Rows>
      {rooms.state === "loading" ? <LoadingLine words="Loading Chat" /> : null}
      {rooms.state === "error" ? <LoadFailed words="Chat could not be loaded." onRetry={() => setAttempt(attempt + 1)} /> : null}
      {empty ? <EmptyCard words="No rooms yet.">{join}</EmptyCard> : rooms.state === "loading" ? null : join}
    </>
  );
}

function RoomEnd({ room }: { room: Room }) {
  const label = unreadLabel(room.unread);
  const stamp = stampOf(room.lastAt);
  return (
    <>
      {stamp ? <span>{stamp}</span> : null}
      {label ? <span className="unread-num" aria-label={`${label} unread`}>{label}</span> : stamp ? null : <span aria-hidden="true">›</span>}
    </>
  );
}
