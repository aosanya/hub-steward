import { afterEach, describe, expect, it, vi } from "vitest";
import { listCountedTags } from "./tags";

const reply = (status: number, data: unknown) => ({ ok: status >= 200 && status < 300, status, json: async () => data });

const stubFetch = (answer: ReturnType<typeof reply>) => {
  const fetchMock = vi.fn(async () => answer);
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
};

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("listCountedTags", () => {
  it("reads GET tags with counts of the hub with the session cookie and returns each tag with its group, row and backlog counts", async () => {
    const fetchMock = stubFetch(
      reply(200, {
        items: [
          { id: "t0", instance_id: "siaya", name: "all", system: true, groups: 2, rows: 0, backlogs: 0 },
          { id: "t1", instance_id: "siaya", name: "siaya", system: false, groups: 1, rows: 31, backlogs: 2 },
        ],
      }),
    );

    expect(await listCountedTags("siaya")).toEqual([
      { id: "t0", name: "all", system: true, groups: 2, rows: 0, backlogs: 0 },
      { id: "t1", name: "siaya", system: false, groups: 1, rows: 31, backlogs: 2 },
    ]);
    expect(fetchMock).toHaveBeenCalledWith(
      "https://wakala.test/instances/siaya/tags?counts=true",
      expect.objectContaining({ method: "GET", credentials: "include" }),
    );
  });

  it("reads a tag nothing carries, or a count that is missing, as zero", async () => {
    stubFetch(reply(200, { items: [{ id: "t2", name: "pilot", groups: 0 }] }));

    expect(await listCountedTags("siaya")).toEqual([{ id: "t2", name: "pilot", system: false, groups: 0, rows: 0, backlogs: 0 }]);
  });

  it("reads a reply with no items as no tag", async () => {
    stubFetch(reply(200, {}));

    expect(await listCountedTags("siaya")).toEqual([]);
  });

  it("throws the refusal the route gives", async () => {
    stubFetch(reply(403, { error: "group.manage is needed to list tags" }));

    await expect(listCountedTags("siaya")).rejects.toThrow("group.manage is needed to list tags");
  });
});
