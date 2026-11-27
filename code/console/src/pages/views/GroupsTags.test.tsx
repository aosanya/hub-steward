import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { callTool } from "../../wakala/mcp";
import { answering, renderView } from "../spec/usersTesting";
import { GroupsView } from "./GroupsView";
import { actionNames } from "../../ui/pageHeader.test-support";

vi.mock("../../wakala/mcp", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../wakala/mcp")>()),
  callTool: vi.fn(),
}));

const countedTags = {
  items: [
    { id: "t0", instance_id: "h1", name: "all", system: true, groups: 2, rows: 0, backlogs: 0 },
    { id: "t1", instance_id: "h1", name: "siaya", system: false, groups: 1, rows: 31, backlogs: 2 },
    { id: "t2", instance_id: "h1", name: "pilot", system: false, groups: 0, rows: 0, backlogs: 0 },
  ],
};

const reply = (status: number, data: unknown) => ({ ok: status >= 200 && status < 300, status, json: async () => data });

const stubTags = (status: number, data: unknown) => {
  const fetchMock = vi.fn(async (url: string) => (String(url).includes("/tags") ? reply(status, data) : reply(200, { group_ids: [] })));
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
};

const showTags = (status = 200, data: unknown = countedTags) => {
  const fetchMock = stubTags(status, data);
  answering({ actor_list_groups: { items: [{ id: "g1", name: "Riders", join_mode: "open" }] } });
  renderView("groups", GroupsView, "?tab=tags");
  return fetchMock;
};

const cards = () => Array.from(document.querySelectorAll<HTMLElement>(".card"));
const titles = () => Array.from(document.querySelectorAll(".card-toggle")).map((button) => button.textContent);
const opened = async (name: string) => {
  await userEvent.click(screen.getByRole("button", { name }));
  return within(screen.getByRole("button", { name }).closest(".card") as HTMLElement);
};
const valueOf = (card: ReturnType<typeof within>, term: string) => card.getByText(term).nextElementSibling;

beforeEach(() => {
  vi.mocked(callTool).mockReset();
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("the Tags tab of Groups", () => {
  it("puts a tab bar of Groups and Tags above the Groups list", async () => {
    stubTags(200, countedTags);
    answering({ actor_list_groups: { items: [{ id: "g1", name: "Riders", join_mode: "open" }] } });
    renderView("groups", GroupsView);

    await screen.findByText("Riders");

    expect(screen.getByRole("link", { name: "Groups" })).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("link", { name: "Tags" })).toHaveAttribute("href", "/h/h1/groups?tab=tags");
  });

  it("reads the tags with their counts from the hub", async () => {
    const fetchMock = showTags();

    await screen.findByText("siaya");

    expect(fetchMock).toHaveBeenCalledWith("https://wakala.test/instances/h1/tags?counts=true", expect.objectContaining({ method: "GET" }));
    expect(screen.getByRole("link", { name: "Tags" })).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("heading", { level: 1, name: "Groups" })).toBeInTheDocument();
  });

  it("lists every tag as a folded card, all first and the rest by name", async () => {
    showTags();

    await screen.findByText("siaya");

    expect(cards()).toHaveLength(3);
    expect(titles()).toEqual(["all", "pilot", "siaya"]);
  });

  it("opens a tag that groups, rows and backlogs carry to how many of each", async () => {
    showTags();
    await screen.findByText("siaya");

    const siaya = await opened("siaya");

    expect(valueOf(siaya, "Groups")).toHaveTextContent("1");
    expect(valueOf(siaya, "Rows")).toHaveTextContent("31");
    expect(valueOf(siaya, "Backlogs")).toHaveTextContent("2");
  });

  it("opens a tag nothing carries to no group, no row and no backlog", async () => {
    showTags();
    await screen.findByText("pilot");

    const pilot = await opened("pilot");

    expect(valueOf(pilot, "Groups")).toHaveTextContent("0");
    expect(valueOf(pilot, "Rows")).toHaveTextContent("0");
    expect(valueOf(pilot, "Backlogs")).toHaveTextContent("0");
  });

  it("marks all as the system tag that reaches every row and every backlog", async () => {
    showTags();
    await screen.findByText("siaya");

    const all = await opened("all");

    expect(all.getByText("System")).toHaveClass("tag", "mute");
    expect(valueOf(all, "Groups")).toHaveTextContent("2");
    expect(valueOf(all, "Rows")).toHaveTextContent("Every row");
    expect(valueOf(all, "Backlogs")).toHaveTextContent("Every backlog");
  });

  it("keeps the tags whose name has the words typed", async () => {
    showTags();
    await screen.findByText("siaya");

    await userEvent.type(screen.getByPlaceholderText("Search tags"), "pil");

    expect(titles()).toEqual(["pilot"]);
  });

  it("offers no Create a tag and no Edit, so a person who may not manage tags sees only the list and its counts", async () => {
    showTags();
    await screen.findByText("siaya");

    expect(await actionNames()).not.toContain("Create a tag");
    expect(await actionNames()).not.toContain("Create a group");
    expect(screen.queryByRole("link", { name: "Edit" })).not.toBeInTheDocument();
  });

  it("tells a person the hub refuses that the tags could not be loaded, and lists none", async () => {
    showTags(403, { error: "group.manage is needed to list tags" });

    expect(await screen.findByRole("alert")).toHaveTextContent("The page could not be loaded.");
    expect(cards()).toHaveLength(0);
  });

  it("says so when the hub has no tag", async () => {
    showTags(200, { items: [] });

    expect(await screen.findByText("Nothing here yet.")).toBeInTheDocument();
  });
});
