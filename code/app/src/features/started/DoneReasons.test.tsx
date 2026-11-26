import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it } from "vitest";
import { forgetOpenAgency } from "../../shared/wakala/openAgency";
import { dateTimeWords } from "../../shared/ui/days";
import type { DoneItem } from "./done";
import { Ongoing } from "./Ongoing";

const sentBackAt = "2026-10-22T12:00:00Z";

const sentBack: DoneItem = {
  id: "form-r2-sent-back",
  workflow: "Form",
  title: "Group fertilizer order",
  state: "",
  endedAt: sentBackAt,
  path: "",
  sentBack: { reason: "The amount is missing", at: sentBackAt },
};

const deleted: DoneItem = {
  id: "form-r7-delete",
  workflow: "Delete a tender",
  title: "Delete a tender",
  state: "Deleted",
  endedAt: "2026-10-23T12:00:00Z",
  path: "",
  note: { reason: "Entered twice", at: "2026-10-23T12:00:00Z" },
};

const sent: DoneItem = { id: "form-r1", workflow: "Form", title: "Report", state: "Sent", endedAt: "2026-10-21T12:00:00Z", path: "" };

const showDone = async (items: DoneItem[]) => {
  render(
    <MemoryRouter>
      <Ongoing client={{ list: async () => [] }} doneClient={{ read: async () => ({ items, failed: [], next: null }) }} onStart={() => undefined} />
    </MemoryRouter>,
  );
  await userEvent.click(await screen.findByRole("button", { name: "Done" }));
};

const rowOf = async (title: string) => (await screen.findByText(title)).closest(".row") as HTMLElement;

afterEach(() => {
  cleanup();
  forgetOpenAgency();
  window.localStorage.clear();
});

describe("a step she sent back, on the Done list", () => {
  it("reads Sent back, not Sent, with the reason and the time she sent it back", async () => {
    await showDone([sentBack]);
    const row = await rowOf(sentBack.title);
    expect(row).toHaveTextContent("Form · Sent back");
    expect(row).not.toHaveTextContent("Form · Sent ");
    expect(row).toHaveTextContent(`Sent back ${dateTimeWords(sentBackAt)}. Reason: The amount is missing`);
  });

  it("is said in Kiswahili and in Magyar", async () => {
    window.localStorage.setItem("hub.language", "sw");
    await showDone([sentBack]);
    expect(await rowOf(sentBack.title)).toHaveTextContent(`Form · Imerudishwa`);
    expect(await rowOf(sentBack.title)).toHaveTextContent(`Sababu: The amount is missing`);
    cleanup();
    window.localStorage.setItem("hub.language", "hu");
    await showDone([sentBack]);
    expect(await rowOf(sentBack.title)).toHaveTextContent(`Form · Visszaküldve`);
    expect(await rowOf(sentBack.title)).toHaveTextContent(`Indok: The amount is missing`);
  });
});

describe("a row she deleted, on the Done list", () => {
  it("shows the reason she gave as a note", async () => {
    await showDone([deleted]);
    const row = (await screen.findAllByText(deleted.title))[0].closest(".row") as HTMLElement;
    expect(row).toHaveTextContent("Delete a tender · Deleted");
    expect(row).toHaveTextContent("Reason: Entered twice");
  });
});

describe("a step she only sent, on the Done list", () => {
  it("still reads Sent and shows no reason", async () => {
    await showDone([sent]);
    const row = await rowOf(sent.title);
    expect(row).toHaveTextContent("Form · Sent");
    expect(row).not.toHaveTextContent("Reason");
  });
});
