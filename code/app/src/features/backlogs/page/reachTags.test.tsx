import { act, cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { forgetOpenAgency, openAgency } from "../../../shared/wakala/openAgency";
import * as mcp from "../../../shared/wakala/mcp";
import type { BacklogManageClient } from "../manage";
import { issueOf, hubBacklogsOf } from "../shared/api";
import { tagsOf, withAllTags } from "../shared/tags";
import { BacklogPage } from "./BacklogPage";
import type { BacklogPageClient, BacklogPageData } from "./api";
import { backlogPagePath } from "./paths";

vi.mock("../../entry/api", () => ({ wakalaFetch: vi.fn() }));

const reply = (status: number, body: unknown = {}) => ({ ok: status >= 200 && status < 300, status, json: async () => body }) as Response;

const manager = () => ({ mayManage: vi.fn().mockResolvedValue(false) }) as unknown as BacklogManageClient;

const pageWith = (reach: BacklogPageData["reach"]): BacklogPageData => ({
  name: "Software",
  steps: [{ name: "To do", issues: 3 }],
  noStep: 0,
  access: { restricted: true, groups: [{ name: "Product owner", level: "Can edit" }] },
  reach,
});

const show = async (client: BacklogPageClient) => {
  await act(async () => {
    render(
      <MemoryRouter initialEntries={[backlogPagePath("software")]}>
        <Routes>
          <Route path="/a/:agencyId/backlogs/:backlogId/page" element={<BacklogPage client={client} manage={manager()} />} />
        </Routes>
      </MemoryRouter>,
    );
  });
};

const reachSection = async () => (await screen.findByRole("region", { name: "Reach tags" })) as HTMLElement;

beforeEach(() => openAgency("hub1"));

afterEach(() => {
  vi.restoreAllMocks();
  cleanup();
  forgetOpenAgency();
});

describe("the reach tags read from the hub", () => {
  it("asks the hub for the backlog's reach tags by name and the tags the person may add", async () => {
    const { wakalaFetch } = await import("../../entry/api");
    vi.mocked(wakalaFetch).mockResolvedValue(reply(200, { tags: [{ id: "t1", name: "emea" }], addable: [{ id: "t2", name: "apac" }] }));
    const { readReachTags } = await import("./reachTags");
    const read = await readReachTags("software");
    expect(vi.mocked(wakalaFetch).mock.calls.at(-1)![0]).toBe("/instances/hub1/backlogs/software/reach-tags");
    expect(read).toEqual({ tags: ["emea"], addable: [{ id: "t2", name: "apac" }] });
  });

  it("leaves the reach tags out when the hub refuses them", async () => {
    const { wakalaFetch } = await import("../../entry/api");
    vi.mocked(wakalaFetch).mockResolvedValue(reply(404));
    const { readReachTags } = await import("./reachTags");
    expect(await readReachTags("software")).toBeUndefined();
  });

  it("adds a reach tag with the hub's add tool, naming the backlog and the tag", async () => {
    const call = vi.spyOn(mcp, "callTool").mockResolvedValue({ id: "software" } as never);
    const { addReachTag } = await import("./reachTags");
    await addReachTag("software", "t2");
    expect(call).toHaveBeenCalledWith("", "taskmanager_backlog_tag_add", { backlogID: "software", tag: "t2" });
  });
});

describe("the reach tags on the backlog page", () => {
  it("names the reach tags in their own section, apart from the steps", async () => {
    await show({ page: async () => pageWith({ tags: ["emea", "apac"], addable: [] }) });
    const section = await reachSection();
    expect(within(section).getByText("emea")).toBeVisible();
    expect(within(section).getByText("apac")).toBeVisible();
    expect(within(section).queryByText("To do")).toBeNull();
  });

  it("says the backlog carries no reach tag when it carries none", async () => {
    await show({ page: async () => pageWith({ tags: [], addable: [] }) });
    expect(within(await reachSection()).getByText("This backlog carries no reach tag.")).toBeVisible();
  });

  it("leaves the section out when the reach tags could not be read", async () => {
    await show({ page: async () => pageWith(undefined) });
    await screen.findByText("Steps, in order");
    expect(screen.queryByRole("region", { name: "Reach tags" })).toBeNull();
  });

  it("offers a person with nothing to add, as without Can edit, no add action", async () => {
    await show({ page: async () => pageWith({ tags: ["emea"], addable: [] }), addReachTag: vi.fn() });
    await reachSection();
    expect(screen.queryByRole("button", { name: /^Add/ })).toBeNull();
  });

  it("lets an editor add a tag of the assumed group, and shows it carried after", async () => {
    let carried = ["emea"];
    const addReachTag = vi.fn(async (_backlogId: string, tagId: string) => {
      if (tagId === "t2") carried = [...carried, "apac"];
    });
    await show({
      page: async () => pageWith({ tags: carried, addable: carried.includes("apac") ? [] : [{ id: "t2", name: "apac" }] }),
      addReachTag,
    });
    await userEvent.click(within(await reachSection()).getByRole("button", { name: "Add apac" }));
    expect(addReachTag).toHaveBeenCalledWith("software", "t2");
    expect(await within(await reachSection()).findByText("apac")).toBeVisible();
    expect(screen.queryByRole("button", { name: "Add apac" })).toBeNull();
  });

  it("offers no way to take a reach tag off", async () => {
    await show({ page: async () => pageWith({ tags: ["emea"], addable: [{ id: "t2", name: "apac" }] }), addReachTag: vi.fn() });
    const section = await reachSection();
    expect(within(section).queryByRole("button", { name: /remove|take off|delete/i })).toBeNull();
  });
});

describe("the labels keep their meaning", () => {
  it("never takes a backlog's reach tags into an issue's labels or the label filter", () => {
    const hub = hubBacklogsOf({ items: [{ id: "software", name: "Software", issues: 1, steps: [], tags: ["t-emea"], level: "edit" }] });
    const issue = issueOf({ id: "i1", title: "Fix login", status: "pending", backlog: "software", tags: ["sprint 1"] }, hub);
    expect(tagsOf(issue)).not.toContain("t-emea");
    expect(withAllTags([issue], ["t-emea"])).toEqual([]);
    expect(withAllTags([issue], ["sprint 1"])).toEqual([issue]);
  });
});
