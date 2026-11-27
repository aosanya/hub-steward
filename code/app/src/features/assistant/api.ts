import { taskTools } from "../backlogs";
import { carriedChatAbout, chatAboutWords, type ChatAbout } from "../../app/chatAbout";
import { callTool, listTools, type ToolInfo } from "../../shared/wakala/mcp";
import { cancelledResult, moveTool, createTool, rulesTool, resolveMove, submitTool, unconfirmedResult, writeNames, writeProblem, type Confirm, type Write } from "./confirm";
import { agencyPromptOf, agencyStepWords, agencyToolNames, agencyWriteNames, answersOf, formTool, formToolSpec, inAgency, missingRequired, notOpenSentence, runAgencyTool, shownProperties, stepNamed, stepsOpenNow, unknownQuestion, type FormOffer } from "./agencyReads";
import { backlogDraftsFor, showNamedBacklog } from "./namedBacklog";
import { promptFor, readNamesFor, readsWordsFor, scopeKeysFor, scopedArgs, stepWordsFor } from "./aboutSubjects";
import { askedCountFirst, draftOf, pendingTool, readTool, type ResultDraft, type ResultList } from "./results";
import { backlogByNameRule, blockedIsATagRule, lookUpBeforeMoveRule, manyMatchesRule, promptFrom, readsOnlyRule, triagerDescription } from "./triager";

export type Turn = { role: "user" | "assistant"; content: string; lists?: ResultList[] };

export type Answer = { text: string; lists: ResultDraft[]; forms?: FormOffer[] };

export type AssistantClient = {
  model: () => Promise<string>;
  ask: (accountId: string, turns: Turn[], onStep?: (words: string) => void, confirm?: Confirm) => Promise<Answer>;
  reached?: () => Promise<LimitSpan | "">;
};

type Call = { id: string; name: string; arguments: Record<string, unknown> };

type Wire = { role: "system" | "user" | "assistant" | "tool"; content: string; tool_calls?: Call[]; tool_call_id?: string };

export const chatTool = "ai_chat_account";

export const readNames = [
  pendingTool,
  "taskmanager_task_list",
  "taskmanager_task_read",
  "taskmanager_backlog_list",
  "taskmanager_task_state_list",
  "taskmanager_relationship_traverse",
];

export const offeredNames = [...readNames, ...writeNames];

export const maxRounds = 6;

export const maxResultLength = 8000;

export const replyTokens = 4096;

export const stepWords: Record<string, string> = {
  [pendingTool]: "Counting what is pending",
  taskmanager_task_list: "Searching the issues",
  taskmanager_task_read: "Opening an issue",
  taskmanager_backlog_list: "Reading the backlogs",
  taskmanager_task_state_list: "Reading the steps",
  taskmanager_relationship_traverse: "Following what waits on what",
  [moveTool]: "Moving an issue",
  [createTool]: "Creating a backlog",
  [rulesTool]: "Changing the rules",
  ...agencyStepWords,
};

export const noAnswerSentence = "The assistant sent no answer.";

export type LimitSpan = "day" | "month";

export class LimitReached extends Error {
  constructor(readonly span: LimitSpan) {
    super(`assistant limit: ${span}`);
  }
}

const limitSpanIn = (failure: unknown): LimitSpan | null => {
  const found = /assistant limit: (day|month)/.exec(failure instanceof Error ? failure.message : "");
  return found ? (found[1] as LimitSpan) : null;
};

const chat = async (args: Record<string, unknown>) => {
  try {
    return await callTool("", chatTool, args);
  } catch (failure) {
    const span = limitSpanIn(failure);
    throw span ? new LimitReached(span) : failure;
  }
};

export const couldNotReadSentence = "I could not read everything you asked about, so this answer may be incomplete.";

export const tooManyRoundsSentence = "I looked things up for several steps and still have no answer. Ask again with a narrower question.";

export const systemPrompt =
  `You are the Triager of this hub's backlogs: the issues loaded from the todo boards, each in one backlog at one step, with tags such as Ready, Blocked and the repo name. Answer the owner's questions by calling the tools you are given, and never name an issue you did not read from a tool. For what is pending, open or left call taskmanager_task_pending first: it returns the total, the counts by step and priority and the top issues in one call. To find other issues use taskmanager_task_list with its filters (tag, repo, backlog, step, untouched_days); a tag filter is case-insensitive and several tags must all match. The issues you read are shown to the owner in a Results tab, so do not list them in your reply: answer briefly in the language the owner writes in, with how many there are and what stands out. If the owner's message is vague, a bare word or phrase such as 'shoe' with no clear intent or filter (it could be a tag, a repo, a title word or a code), call no tool: ask one short question and give the readings as options, each on its own line as [[option]]. For a clear ask call the tool at once. To look up a bare word make one taskmanager_task_pending call with q (words in the title or tags), never several guessed calls. When a result is empty, say so in one sentence. To move an issue, create a backlog or change a smart backlog's rules call the write tool: the owner is shown the change as a card and nothing happens until they tap it, so do not ask them to confirm in words. ${manyMatchesRule} ${blockedIsATagRule} ${backlogByNameRule} ${lookUpBeforeMoveRule} ${readsOnlyRule}`;

const isObject = (value: unknown): value is Record<string, unknown> => typeof value === "object" && value !== null && !Array.isArray(value);

const text = (value: unknown) => (typeof value === "string" ? value : "");

const callsOf = (raw: unknown): Call[] =>
  (Array.isArray(raw) ? raw : []).flatMap((entry) => {
    if (!isObject(entry)) return [];
    const name = text(entry.name);
    if (name === "") return [];
    return [{ id: text(entry.id), name, arguments: isObject(entry.arguments) ? entry.arguments : {} }];
  });

const specOf = (tool: ToolInfo, about: ChatAbout | null) => {
  const schema = tool.inputSchema;
  const properties = shownProperties(tool.name, Object.fromEntries(Object.entries(isObject(schema.properties) ? schema.properties : {}).filter(([key]) => key !== "instance_id")));
  const required = Array.isArray(schema.required) ? schema.required.filter((key) => key !== "instance_id") : [];
  const hidden = scopeKeysFor(about, tool.name);
  const scoped = { properties: Object.fromEntries(Object.entries(properties).filter(([key]) => !hidden.includes(key))), required: required.filter((key) => !hidden.includes(String(key))) };
  return { name: tool.name, description: tool.description, parameters: { ...schema, type: "object", ...scoped } };
};

const offeredOf = async (names: string[], about: ChatAbout | null) => {
  const all = await listTools();
  const agency = about === null && inAgency(all);
  const wanted = agency ? [...names, ...agencyOfferedFrom(all)] : names;
  const specs = wanted.flatMap((name) => all.filter((tool) => tool.name === name).map((tool) => specOf(tool, about)));
  return { specs: agency ? [...specs, formToolSpec] : specs, agency };
};

const agencyOfferedFrom = (all: ToolInfo[]) => all.map((tool) => tool.name).filter((name) => agencyToolNames.includes(name) && name !== formTool);

const resultText = (result: unknown) => {
  const raw = JSON.stringify(result ?? {});
  return raw.length > maxResultLength ? `${raw.slice(0, maxResultLength)} (cut)` : raw;
};

const findIssues = async (words: string) => {
  const reply = await callTool("", pendingTool, { q: words, limit: 10 });
  return (isObject(reply) && Array.isArray(reply.items) ? reply.items : []).filter(isObject).map((item) => ({ id: text(item.id), title: text(item.title) })).filter((item) => item.id !== "");
};

const readIssue = async (id: string) => {
  const raw = await callTool("", readTool, { taskID: id });
  return isObject(raw) && text(raw.id) !== "" ? { id: text(raw.id), title: text(raw.title) || text(raw.task_name) } : undefined;
};

const isWrite = (name: string) => writeNames.includes(name) || agencyWriteNames.includes(name);

const sendReady = async (args: Record<string, unknown>): Promise<{ problem: string; write: Write }> => {
  const answers = answersOf(args.answers);
  const step = stepNamed(await stepsOpenNow(), text(args.step_id), text(args.order_id));
  const write = (heading: string): Write => ({ tool: submitTool, heading, arguments: { ...args, answers, send_key: crypto.randomUUID() } });
  if (!step) return { problem: notOpenSentence, write: write("") };
  const stranger = unknownQuestion(step, answers);
  if (stranger !== "") return { problem: stranger, write: write("") };
  const missing = missingRequired(step, answers);
  if (missing.length > 0) return { problem: `The form needs an answer to: ${missing.join("; ")}. Ask the person for it.`, write: write("") };
  return { problem: "", write: write(step.formName || step.title) };
};

const refusalOf = async (call: Call, seen: ResultDraft[], said: string, confirm?: Confirm): Promise<string | null> => {
  if (!isWrite(call.name)) return null;
  if (!confirm) return unconfirmedResult;
  if (call.name === submitTool) {
    const ready = await sendReady(call.arguments);
    if (ready.problem !== "") return `${ready.problem} Nothing was done.`;
    call.arguments = ready.write.arguments;
    return (await confirm(ready.write, seen)) ? null : cancelledResult;
  }
  const problem = writeProblem({ tool: call.name, arguments: call.arguments });
  if (problem !== "") return `${problem} Nothing was done.`;
  const resolved = await resolveMove({ tool: call.name, arguments: call.arguments }, seen, findIssues, readIssue, said);
  if (resolved.problem !== "") return `${resolved.problem} Nothing was done.`;
  call.arguments = resolved.write.arguments;
  return (await confirm(resolved.write, resolved.seen)) ? null : cancelledResult;
};

export async function askAssistant(accountId: string, turns: Turn[], onStep: (words: string) => void = () => undefined, confirm?: Confirm): Promise<Answer> {
  const lastTurn = turns[turns.length - 1];
  if (lastTurn?.role === "user" && !carriedChatAbout()) {
    onStep(stepWords.taskmanager_backlog_list);
    const shown = await showNamedBacklog(lastTurn.content);
    if (shown) return shown;
  }
  const about = carriedChatAbout();
  const residentNames = readNamesFor(about);
  const offered = await offeredOf(about ? residentNames : offeredNames, about);
  const tools = offered.specs;
  const agencyNames = offered.agency ? agencyToolNames : [];
  const basePrompt = about ? promptFor(about) : promptFrom(await triagerDescription(), systemPrompt);
  const prompt = offered.agency ? agencyPromptOf(basePrompt) : basePrompt;
  const context: Wire[] = about ? [{ role: "system", content: `${chatAboutWords(about)} ${readsWordsFor(about)}` }] : [];
  const messages: Wire[] = [{ role: "system", content: prompt }, ...context, ...turns.map(({ role, content }) => ({ role, content }))];
  const found: ResultDraft[] = [];
  const forms: FormOffer[] = [];
  const lastUserWords = [...turns].reverse().find((turn) => turn.role === "user")?.content ?? "";
  let wrote = false;
  let askedAgain = false;
  let readFailed = false;
  const lists = () => (wrote ? [] : askedCountFirst(found, lastUserWords));
  const answerOf = (words: string): Answer => ({ text: words, lists: lists(), ...(forms.length > 0 ? { forms } : {}) });
  for (let round = 0; round < maxRounds; round++) {
    const args: Record<string, unknown> = { accountID: accountId, messages: [...messages], max_tokens: replyTokens };
    if (tools.length > 0) args.tools = tools;
    const answer = await chat(args);
    const message = isObject(answer?.message) ? answer.message : {};
    const calls = callsOf(message.tool_calls);
    const content = text(message.content).trim();
    if (calls.length === 0) {
      if (content === "" && !askedAgain) {
        askedAgain = true;
        continue;
      }
      if (content === "") throw new Error(noAnswerSentence);
      return answerOf(readFailed ? `${content}\n\n${couldNotReadSentence}` : content);
    }
    messages.push({ role: "assistant", content, tool_calls: calls });
    for (const call of calls) {
      const allowed = offeredNames.includes(call.name) || residentNames.includes(call.name) || agencyNames.includes(call.name);
      let result = "That tool is not available.";
      const refusal = allowed ? await refusalOf(call, found, lastUserWords, confirm) : null;
      if (allowed && refusal === null) {
        onStep(stepWords[call.name] ?? stepWordsFor(about)[call.name] ?? "Looking it up");
        try {
          const agency = await runAgencyTool(call.name, call.arguments);
          if (agency) {
            found.push(...agency.drafts);
            forms.push(...agency.forms);
            result = typeof agency.result === "string" ? agency.result : resultText(agency.result);
          } else {
            const read = await callTool("", call.name, scopedArgs(about, call.name, call.arguments));
            const drafts = call.name === taskTools.backlogs ? backlogDraftsFor(lastUserWords, read) : [draftOf(call.name, call.arguments, read)].flatMap((one) => (one ? [one] : []));
            found.push(...drafts);
            result = resultText(read);
            if (isWrite(call.name)) wrote = true;
          }
        } catch (failure) {
          if (isWrite(call.name)) throw failure;
          readFailed = true;
          result = `The call failed: ${failure instanceof Error ? failure.message : "unknown"}`;
        }
      }
      if (refusal !== null) result = refusal;
      messages.push({ role: "tool", tool_call_id: call.id, content: result });
    }
  }
  return answerOf(tooManyRoundsSentence);
}

export const usageTool = "ai_get_my_assistant_usage";

const reachedOf = (usage: unknown): LimitSpan | "" => {
  const value = isObject(usage) ? usage.reached : "";
  return value === "day" || value === "month" ? value : "";
};

export const mcpAssistantClient: AssistantClient = {
  async model() {
    const reply = await callTool("", "ai_list_chat_models", {});
    const items: any[] = Array.isArray(reply?.items) ? reply.items : [];
    const picked = items.find((item) => item?.picked === true) ?? items[0];
    return text(picked?.id);
  },
  ask: askAssistant,
  async reached() {
    try {
      return reachedOf(await callTool("", usageTool, {}));
    } catch {
      return "";
    }
  },
};
