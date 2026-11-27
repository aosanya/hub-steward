import { useEffect, useRef, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { openAgencyId } from "../../shared/wakala/openAgency";
import { useLoad } from "../../features/forms/useLoad";
import { mcpBacklogsClient, issuePath, CapTintScope, IssueCard } from "../backlogs";
import { backState } from "../../shared/ui/backTo";
import { Button } from "../../shared/ui/Button";
import { Card } from "../../shared/ui/Card";
import { ListRow, Rows } from "../../shared/ui/ListRow";
import { Segmented } from "../../shared/ui/Segmented";
import { assistantBackWords, chatTabWords, emptyResultsWords, labelOf, newResultsWords, backlogsView, openAllTarget, pageSize, resultsOf, resultsTabWords, showMoreWords, type ResultList } from "./results";
import { keepConversation, keptConversation, type Tab } from "./session";
import { SheetCards, StepRows } from "./AgencyResults";
import "./results.css";

export type { Tab };

export function useResults(items: { lists?: ResultList[] }[]) {
  const results = resultsOf(items);
  const [tab, setTab] = useState<Tab>(() => keptConversation().tab);
  const [picked, setPicked] = useState(() => keptConversation().picked);
  const [seen, setSeen] = useState(() => keptConversation().seen);
  const restored = useRef(results.some((one) => one.id === picked));
  const newest = results[0]?.id ?? "";
  useEffect(() => {
    if (restored.current) restored.current = false;
    else setPicked(newest);
  }, [newest]);
  useEffect(() => {
    if (tab === "results") setSeen(results.length);
  }, [tab, results.length]);
  useEffect(() => keepConversation({ tab, picked, seen }), [tab, picked, seen]);
  const pick = (id: string) => {
    setPicked(id);
    setTab("results");
  };
  return { results, tab, setTab, picked, setPicked, pick, unseen: tab === "chat" && results.length > seen };
}

export function ResultTabs({ tab, onTab, unseen }: { tab: Tab; onTab: (tab: Tab) => void; unseen: boolean }) {
  return (
    <Segmented
      label="Conversation"
      current={tab}
      onChange={onTab}
      items={[
        { id: "chat", label: chatTabWords },
        {
          id: "results",
          label: (
            <>
              {resultsTabWords}
              {unseen ? <i className="assistant-dot" role="img" aria-label={newResultsWords} /> : null}
            </>
          ),
        },
      ]}
    />
  );
}

export function ListEntries({ lists, onPick }: { lists: ResultList[]; onPick: (id: string) => void }) {
  return (
    <Rows>
      {lists.map((list) => (
        <ListRow key={list.id} title={labelOf(list)} end="›" onClick={() => onPick(list.id)} />
      ))}
    </Rows>
  );
}

type PanelProps = { results: ResultList[]; picked: string; onPick: (id: string) => void; onOpen?: (id: string) => void };

export function ResultsPanel({ results, picked, onPick, onOpen }: PanelProps) {
  const [visible, setVisible] = useState<Record<string, number>>({});
  const navigate = useNavigate();
  const here = useLocation();
  const list = results.find((one) => one.id === picked) ?? results[0];
  const unnamed = list?.issues.some((issue) => issue.backlog === "" && (issue.backlogId ?? "") !== "") ?? false;
  const cutShort = list !== undefined && list.view !== backlogsView && list.total > list.issues.length;
  const namesBacklog = cutShort && (list.filter?.backlog ?? "") !== "";
  const wanted = unnamed || namesBacklog;
  const backlogs = useLoad(() => (wanted ? mcpBacklogsClient.backlogs() : Promise.resolve([])), `result-backlogs:${openAgencyId()}:${wanted}`);
  const known = backlogs.state === "ready" ? backlogs.data : [];
  const names = new Map(known.map((one) => [one.id, one.name]));
  const target = list !== undefined && list.view !== backlogsView ? openAllTarget(list, known) : null;
  const openAll = target !== null && (cutShort || !target.whole) ? target : null;
  const open = onOpen ?? ((id: string) => navigate(issuePath(id), backState(here.pathname + here.search, assistantBackWords)));
  if (!list) {
    return (
      <Card>
        <p className="assistant-empty">{emptyResultsWords}</p>
      </Card>
    );
  }
  const shown = visible[list.id] ?? pageSize;
  const picker = (
    <label className="input">
      <select aria-label={resultsTabWords} value={list.id} onChange={(event) => onPick(event.target.value)}>
        {results.map((one) => (
          <option key={one.id} value={one.id}>
            {labelOf(one)}
          </option>
        ))}
      </select>
    </label>
  );
  if (list.sheet || list.steps) {
    return (
      <div className="assistant-results">
        {picker}
        {list.sheet ? <SheetCards sheet={list.sheet} /> : null}
        {list.steps ? (
          <Card title={labelOf(list)}>
            <StepRows steps={list.steps} />
          </Card>
        ) : null}
      </div>
    );
  }
  return (
    <div className="assistant-results">
      {picker}
      <Card title={labelOf(list)}>
        <CapTintScope issues={list.issues.slice(0, shown)}>
          <div className="issue-cards">
            {list.issues.slice(0, shown).map((issue) => (
              <IssueCard key={issue.id} issue={issue.backlog === "" ? { ...issue, backlog: names.get(issue.backlogId ?? "") ?? "" } : issue} chosen={[]} onOpen={() => open(issue.id)} />
            ))}
          </div>
        </CapTintScope>
        {list.total > list.issues.length ? <p className="assistant-count">{`Showing ${list.issues.length} of ${list.total}`}</p> : null}
        {list.issues.length > shown ? <Button onClick={() => setVisible({ ...visible, [list.id]: shown + pageSize })}>{showMoreWords}</Button> : null}
        {openAll ? (
          <>
            {openAll.note !== "" ? <p className="assistant-count">{openAll.note}</p> : null}
            <Button onClick={() => navigate(openAll.to, backState(here.pathname + here.search, assistantBackWords))}>{openAll.label}</Button>
          </>
        ) : null}
      </Card>
    </div>
  );
}
