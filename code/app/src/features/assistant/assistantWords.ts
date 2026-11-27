import type { ChatAbout } from "../../app/chatAbout";
import { useLanguage } from "../../shared/language/language";
import { listTools } from "../../shared/wakala/mcp";
import { useLoad } from "../forms/useLoad";
import { inAgency } from "./agencyReads";

export const assistantName = "Hub Steward";

export const askPlaceholder = "Ask about the backlogs";

const inAgencyNow = async () => inAgency(await listTools());

export const useAssistantWords = (about: ChatAbout | null) => {
  const { words } = useLanguage();
  const tools = useLoad(inAgencyNow, "assistant/in-agency");
  const agency = about === null && tools.state === "ready" && tools.data;
  return agency ? { name: words.assistantAgencyName, ask: words.assistantAgencyAsk } : { name: assistantName, ask: askPlaceholder };
};
