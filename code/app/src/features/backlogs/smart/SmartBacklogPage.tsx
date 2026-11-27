import "./smartBacklog.css";
import { Fragment, useState } from "react";
import { useLocation, useNavigate, useParams, useSearchParams } from "react-router-dom";
import { mcpBacklogManageClient } from "../manage/api";
import { useMayManage } from "../manage/useMayManage";
import type { BacklogManageClient } from "../manage/types";
import { mcpBacklogsClient, type BacklogsClient, type Issue } from "../shared/api";
import { FilterBar } from "../shared/FilterBar";
import type { CapsClient } from "../caps/api";
import { CapTintScope } from "../caps/CapTintScope";
import type { TodoCountsClient } from "../todoCounts/api";
import { TodoCountScope } from "../todoCounts/TodoCountScope";
import { IssueCard } from "../shared/IssueCard";
import { effortPicker } from "../shared/effortPicker";
import { priorityPicker } from "../shared/priorityPicker";
import { issuesRefreshMs } from "../shared/refresh";
import { backlogAccessPath } from "../access/paths";
import { BoardColumns, columnsOf, stepsOfIssues, useView, ViewSwitch } from "../board";
import { backlogsHomePath, issuePath, queryParam, searchOf } from "../shared/paths";
import { countWords, narrowed } from "../shared/tags";
import { openAgencyId } from "../../../shared/wakala/openAgency";
import { useLanguage } from "../../../shared/language/language";
import { backState } from "../../../shared/ui/backTo";
import { SelectableIssueRow, SelectButton, selectingShell, SendBar, SendToBacklog, useSelection, useTargets } from "../send";
import { useLoad } from "../../../features/forms/useLoad";
import { Button } from "../../../shared/ui/Button";
import { ActionsMenu } from "../../../shared/ui/ActionsMenu";
import { EmptyCard, LoadFailed, LoadingLine } from "../../../shared/ui/LoadState";
import { Shell } from "../../../app/Shell";
import { mcpSmartBacklogClient } from "./api";
import { editRulesPath } from "./paths";
import { matchWords, ruleWords } from "./words";
import { ChatAboutBacklog } from "../shared/ChatAboutBacklog";
import { useMayReadRules } from "../rulebook/useMayReadRules";
import { useOpenRulebook } from "../rulebook/viewChoice";
import { RulesHead } from "./RulesHead";
import type { SmartBacklogClient } from "./types";

type Props = { client?: SmartBacklogClient; issues?: BacklogsClient; manage?: BacklogManageClient; capsClient?: CapsClient; todoCounts?: TodoCountsClient };

export function SmartBacklogPage({ client = mcpSmartBacklogClient, issues = mcpBacklogsClient, manage = mcpBacklogManageClient, capsClient, todoCounts }: Props) {
  const navigate = useNavigate();
  const here = useLocation();
  const { words } = useLanguage();
  const backlogId = useParams().backlogId ?? "";
  const [version, setVersion] = useState(0);
  const [sending, setSending] = useState(false);
  const [outcome, setOutcome] = useState("");
  const [view, chooseView] = useView();
  const mayReadRules = useMayReadRules();
  const openRulebook = useOpenRulebook();
  const [search, setSearch] = useSearchParams();
  const query = search.get(queryParam) ?? "";
  const selecting = useSelection();
  const targets = useTargets();
  const loaded = useLoad(async () => ({ backlog: await client.read(backlogId), rows: await issues.issues(backlogId), all: await issues.backlogs() }), `smart:${openAgencyId()}:${backlogId}:${version}`, issuesRefreshMs);
  const may = useMayManage(manage);
  const mayEdit = may.state === "ready" && may.data;
  const back = () => navigate(backlogsHomePath());
  if (loaded.state === "loading") return <Shell title="Backlog" onBack={back} backLabel={words.backBacklogs}><LoadingLine /></Shell>;
  if (loaded.state === "error") return <Shell title="Backlog" onBack={back} backLabel={words.backBacklogs}><LoadFailed words="This smart backlog could not be loaded." /></Shell>;
  const { backlog, rows: held, all } = loaded.data;
  const rows = narrowed(held, [], query);
  const priorityOf = priorityPicker(issues, () => setVersion((now) => now + 1));
  const effortOf = effortPicker(issues, () => setVersion((now) => now + 1));
  const rowOf = (issue: Issue) =>
    selecting.on ? (
      <SelectableIssueRow issue={issue} chosen={[]} selection={{ checked: selecting.has(issue.id), onChange: (checked) => selecting.toggle(issue.id, checked), label: `Select ${issue.title}` }} />
    ) : (
      <IssueCard issue={issue} chosen={[]} onPriority={priorityOf(issue)} onEffort={effortOf(issue)} onOpen={() => navigate(issuePath(issue.id), backState(here.pathname + here.search, backlog.name))} />
    );
  const edit = () => navigate(editRulesPath(backlogId));
  const canSend = targets.state === "ready" && targets.data.length > 0 && rows.length > 0;
  const shell = selecting.on
    ? selectingShell(selecting, rows.map((issue) => issue.id))
    : { title: backlog.name, onBack: back, backLabel: words.backBacklogs, action: canSend ? <SelectButton onStart={selecting.start} /> : undefined };
  return (
    <Shell {...shell} headEnd={mayEdit ? <ActionsMenu actions={[{ label: "Edit rules", onSelect: edit }, { label: "Change who has access", to: backlogAccessPath(backlogId) }]} /> : undefined} tabless={selecting.on}>
      <ChatAboutBacklog about={{ kind: "smart-backlog", id: backlogId, name: backlog.name, extra: { details: `${backlog.set.rules.map(ruleWords).join("; ")} (${matchWords(backlog.set.match).toLowerCase()})` } }} />
      <RulesHead set={backlog.set} />
      {held.length === 0 ? (
        <EmptyCard words="Nothing matches yet">{mayEdit ? <Button kind="primary" onClick={edit}>Edit rules</Button> : null}</EmptyCard>
      ) : (
        <>
          <FilterBar query={query} onQuery={(text) => setSearch(searchOf([], text), { replace: true })} count={countWords(rows.length, held.length, query.trim() !== "")} chosen={[]} onTag={() => undefined} />
          <ViewSwitch mayReadRules={mayReadRules} current={view} onChange={(next) => openRulebook(backlogId, next) || chooseView(next)} />
          <CapTintScope issues={rows} client={capsClient}>
            {rows.length === 0 ? <EmptyCard words="No issues match" /> : view === "board" ? (
              <TodoCountScope issues={rows} client={todoCounts}>
                <BoardColumns columns={columnsOf(stepsOfIssues(all, rows), rows)} renderCard={rowOf} />
              </TodoCountScope>
            ) : (
              <div className="issue-cards">{rows.map((issue) => <Fragment key={issue.id}>{rowOf(issue)}</Fragment>)}</div>
            )}
          </CapTintScope>
        </>
      )}
      {outcome && !selecting.on ? (
        <p className="sub" role="status">
          {outcome}
        </p>
      ) : null}
      {selecting.on ? <SendBar count={selecting.count} from={selecting.ids.map((id) => rows.find((one) => one.id === id)?.backlogId ?? "")} onSend={() => setSending(true)} /> : null}
      {sending ? (
        <SendToBacklog
          ids={selecting.ids}
          from={selecting.ids.map((id) => rows.find((one) => one.id === id)?.backlogId ?? "")}
          onClose={() => setSending(false)}
          onDone={(words, moved) => {
            setSending(false);
            selecting.cancel();
            setOutcome(words);
            if (moved > 0) setVersion((now) => now + 1);
          }}
        />
      ) : null}
    </Shell>
  );
}
