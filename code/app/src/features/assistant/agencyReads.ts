import { loadDeclaredRecord, loadDeclaredRows, shownAnswerOf, type DeclaredRecord, type PlainCondition } from "../../app/menu/declaredRecord";
import { liveRecordRowsTool, liveRecordsTool } from "../../shared/wakala/liveRecords";
import { callTool } from "../../shared/wakala/mcp";
import { saveDraft, stepDraftKey } from "../forms/answers";
import { mcpStepsClient, type MemberStep } from "../steps/api";
import { isRowStep, prefillOf, rowIdOf } from "../steps/rowStep";
import { submitTool } from "./confirm";
import type { ResultDraft } from "./results";
import { readsOnlyRule } from "./triager";

export const stepsTool = "agency_list_my_open_steps";

export const formTool = "assistant_show_step_form";

export const agencyReadNames = [liveRecordsTool, liveRecordRowsTool, stepsTool];

export const agencyWriteNames = [submitTool];

export const agencyToolNames = [...agencyReadNames, formTool, ...agencyWriteNames];

export const agencyStepWords: Record<string, string> = {
  [liveRecordsTool]: "Reading the agency's records",
  [liveRecordRowsTool]: "Reading the rows of a record",
  [stepsTool]: "Reading your open steps",
  [formTool]: "Opening the form",
  [submitTool]: "Sending the answers",
};

const shownKeys: Record<string, string[]> = {
  [liveRecordsTool]: [],
  [liveRecordRowsTool]: ["record_code", "where"],
  [stepsTool]: [],
  [submitTool]: ["step_id", "answers", "order_id", "row_id"],
};

export const shownProperties = (tool: string, properties: Record<string, unknown>): Record<string, unknown> => {
  const keep = shownKeys[tool];
  return keep ? Object.fromEntries(Object.entries(properties).filter(([key]) => keep.includes(key))) : properties;
};

export const inAgency = (tools: { name: string }[]) => tools.some((tool) => agencyReadNames.includes(tool.name));

export const formToolSpec = {
  name: formTool,
  description:
    "Open the form of one of the person's open steps on their screen, with the answers they have already given in this conversation filled in. They check it and send it themselves. Read the open steps first for the step_id; leave an answer out when the person has not given it.",
  parameters: {
    type: "object",
    properties: {
      step_id: { type: "string", description: "the step's id, as agency_list_my_open_steps names it" },
      order_id: { type: "string", description: "the run the step belongs to, as agency_list_my_open_steps names it; empty on a first step" },
      answers: { type: "object", additionalProperties: { type: "string" }, description: "the answer to each question by its prompt, only those the person gave" },
    },
    required: ["step_id"],
  },
};

export const agencyReadsOnlyRule =
  "You can read only what the tools you are given return: the backlogs, and the agency's records, rows and open steps that this person's role allows. For anything else you cannot read: say so in one plain sentence, and never say there are none, no results or a number you did not get from a tool in this conversation. If a read is refused or a tool call failed, say you could not read it.";

export const agencyLines =
  `In an agency you can also read the agency's own records and this person's own work. ${liveRecordsTool} lists the records (tenders, clients, budgets and so on) with the code and the questions of each: read it first when you need a record's code. ${liveRecordRowsTool} reads the rows of one record by its code, only the rows this person may see, and narrows them with where (question, operator, value). ${stepsTool} lists the steps this person can act on now, each with the questions of its form. The rows and steps you read are shown in the Results tab, so do not list them in your reply: say how many there are and what stands out. To start a step or fill its form call ${formTool} with the step_id and the answers the person already gave in this conversation, by the question's prompt: the person sees the form filled in on their screen, checks it and sends it themselves. When the person has given every answer a form needs and asks you to send or log it, call ${submitTool} instead: they are shown the answers as a card and nothing is sent until they tap it, so do not ask them to confirm in words. Never make up an answer the person did not give: ask for a required answer you lack. To pick up the person's next step, read their open steps and open the first one with ${formTool}. When two or more records, rows or steps fit the name the person gave, never pick one: name each on its own line as [[option]].`;

export const agencyPromptOf = (prompt: string) => `${prompt.replace(readsOnlyRule, agencyReadsOnlyRule)} ${agencyLines}`;

export type FormOffer = { stepId: string; orderId: string; title: string; answers: { prompt: string; answer: string }[] };

export type AgencyRun = { result: unknown; drafts: ResultDraft[]; forms: FormOffer[] };

type Args = Record<string, unknown>;

const isObject = (value: unknown): value is Args => typeof value === "object" && value !== null && !Array.isArray(value);

const text = (value: unknown) => (typeof value === "string" ? value : "");

const nothing = (result: unknown): AgencyRun => ({ result, drafts: [], forms: [] });

const questionOf = (question: { prompt: string; answerType: string; required?: boolean; options?: string[] }) => ({
  prompt: question.prompt,
  type: question.answerType,
  required: question.required === true,
  ...(question.options && question.options.length > 0 ? { options: question.options } : {}),
});

const recordsResult = (reply: unknown) => ({
  items: (isObject(reply) && Array.isArray(reply.items) ? reply.items.filter(isObject) : []).map((record) => ({
    code: text(record.key),
    name: text(record.name),
    can_add_rows: record.can_add_rows === true,
    questions: (Array.isArray(record.questions) ? record.questions.filter(isObject) : []).map((question) => ({ prompt: text(question.prompt), type: text(question.answer_type), required: question.required === true })),
  })),
});

const conditionsOf = (raw: unknown): PlainCondition[] =>
  (Array.isArray(raw) ? raw : []).filter(isObject).map((one) => ({ question: text(one.question), operator: text(one.operator), value: text(one.value) }));

const rowsRun = async (args: Args): Promise<AgencyRun> => {
  const code = text(args.record_code);
  const record: DeclaredRecord | null = await loadDeclaredRecord(code);
  if (!record) return nothing(`No record has the code ${code}. Read the records for their codes.`);
  const rows = await loadDeclaredRows(code, conditionsOf(args.where));
  const result = { record: record.name, total: rows.length, rows: rows.map((row) => ({ id: row.id, answers: Object.fromEntries(record.questions.map((question) => [question.prompt, shownAnswerOf(question, row)])) })) };
  return { result, drafts: rows.length === 0 ? [] : [{ title: record.name, total: rows.length, issues: [], sheet: { record, rows } }], forms: [] };
};

export const openable = (step: MemberStep) => !(isRowStep(step) && rowIdOf(step, "") === "");

const stepResult = (step: MemberStep) => ({
  step_id: step.id,
  order_id: step.orderId,
  title: step.title,
  form: step.formName || step.title,
  workflow: step.workflowName,
  state: step.state,
  ...(step.recordCode ? { record_code: step.recordCode } : {}),
  questions: step.questions.map(questionOf),
});

export const stepsOpenNow = async (): Promise<MemberStep[]> => (await mcpStepsClient.available()).filter(openable);

const stepsRun = async (): Promise<AgencyRun> => {
  const steps = await stepsOpenNow();
  return { result: { total: steps.length, steps: steps.map(stepResult) }, drafts: steps.length === 0 ? [] : [{ title: "Your open steps", total: steps.length, issues: [], steps }], forms: [] };
};

export const stepNamed = (steps: MemberStep[], id: string, orderId: string): MemberStep | undefined => {
  const same = steps.filter((step) => step.id === id);
  return same.find((step) => step.orderId === orderId) ?? (orderId === "" && same.length === 1 ? same[0] : undefined);
};

export const notOpenSentence = "That step is not open for this person. Read the open steps for the ones that are.";

export const unknownQuestion = (step: MemberStep, answers: Record<string, string>): string => {
  const asked = step.questions.map((question) => question.prompt);
  const stranger = Object.keys(answers).find((prompt) => !asked.includes(prompt));
  return stranger === undefined ? "" : `The form "${step.formName || step.title}" has no question "${stranger}". Its questions are: ${asked.join("; ")}.`;
};

export const answersOf = (raw: unknown): Record<string, string> =>
  isObject(raw) ? Object.fromEntries(Object.entries(raw).flatMap(([prompt, answer]) => (typeof answer === "string" || typeof answer === "number" ? [[prompt, String(answer).trim()]] : []))) : {};

export const missingRequired = (step: MemberStep, answers: Record<string, string>): string[] =>
  step.questions.filter((question) => question.required === true && (answers[question.prompt] ?? "") === "" && question.answerType !== "photo" && question.answerType !== "file").map((question) => question.prompt);

const formRun = async (args: Args): Promise<AgencyRun> => {
  const step = stepNamed(await stepsOpenNow(), text(args.step_id), text(args.order_id));
  if (!step) return nothing(`${notOpenSentence} No form was opened.`);
  const given = answersOf(args.answers);
  const stranger = unknownQuestion(step, given);
  if (stranger !== "") return nothing(`${stranger} No form was opened.`);
  saveDraft(stepDraftKey(step.id, step.orderId), prefillOf(step.questions, given));
  const answers = step.questions.flatMap((question) => ((given[question.prompt] ?? "") === "" ? [] : [{ prompt: question.prompt, answer: given[question.prompt] }]));
  const missing = missingRequired(step, given);
  const result = `The form "${step.formName || step.title}" is shown to the person on their screen with ${answers.length} answers filled in${missing.length > 0 ? `; still to answer: ${missing.join("; ")}` : ""}. They check it and send it themselves.`;
  return { result, drafts: [], forms: [{ stepId: step.id, orderId: step.orderId, title: step.formName || step.title, answers }] };
};

export const runAgencyTool = async (name: string, args: Args): Promise<AgencyRun | null> => {
  if (name === liveRecordsTool) return nothing(recordsResult(await callTool("", name, {})));
  if (name === liveRecordRowsTool) return rowsRun(args);
  if (name === stepsTool) return stepsRun();
  if (name === formTool) return formRun(args);
  return null;
};
