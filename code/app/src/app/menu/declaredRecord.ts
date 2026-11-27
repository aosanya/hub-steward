import { loadLiveRecords, loadLiveRows, recordWithKey, textOf, type Raw } from "../../shared/wakala/liveRecords";
import { recordRowsOf, type RecordRow } from "./liveRecordRows";
import { unnamedPerson } from "./sections/settings/personLabel";
import type { RecordFormField } from "./RecordRowForm";

export type Condition = { question: string; operator: string; value: string | { row: string } };

export type PlainCondition = { question: string; operator: string; value: string };

export type Question = { prompt: string; answerType: string; required: boolean; options: string[]; optionsFrom: string };

export type DeclaredRecord = { key: string; name: string; canAdd: boolean; workflowId: string; questions: Question[] };

export type DeclaredRow = { id: string; orderId: string; answers: Record<string, string>; people: Record<string, string> };

const unsupportedAnswerTypes = ["photo", "file", "time_range", "address"];

const questionOf = (raw: Raw): Question => ({
  prompt: textOf(raw.prompt),
  answerType: textOf(raw.answer_type) || "free_text",
  required: raw.required === true,
  options: Array.isArray(raw.options) ? raw.options.filter((option): option is string => typeof option === "string") : [],
  optionsFrom: textOf(raw.options_from),
});

const declaredOf = (raw: Raw): DeclaredRecord => ({
  key: textOf(raw.key),
  name: textOf(raw.name),
  canAdd: raw.can_add_rows === true,
  workflowId: textOf(raw.workflow_id),
  questions: (Array.isArray(raw.questions) ? (raw.questions as Raw[]).map(questionOf) : []).filter((question) => question.prompt !== ""),
});

const wordsIn = (held: unknown): Record<string, string> =>
  Object.fromEntries(Object.entries((held ?? {}) as Raw).map(([name, value]) => [name, typeof value === "string" || typeof value === "number" ? String(value).trim() : ""]));

const rowOf = (row: Raw): DeclaredRow => ({
  id: textOf(row.id),
  orderId: textOf(row.order_id),
  answers: wordsIn(row.answers),
  people: wordsIn(row.people),
});

export const loadDeclaredRecord = async (key: string): Promise<DeclaredRecord | null> => {
  const kept = recordWithKey(await loadLiveRecords(), key);
  return kept ? declaredOf(kept) : null;
};

export const loadRecordWorkflows = async (): Promise<Record<string, string>> =>
  Object.fromEntries((await loadLiveRecords()).filter((record) => textOf(record.key) !== "" && textOf(record.workflow_id) !== "").map((record) => [textOf(record.key), textOf(record.workflow_id)]));

const rowsRead = async (kept: Raw, args: Raw): Promise<DeclaredRow[]> => (await loadLiveRows(kept, args)).map(rowOf);

const rowsOfRecord = (kept: Raw, where: PlainCondition[]) => rowsRead(kept, where.length > 0 ? { where } : {});

export const loadDeclaredRows = async (key: string, where: PlainCondition[]): Promise<DeclaredRow[]> => {
  const kept = recordWithKey(await loadLiveRecords(), key);
  return kept ? rowsOfRecord(kept, where) : [];
};

export type LoadedRow = { record: DeclaredRecord; row: DeclaredRow; position: number };

export type ShownRow = Pick<LoadedRow, "record" | "row"> & { position?: number };

export const loadDeclaredRow = async (key: string, rowId: string): Promise<LoadedRow | null> => {
  const kept = recordWithKey(await loadLiveRecords(), key);
  if (!kept) return null;
  const rows = await rowsOfRecord(kept, []);
  const at = rows.findIndex((row) => row.id === rowId);
  return at >= 0 ? { record: declaredOf(kept), row: rows[at], position: at + 1 } : null;
};

export type RowPick = { record: string; rowId: string };

export const rowTitleKey = (pick: RowPick) => `${pick.record}:${pick.rowId}`;

export const loadRowTitles = async (picks: RowPick[]): Promise<Record<string, string>> => {
  const records = await loadLiveRecords();
  const titled = await Promise.all(
    [...new Set(picks.map((pick) => pick.record))].map(async (key) => {
      const kept = recordWithKey(records, key);
      if (!kept) return [];
      const declared = declaredOf(kept);
      const rows = await rowsOfRecord(kept, []);
      return rows.map((row, at): [string, string] => [rowTitleKey({ record: key, rowId: row.id }), rowTitleOf(declared, row, at + 1)]);
    }),
  );
  return Object.fromEntries(titled.flat());
};

const refusedRow = /row_id is not a current row/;

const noneWhenRefused = (error: unknown): DeclaredRow[] => {
  if (error instanceof Error && refusedRow.test(error.message)) return [];
  throw error;
};

export const loadShownRow = async (key: string, rowId: string): Promise<ShownRow | null> => {
  const kept = recordWithKey(await loadLiveRecords(), key);
  if (!kept) return null;
  const row = (await rowsRead(kept, { row_id: rowId }).catch(noneWhenRefused)).find((one) => one.id === rowId);
  return row ? { record: declaredOf(kept), row } : null;
};

export const isUnsupported = (question: Question) => unsupportedAnswerTypes.includes(question.answerType);

export const mayAddRowsTo = (record: DeclaredRecord) => record.canAdd && record.questions.length > 0 && !record.questions.some((question) => question.required && isUnsupported(question));

export const formFieldOf = (question: Question): RecordFormField | null => {
  if (isUnsupported(question)) return null;
  const base = { prompt: question.prompt, required: question.required };
  if (question.optionsFrom === "members") return { ...base, people: true };
  if (question.answerType === "yes_no") return { ...base, options: ["Yes", "No"] };
  if (question.answerType === "single_choice") return { ...base, options: question.options };
  if (question.answerType === "multi_select") return { ...base, options: question.options, multi: true };
  if (question.answerType === "number" || question.answerType === "currency") return { ...base, kind: "number" };
  if (question.answerType === "date") return { ...base, kind: "date" };
  if (question.answerType === "time") return { ...base, kind: "time" };
  return base;
};

export const formFieldsOf = (record: DeclaredRecord): RecordFormField[] => record.questions.flatMap((question) => formFieldOf(question) ?? []);

export const titlePromptOf = (record: DeclaredRecord) => record.questions[0]?.prompt ?? "";

export const metaPromptsOf = (record: DeclaredRecord) => record.questions.slice(1, 3).map((question) => question.prompt);

export const shownAnswerOf = (question: Question, row: DeclaredRow) => {
  const answer = row.answers[question.prompt] ?? "";
  if (answer === "" || question.optionsFrom !== "members") return answer;
  return row.people[answer] || unnamedPerson;
};

export const rowTitleOf = (record: DeclaredRecord, row: DeclaredRow, position?: number) =>
  record.questions.map((question) => shownAnswerOf(question, row)).find((answer) => answer !== "") ?? [record.name, position].filter((part) => part !== undefined).join(" ");

export const listRowsOf = (record: DeclaredRecord, rows: DeclaredRow[]): RecordRow[] => {
  const raw = rows.map((row) => ({ id: row.id, answers: Object.fromEntries(record.questions.map((question) => [question.prompt, shownAnswerOf(question, row)])) }));
  const meta = recordRowsOf(raw, titlePromptOf(record), metaPromptsOf(record));
  return rows.map((row, index) => ({ ...meta[index], title: rowTitleOf(record, row, index + 1) }));
};

export const resolveWhere = (where: Condition[], row: DeclaredRow | null): PlainCondition[] | null => {
  const resolved = where.map((condition) => ({ ...condition, value: typeof condition.value === "string" ? condition.value : (row?.answers[condition.value.row] ?? "") }));
  const missing = where.some((condition, index) => typeof condition.value !== "string" && resolved[index].value === "");
  return missing ? null : resolved;
};

export const prefillOf = (where: PlainCondition[]) => Object.fromEntries(where.filter((condition) => condition.operator === "is").map((condition) => [condition.question, condition.value]));

export const loadDeclaredMayAdd = async (key: string) => {
  const record = await loadDeclaredRecord(key);
  return record !== null && mayAddRowsTo(record);
};
