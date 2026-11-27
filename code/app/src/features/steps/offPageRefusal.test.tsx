import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { forgetOpenAgency, openAgency } from "../../shared/wakala/openAgency";
import { routes } from "../../app/routes";
import { mcpStepsClient, type MemberStep, type StepsClient } from "./api";
import { forgetSent } from "./sent";
import { StepPage } from "./StepPage";

const handOver: MemberStep = {
  id: "s-hand",
  title: "Hand over",
  formName: "Hand over",
  roleName: "Project Manager",
  workflowName: "Tender pipeline",
  opensIn: "form",
  agencyName: "",
  state: "waiting",
  orderId: "o-1",
  recordCode: "",
  earlier: [],
  questions: [{ prompt: "Note", answerType: "free_text", helper: "" }],
};

const client: StepsClient = { available: async () => [handOver], submit: mcpStepsClient.submit };

const refused = (sentence: string) => vi.spyOn(globalThis, "fetch").mockImplementation(async () => new Response(JSON.stringify({ error: sentence }), { status: 400 }));

const sendNote = async () => {
  await act(async () => {
    render(
      <MemoryRouter initialEntries={[{ pathname: routes.step.path({ stepId: "s-hand" }), search: "?order=o-1" }]}>
        <Routes>
          <Route path={routes.step.pattern} element={<StepPage steps={client} />} />
          <Route path="*" element={<p>elsewhere</p>} />
        </Routes>
      </MemoryRouter>,
    );
  });
  await userEvent.type(await screen.findByLabelText("Note"), "Signed");
  await userEvent.click(screen.getByRole("button", { name: /Send/ }));
};

const missing = 'invalid record row: the question "Outcome" is required';

beforeEach(() => openAgency("hub1"));

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  forgetOpenAgency();
  forgetSent();
  window.localStorage.clear();
});

describe("a refused send that names a question the page does not ask", () => {
  it.each([
    ["en", `A question that is not on this page stopped the send. The hub says: ${missing}`],
    ["sw", `Swali ambalo halipo kwenye ukurasa huu limezuia kutuma. Kitovu kinasema: ${missing}`],
    ["hu", `Egy ezen az oldalon nem szereplő kérdés megakadályozta a küldést. A hub üzenete: ${missing}`],
  ])("shows the server's sentence in %s", async (language, shown) => {
    window.localStorage.setItem("hub.language", language);
    refused(missing);
    await sendNote();
    expect(await screen.findByText(shown)).toBeInTheDocument();
    expect(screen.queryByText("Check your answers and try again.")).not.toBeInTheDocument();
  });

  it("shows a question whose words hold quotes and a dollar sign as the server wrote it", async () => {
    const sentence = 'invalid record row: the question "Fee in $& \\"net\\"" is required';
    refused(sentence);
    await sendNote();
    expect(await screen.findByText(`A question that is not on this page stopped the send. The hub says: ${sentence}`)).toBeInTheDocument();
  });

  it.each([
    ["names a question on the page", 'invalid record row: the question "Note" is required'],
    ["names no question", "invalid record row: something else is wrong"],
    ["is empty", ""],
  ])("keeps the usual words when the sentence %s", async (_case, sentence) => {
    refused(sentence);
    await sendNote();
    expect(await screen.findByText("Check your answers and try again.")).toBeInTheDocument();
    expect(screen.queryByText(/The hub says/)).not.toBeInTheDocument();
  });
});
