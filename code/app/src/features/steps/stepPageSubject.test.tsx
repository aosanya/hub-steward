import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { forgetOpenAgency, openAgency } from "../../shared/wakala/openAgency";
import { routes } from "../../app/routes";
import * as mcp from "../../shared/wakala/mcp";
import { liveRecordsHub, recordServed, rowsAsked, type FakeRow } from "../../shared/wakala/liveRecords.test-support";
import { memberStepOf, type MemberStep, type StepsClient } from "./api";
import { forgetSent } from "./sent";
import { StepPage } from "./StepPage";

const goOrNoGo: MemberStep = {
  id: "s-go",
  title: "Go or no-go",
  formName: "Go or no-go",
  roleName: "Bid Manager",
  workflowName: "Tender pipeline",
  opensIn: "form",
  agencyName: "",
  state: "start",
  orderId: "",
  recordCode: "RC-1",
  subjectRecord: "RC-1",
  rowId: "r1",
  earlier: [],
  questions: [
    { prompt: "Tender title", answerType: "free_text", helper: "", required: true },
    { prompt: "Decision", answerType: "single_choice", helper: "", required: true, options: ["Go", "No-go"] },
  ],
};

const review: MemberStep = {
  ...goOrNoGo,
  id: "s-review",
  title: "Review the bid",
  formName: "Review the bid",
  state: "waiting",
  orderId: "o-1",
  questions: [{ prompt: "Reviewer note", answerType: "free_text", helper: "" }],
};

const withoutRow: MemberStep = { ...goOrNoGo, id: "s-plain", recordCode: "", subjectRecord: undefined, rowId: undefined };

const firstStep: MemberStep = { ...goOrNoGo, id: "s-first", rowId: undefined };

const oldRun: MemberStep = { ...review, id: "s-old", recordCode: "", rowId: undefined, orderId: "o-9", questions: goOrNoGo.questions };

const sentBackAt = "2026-11-23T09:30:00Z";

const returnedWire = {
  id: "s-review",
  title: "Review the bid",
  kind: "fill_form",
  workflow_name: "Tender pipeline",
  form_name: "Review the bid",
  role_name: "Bid Manager",
  state: "waiting",
  order_id: "o-1",
  record_code: "RC-1",
  subject_record: "RC-1",
  row_id: "r1",
  questions: [
    { prompt: "Tender title", answer_type: "free_text", required: true },
    { prompt: "Decision", answer_type: "single_choice", required: true, options: ["Go", "No-go"] },
    { prompt: "Reviewer note", answer_type: "free_text" },
  ],
  sent_back: { reason: "The reviewer note is too thin", role_name: "Practice Director", at: sentBackAt, answers: { "Tender title": "Bridge", Decision: "Go", "Reviewer note": "Looks fine" } },
};

const rows = [
  { id: "r1", answers: { "Tender title": "Bridge" } },
  { id: "r2", answers: { "Tender title": "Road" } },
];

const tenders = { key: "RC-1", code: "tenders", name: "Tenders", questions: [{ prompt: "Tender title", answer_type: "free_text", required: true }] };

const hub = () => liveRecordsHub({ records: [tenders], rows: { "RC-1": rows as FakeRow[] } });

const clientOf = (found: MemberStep[], submit: StepsClient["submit"] = vi.fn(async () => ({ done: true, next: null, orderId: "" }))): StepsClient => ({ available: async () => found, submit });

const show = async (client: StepsClient, at: string, order = "", row = "") => {
  await act(async () => {
    render(
      <MemoryRouter initialEntries={[{ pathname: routes.step.path({ stepId: at }), search: new URLSearchParams({ ...(order ? { order } : {}), ...(row ? { row } : {}) }).toString().replace(/^(?=.)/, "?") }]}>
        <Routes>
          <Route path={routes.step.pattern} element={<StepPage steps={client} />} />
          <Route path="*" element={<p>elsewhere</p>} />
        </Routes>
      </MemoryRouter>,
    );
  });
};

beforeEach(() => {
  openAgency("ias");
  hub();
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  forgetOpenAgency();
  forgetSent();
  window.localStorage.clear();
});

describe("a step of a workflow with a subject record", () => {
  it("shows the row it works on under the heading and does not ask for the tender title", async () => {
    await show(clientOf([goOrNoGo]), "s-go");
    expect(await screen.findByText("Bridge")).toBeInTheDocument();
    expect(screen.queryByLabelText("Tender title")).not.toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "Go" })).toBeInTheDocument();
  });

  it("shows the same row on a later step of the run", async () => {
    await show(clientOf([review]), "s-review", "o-1");
    expect(await screen.findByText("Bridge")).toBeInTheDocument();
    expect(screen.getByLabelText("Reviewer note")).toBeInTheDocument();
  });

  it("sends the answers it asked for with the row, and does not send the tender title", async () => {
    const submit = vi.fn(async () => ({ done: true, next: null, orderId: "" }));
    await show(clientOf([goOrNoGo], submit), "s-go");
    await userEvent.click(await screen.findByRole("radio", { name: "Go" }));
    await userEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(submit).toHaveBeenCalled());
    expect(submit).toHaveBeenCalledWith(expect.objectContaining({ id: "s-go", rowId: "r1" }), { Decision: "Go" }, expect.any(String));
  });

  it("takes the row of the first step from the page address, shows it and does not ask for the tender title", async () => {
    await show(clientOf([firstStep]), "s-first", "", "r1");
    expect(await screen.findByText("Bridge")).toBeInTheDocument();
    expect(screen.queryByLabelText("Tender title")).not.toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "Go" })).toBeInTheDocument();
  });

  it("sends the row of the first step from the page address with the answers", async () => {
    const submit = vi.fn(async () => ({ done: true, next: null, orderId: "" }));
    await show(clientOf([firstStep], submit), "s-first", "", "r1");
    await userEvent.click(await screen.findByRole("radio", { name: "Go" }));
    await userEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(submit).toHaveBeenCalled());
    expect(submit).toHaveBeenCalledWith(expect.objectContaining({ id: "s-first", rowId: "r1" }), { Decision: "Go" }, expect.any(String));
  });

  it("shows the plain form of a waiting step of a run started without a row, asks every question and sends no row", async () => {
    const submit = vi.fn(async (..._given: Parameters<StepsClient["submit"]>) => ({ done: true, next: null, orderId: "" }));
    await show(clientOf([oldRun], submit), "s-old", "o-9");
    await userEvent.type(await screen.findByLabelText("Tender title"), "Bridge");
    await userEvent.click(screen.getByRole("radio", { name: "Go" }));
    await userEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(submit).toHaveBeenCalled());
    expect(screen.queryByText("This task has closed.")).not.toBeInTheDocument();
    expect(submit.mock.calls[0][0].rowId).toBeUndefined();
    expect(submit.mock.calls[0][1]).toEqual({ "Tender title": "Bridge", Decision: "Go" });
  });

  it("asks every question when the step carries no row", async () => {
    await show(clientOf([withoutRow]), "s-plain");
    expect(await screen.findByLabelText("Tender title")).toBeInTheDocument();
  });

  it("shows the row, the sent back notice and the earlier answers together on a reopened step, and sends it with its row and order", async () => {
    const submit = vi.fn(async (..._given: Parameters<StepsClient["submit"]>) => ({ done: true, next: null, orderId: "o-1" }));
    const reopened = memberStepOf(returnedWire)!;
    await show(clientOf([reopened], submit), "s-review", "o-1");
    expect(await screen.findByText("Bridge")).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("The reviewer note is too thin");
    expect(screen.getByRole("status")).toHaveTextContent("Practice Director");
    expect(screen.queryByLabelText("Tender title")).not.toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "Go" })).toBeChecked();
    expect(screen.getByLabelText("Reviewer note")).toHaveValue("Looks fine");
    await userEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(submit).toHaveBeenCalled());
    expect(submit.mock.calls[0][0]).toMatchObject({ id: "s-review", orderId: "o-1", rowId: "r1", state: "waiting" });
    expect(submit.mock.calls[0][1]).toEqual({ Decision: "Go", "Reviewer note": "Looks fine" });
  });
});

const handOver: MemberStep = {
  ...goOrNoGo,
  id: "s-hand",
  title: "Hand over",
  formName: "Hand over",
  state: "waiting",
  orderId: "o-2",
  questions: [
    { prompt: "Tender title", answerType: "free_text", helper: "", required: true },
    { prompt: "Outcome", answerType: "single_choice", helper: "", required: true, options: ["Won", "Lost", "Withdrawn"] },
    { prompt: "Project title", answerType: "free_text", helper: "" },
    { prompt: "Note", answerType: "free_text", helper: "" },
  ],
};

const withOutcome = {
  ...tenders,
  questions: [...tenders.questions, { prompt: "Outcome", answer_type: "single_choice", required: false, options: ["Open", "Closed"] }],
};

const openTender = () => liveRecordsHub({ records: [withOutcome], rows: { "RC-1": [{ id: "r1", answers: { "Tender title": "Bridge", Outcome: "Open" } }] as FakeRow[] } });

describe("a subject step that asks a question with the same words as a field of its subject", () => {
  beforeEach(() => {
    openTender();
  });

  it("asks its own question and still does not ask the subject's title", async () => {
    await show(clientOf([handOver]), "s-hand", "o-2");
    expect(await screen.findByText("Bridge")).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "Won" })).not.toBeChecked();
    expect(screen.getByRole("radio", { name: "Lost" })).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "Withdrawn" })).toBeInTheDocument();
    expect(screen.getByLabelText("Project title")).toBeInTheDocument();
    expect(screen.getByLabelText("Note")).toBeInTheDocument();
    expect(screen.queryByLabelText("Tender title")).not.toBeInTheDocument();
  });

  it("sends the answer to its own question with the others", async () => {
    const submit = vi.fn(async (..._given: Parameters<StepsClient["submit"]>) => ({ done: true, next: null, orderId: "o-2" }));
    await show(clientOf([handOver], submit), "s-hand", "o-2");
    await userEvent.click(await screen.findByRole("radio", { name: "Won" }));
    await userEvent.type(screen.getByLabelText("Project title"), "Bridge works");
    await userEvent.type(screen.getByLabelText("Note"), "Signed");
    await userEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(submit).toHaveBeenCalled());
    expect(submit.mock.calls[0][1]).toEqual({ Outcome: "Won", "Project title": "Bridge works", Note: "Signed" });
  });

  it("asks the title too when the subject row comes without it", async () => {
    liveRecordsHub({ records: [withOutcome], rows: { "RC-1": [{ id: "r1", answers: { Outcome: "Open" } }] as FakeRow[] } });
    await show(clientOf([handOver]), "s-hand", "o-2");
    expect(await screen.findByLabelText("Tender title")).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "Won" })).toBeInTheDocument();
  });

  it("keeps the earlier answer of its own question when the step is sent back", async () => {
    await show(clientOf([{ ...handOver, sentBack: { reason: "Check the note", roleName: "Practice Director", at: sentBackAt, answers: { Outcome: "Lost" } } }]), "s-hand", "o-2");
    expect(await screen.findByRole("radio", { name: "Lost" })).toBeChecked();
  });
});

const closedWords = [
  ["en", "This task has closed."],
  ["sw", "Kazi hii imefungwa."],
  ["hu", "Ez a feladat lezárult."],
];

const failingRows = (failure: string) =>
  vi.spyOn(mcp, "callTool").mockImplementation(async (_agency, tool) => {
    if (tool === "agency_list_live_records") return { items: [recordServed(tenders)] };
    throw new mcp.McpError(failure);
  });

describe("the row of a subject step that the person may not be shown", () => {
  it("is read by its id and no other row is asked for", async () => {
    const live = hub();
    await show(clientOf([goOrNoGo]), "s-go");
    expect(await screen.findByText("Bridge")).toBeInTheDocument();
    expect(rowsAsked(live).map((asked) => asked.row_id)).toEqual(["r1"]);
  });

  it.each(closedWords)("shows the words of a closed task in %s and asks nothing", async (language, said) => {
    window.localStorage.setItem("hub.language", language);
    failingRows("agency_list_live_record_rows: row_id is not a current row of Tenders");
    await show(clientOf([goOrNoGo]), "s-go");
    expect(await screen.findByText(said)).toBeInTheDocument();
    expect(screen.queryByRole("radio")).not.toBeInTheDocument();
    expect(screen.queryByText("Bridge")).not.toBeInTheDocument();
  });

  it("is refused the same way on a later step of the run", async () => {
    await show(clientOf([{ ...review, rowId: "r404" }]), "s-review", "o-1");
    expect(await screen.findByText("This task has closed.")).toBeInTheDocument();
    expect(screen.queryByLabelText("Reviewer note")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Send" })).not.toBeInTheDocument();
  });

  it("is refused the same way when the page address names it", async () => {
    await show(clientOf([firstStep]), "s-first", "", "r404");
    expect(await screen.findByText("This task has closed.")).toBeInTheDocument();
    expect(screen.queryByRole("radio")).not.toBeInTheDocument();
  });

  it("is not called closed when the read fails for another reason", async () => {
    failingRows("wakala answered 500: internal error");
    await show(clientOf([goOrNoGo]), "s-go");
    expect(await screen.findByText("This task could not be opened.")).toBeInTheDocument();
    expect(screen.queryByText("This task has closed.")).not.toBeInTheDocument();
  });

  it("heads the page with no number of a row when none of the shown fields has an answer", async () => {
    liveRecordsHub({ records: [tenders], rows: { "RC-1": [{ id: "r1", answers: {} }] } });
    await show(clientOf([goOrNoGo]), "s-go");
    expect(await screen.findByRole("radio", { name: "Go" })).toBeInTheDocument();
    expect(screen.getByText("Tenders")).toBeInTheDocument();
    expect(screen.queryByText("Tenders 1")).not.toBeInTheDocument();
  });
});
