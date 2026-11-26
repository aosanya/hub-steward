import { wakalaFetch } from "../../entry/api";
import { callTool } from "../../../shared/wakala/mcp";
import { openAgencyId } from "../../../shared/wakala/openAgency";

export type ReachTag = { id: string; name: string };

export type BacklogReach = { tags: string[]; addable: ReachTag[] };

export const addReachTagTool = "taskmanager_backlog_tag_add";

const reachTagsPath = (backlogId: string) =>
  `/instances/${encodeURIComponent(openAgencyId())}/backlogs/${encodeURIComponent(backlogId)}/reach-tags`;

const namedOf = (raw: unknown): ReachTag[] =>
  (Array.isArray(raw) ? raw : [])
    .map((one: any) => ({ id: typeof one?.id === "string" ? one.id : "", name: typeof one?.name === "string" ? one.name : "" }))
    .filter((one) => one.id !== "" && one.name !== "");

export const readReachTags = async (backlogId: string): Promise<BacklogReach | undefined> => {
  try {
    const res = await wakalaFetch(reachTagsPath(backlogId), { method: "GET" });
    if (!res.ok) return undefined;
    const body = await res.json();
    return { tags: namedOf(body?.tags).map((tag) => tag.name), addable: namedOf(body?.addable) };
  } catch {
    return undefined;
  }
};

export const addReachTag = async (backlogId: string, tagId: string) => {
  await callTool("", addReachTagTool, { backlogID: backlogId, tag: tagId });
};
