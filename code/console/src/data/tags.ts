import { reasonOf, rest } from "../wakala/rest";

export type CountedTag = { id: string; name: string; system: boolean; groups: number; rows: number; backlogs: number };

type Item = Record<string, unknown>;

const isItem = (value: unknown): value is Item => typeof value === "object" && value !== null && !Array.isArray(value);

const countOf = (item: Item, key: string) => (Number.isInteger(item[key]) ? (item[key] as number) : 0);

const countedTagOf = (item: Item): CountedTag => ({
  id: typeof item.id === "string" ? item.id : "",
  name: typeof item.name === "string" ? item.name : "",
  system: item.system === true,
  groups: countOf(item, "groups"),
  rows: countOf(item, "rows"),
  backlogs: countOf(item, "backlogs"),
});

export const listCountedTags = async (hubId: string): Promise<CountedTag[]> => {
  const reply = await rest("GET", `/instances/${encodeURIComponent(hubId)}/tags?counts=true`);
  if (!reply.ok) throw new Error(reasonOf(reply, `tags: ${reply.status}`));
  const items: unknown[] = Array.isArray(reply.data?.items) ? reply.data.items : [];
  return items.filter(isItem).map(countedTagOf);
};
