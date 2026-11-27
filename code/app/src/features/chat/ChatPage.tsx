import { mcpChatClient, type ChatClient } from "./api";
import { Shell } from "../../app/Shell";
import { PaneFrame } from "../../shared/ui/PaneFrame";
import { useWide } from "../../shared/ui/useWide";
import { ChatList } from "./ChatList";

export function ChatPage({ client = mcpChatClient }: { client?: ChatClient }) {
  const wide = useWide();
  const list = <ChatList client={client} />;
  return <Shell title="Chat">{wide ? <PaneFrame label="Chat" list={list} strip={false} /> : list}</Shell>;
}
