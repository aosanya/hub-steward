import { useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Composer } from "../../features/chat/rooms/Composer";
import "../../features/chat/rooms/rooms.css";
import { useLoad } from "../../features/forms/useLoad";
import { mcpBacklogsClient, type BacklogsClient, BacklogViewCard, BacklogSummariesLoader, backlogViewKind } from "../backlogs";
import { chatListPath } from "../../app/routes";
import { carriedChatFrom, useCarriedChatAbout } from "../../app/chatAbout";
import { AboutLine } from "./AboutLine";
import { emptyWordsFor, placeholderFor } from "./aboutSubjects";
import { Button } from "../../shared/ui/Button";
import { Card } from "../../shared/ui/Card";
import { Chip } from "../../shared/ui/Chip";
import { EmptyCard } from "../../shared/ui/LoadState";
import { Markdown } from "../../shared/ui/Markdown";
import { Shell } from "../../app/Shell";
import { LimitReached, mcpAssistantClient, type AssistantClient, type LimitSpan } from "./api";
import { askPlaceholder, assistantName, useAssistantWords } from "./assistantWords";
import { ConfirmCard, useConfirmation } from "./ConfirmCard";
import { FormCard } from "./FormCard";
import { failureReason, slowWords } from "./failureReason";
import { OptionButtons } from "./OptionButtons";
import { splitOptions } from "./optionLines";
import { answerAfter, historyUpTo, markSent, nextQueued, requeueUnanswered, withoutItem, type Item } from "./queue";
import { ListEntries, ResultsPanel, ResultTabs, useResults } from "./ResultsPanel";
import { questionOptions, viewsOf, withIds } from "./results";
import { keepConversation, keptConversation } from "./session";
import "./assistant.css";

export { askPlaceholder, assistantName, useAssistantWords };

export const unavailableWords = "The assistant is not available yet.";

export const dayLimitWords = "You have used today's share of the assistant. It comes back tomorrow.";

export const monthLimitWords = "You have used this month's share of the assistant. It comes back on the 1st.";

const limitWords: Record<LimitSpan, string> = { day: dayLimitWords, month: monthLimitWords };

export const failedWords = "That did not work. Try again.";

export const workingWords = "Looking it up";

export const retryWords = "Try again";

export const slowAfter = 60_000;

export const queuedWords = "Queued";

export const unqueueWords = "Remove from the queue";

export const emptyWords = "I can read the backlogs: issues, steps, tags and what waits on what. In an agency I can also read its records and your open steps, and open a step's form for you. I cannot read anything else.";

export const askPlaceholderAbout = (name: string) => `Ask about ${name}`;

export const emptyWordsAbout = (name: string) => `Ask about ${name}: bills, holdings, applications and raised items.`;

type Phase = "idle" | "working" | "failed";

function Who() {
  const { name } = useAssistantWords(useCarriedChatAbout());
  return (
    <span className="rm-who">
      <b>{name}</b>
      <Chip>Agent</Chip>
    </span>
  );
}

function Working({ step }: { step: string }) {
  return (
    <div className="rm-msg" role="status">
      <Who />
      <div className="rm-bubble">
        <span className="assistant-working">
          <span className="assistant-dots" aria-hidden="true">
            <i />
            <i />
            <i />
          </span>
          {workingWords}
        </span>
        {step ? <span className="assistant-step">{step}</span> : null}
      </div>
    </div>
  );
}

function Failed({ retry, reason }: { retry: () => void; reason: string }) {
  return (
    <div className="rm-msg" role="alert">
      <Who />
      <div className="rm-bubble">
        <p>{failedWords}</p>
        {reason === "" ? null : <p className="assistant-reason">{reason}</p>}
        <Button onClick={retry}>{retryWords}</Button>
      </div>
    </div>
  );
}

const optionsOf = (item: Item) => {
  const written = splitOptions(item.content).options;
  return written.length > 0 ? written : questionOptions(item.content, item.lists ?? []);
};

type BubblesProps = { items: Item[]; phase: Phase; current: number; step: string; reason: string; retry: () => void; pick: (id: string) => void; unqueue: (id: number) => void; ask: (words: string) => void };

function Bubbles({ items, phase, current, step, reason, retry, pick, unqueue, ask }: BubblesProps) {
  return (
    <div className="rm-thread">
      {items.map((item) => (
        <div key={item.id} className="rm-entry">
          {item.role === "user" ? (
            <div className="rm-msg mine">
              <span className="rm-who">
                <b>You</b>
                {item.queued ? (
                  <>
                    <span className="assistant-queued">{queuedWords}</span>
                    <button type="button" className="assistant-unqueue" aria-label={`${unqueueWords}: ${item.content}`} onClick={() => unqueue(item.id)}>
                      ×
                    </button>
                  </>
                ) : null}
              </span>
              <p className="rm-bubble">{item.content}</p>
            </div>
          ) : (
            <div className="rm-msg">
              <Who />
              <div className="rm-bubble">
                <Markdown text={splitOptions(item.content).text} />
              </div>
              {(item.forms ?? []).map((offer) => (
                <FormCard key={`${offer.stepId}:${offer.orderId}`} offer={offer} />
              ))}
              {(item.views ?? []).map((view) => (
                <BacklogViewCard key={view} targetId={view} />
              ))}
              {item === items[items.length - 1] && optionsOf(item).length > 0 ? <OptionButtons options={optionsOf(item)} onPick={ask} /> : null}
              {item.lists && item.lists.length > 0 ? <ListEntries lists={item.lists} onPick={pick} /> : null}
            </div>
          )}
          {item.id === current && phase === "working" ? <Working step={step} /> : null}
          {item.id === current && phase === "failed" ? <Failed retry={retry} reason={reason} /> : null}
        </div>
      ))}
    </div>
  );
}

export function AssistantPage({ client = mcpAssistantClient, timeoutMs = slowAfter, backlogs = mcpBacklogsClient }: { client?: AssistantClient; timeoutMs?: number; backlogs?: BacklogsClient }) {
  const navigate = useNavigate();
  const about = useCarriedChatAbout();
  const assistantWords = useAssistantWords(about);
  const model = useLoad(() => client.model(), "assistant/model");
  const [items, setItems] = useState<Item[]>(() => requeueUnanswered(keptConversation().items));
  const [phase, setPhase] = useState<Phase>("idle");
  const [current, setCurrent] = useState(0);
  const [step, setStep] = useState("");
  const [reason, setReason] = useState("");
  const [limit, setLimit] = useState<LimitSpan | "">("");
  const confirmation = useConfirmation();
  const run = useRef(0);
  const last = useRef(keptConversation().last);
  const end = useRef<HTMLDivElement>(null);
  const found = useResults(items);
  const pickedNow = useRef(found.picked);
  pickedNow.current = found.picked;
  useEffect(() => keepConversation({ items, last: last.current }), [items]);
  const [answered, setAnswered] = useState(0);
  const accountId = model.state === "ready" ? model.data : "";
  const unavailable = model.state === "error" || (model.state === "ready" && accountId === "");
  useEffect(() => {
    end.current?.scrollIntoView?.({ block: "end" });
  }, [items, phase, step, found.tab, confirmation.pending]);
  useEffect(() => {
    let current = true;
    void Promise.resolve(client.reached?.())
      .then((span) => current && span && setLimit(span))
      .catch(() => undefined);
    return () => {
      current = false;
    };
  }, [client, answered]);
  const answerTo = async (history: Item[], id: number) => {
    const mine = ++run.current;
    setCurrent(id);
    setPhase("working");
    setStep("");
    let timer: ReturnType<typeof setTimeout> | undefined;
    let abandoned = false;
    let lastStep = "";
    let giveUp: () => void = () => undefined;
    const tooSlow = new Promise<never>((_, reject) => {
      giveUp = () => {
        abandoned = true;
        reject(new Error("slow"));
      };
    });
    const startTimer = () => {
      clearTimeout(timer);
      timer = setTimeout(giveUp, timeoutMs);
    };
    startTimer();
    const confirmWrite: typeof confirmation.confirm = async (write, seen) => {
      if (abandoned || mine !== run.current) return false;
      clearTimeout(timer);
      const confirmed = await confirmation.confirm(write, seen);
      startTimer();
      return confirmed;
    };
    try {
      const answer = await Promise.race([client.ask(accountId, historyUpTo(history, id, pickedNow.current), (words) => {
        if (mine !== run.current) return;
        lastStep = words;
        startTimer();
        setStep(words);
      }, confirmWrite), tooSlow]);
      if (mine !== run.current) return;
      last.current += 1;
      setItems((now) => answerAfter(now, id, { id: last.current, role: "assistant", content: answer.text, lists: withIds(answer.lists ?? [], last.current), views: viewsOf(answer.lists ?? []), ...(answer.forms && answer.forms.length > 0 ? { forms: answer.forms } : {}) }));
      setPhase("idle");
      setAnswered((count) => count + 1);
    } catch (failure) {
      if (mine !== run.current) return;
      if (failure instanceof LimitReached) {
        setLimit(failure.span);
        setItems((now) => now.filter((item) => !item.queued));
        setPhase("idle");
      } else {
        const reason = failureReason(failure);
        setReason(lastStep !== "" && reason === slowWords ? `${reason} The last thing it was doing: ${lastStep}.` : reason);
        setPhase("failed");
      }
    } finally {
      clearTimeout(timer);
    }
  };
  useEffect(() => {
    if (phase !== "idle" || accountId === "" || limit !== "") return;
    const next = nextQueued(items);
    if (!next) return;
    const sent = markSent(items, next.id);
    setItems(sent);
    void answerTo(sent, next.id);
  }, [items, phase, accountId, limit]);
  const send = async (body: string) => {
    last.current += 1;
    setItems((now) => [...now, { id: last.current, role: "user", content: body, queued: true }]);
  };
  return (
    <Shell title={assistantWords.name} backLabel={carriedChatFrom() ? "Back" : "Chat"} tabless onBack={() => navigate(carriedChatFrom() || chatListPath())}>
      <AboutLine />
      {unavailable ? <EmptyCard words={unavailableWords} /> : null}
      {!unavailable ? (
        <div className="assistant-panel">
          <ResultTabs tab={found.tab} onTab={found.setTab} unseen={found.unseen} />
          {found.tab === "results" ? (
            <ResultsPanel results={found.results} picked={found.picked} onPick={found.setPicked} />
          ) : (
            <Card>
              {items.length === 0 ? (
                <p className="assistant-empty">{about ? emptyWordsFor(about) : emptyWords}</p>
              ) : (
                <BacklogSummariesLoader kinds={items.some((item) => (item.views ?? []).length > 0) ? [backlogViewKind] : []} client={backlogs}>
                  <Bubbles items={items} phase={phase === "working" && confirmation.pending ? "idle" : phase} current={current} step={step} reason={reason} retry={() => void answerTo(items, current)} pick={found.pick} unqueue={(id) => setItems((now) => withoutItem(now, id))} ask={(words) => void send(words)} />
                </BacklogSummariesLoader>
              )}
              {confirmation.pending ? <ConfirmCard write={confirmation.pending.write} settle={confirmation.pending.settle} held={[...found.results, ...confirmation.pending.seen]} client={backlogs} /> : null}
              <div ref={end} />
            </Card>
          )}
          {limit !== "" ? <EmptyCard words={limitWords[limit]} /> : null}
        </div>
      ) : null}
      {model.state === "ready" && !unavailable && limit === "" ? (
        <div className="assistant-compose">
          <Composer placeholder={about ? placeholderFor(about) : assistantWords.ask} onSend={send} focusOnArrival={about !== null} />
        </div>
      ) : null}
    </Shell>
  );
}
