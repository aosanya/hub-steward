import { useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { openAgencyId } from "../../../shared/wakala/openAgency";
import { backlogAccessPath } from "../access/paths";
import { editBacklogPath, useMayManage, type BacklogManageClient } from "../manage";
import { mcpBacklogManageClient } from "../manage/api";
import { issuesPath } from "../shared/paths";
import { useLanguage } from "../../../shared/language/language";
import { useLoad } from "../../../features/forms/useLoad";
import { Button } from "../../../shared/ui/Button";
import { Chip } from "../../../shared/ui/Chip";
import { EmptyCard, LoadFailed, LoadingLine } from "../../../shared/ui/LoadState";
import { ListRow, Rows } from "../../../shared/ui/ListRow";
import { SectionHeading } from "../../../shared/ui/SectionHeading";
import { Shell } from "../../../app/Shell";
import { ChatAboutBacklog } from "../shared/ChatAboutBacklog";
import { issuesWords } from "../shared/tags";
import { mcpBacklogPageClient, type BacklogPageClient } from "./api";
import { ReachTagsSection } from "./ReachTagsSection";

const stepsWords = (count: number) => `Backlog · ${count} ${count === 1 ? "step" : "steps"}`;

type Props = { client?: BacklogPageClient; manage?: BacklogManageClient };

export function BacklogPage({ client = mcpBacklogPageClient, manage = mcpBacklogManageClient }: Props) {
  const navigate = useNavigate();
  const { words } = useLanguage();
  const { backlogId = "" } = useParams();
  const [round, setRound] = useState(0);
  const loaded = useLoad(() => client.page(backlogId), `backlog-page:${openAgencyId()}:${backlogId}:${round}`);
  const mayManage = useMayManage(manage);
  const back = () => navigate(issuesPath(backlogId));

  if (loaded.state === "loading") {
    return (
      <Shell title="" onBack={back} backLabel={words.backList}>
        <LoadingLine />
      </Shell>
    );
  }
  if (loaded.state === "error" || !loaded.data) {
    return (
      <Shell title="" onBack={back} backLabel={words.backList}>
        <LoadFailed words="This could not be opened." />
      </Shell>
    );
  }

  const { name, steps, noStep, access, reach } = loaded.data;
  const addReachTag = client.addReachTag;
  const onAdd = addReachTag
    ? async (tagId: string) => {
        await addReachTag(backlogId, tagId);
        setRound((was) => was + 1);
      }
    : undefined;
  return (
    <Shell title={name} sub={stepsWords(steps.length)} onBack={back} backLabel={words.backList}>
      <ChatAboutBacklog about={{ kind: "backlog", id: backlogId, name }} />
      {mayManage.state === "ready" && mayManage.data ? <Button to={editBacklogPath(backlogId)}>Edit this backlog</Button> : null}
      <SectionHeading>Steps, in order</SectionHeading>
      <Rows>
        {steps.map((step) => (
          <ListRow key={step.name} title={step.name} end={issuesWords(step.issues)} />
        ))}
        {noStep > 0 ? <ListRow key="no-step" title="No step" end={issuesWords(noStep)} /> : null}
      </Rows>
      {reach ? <ReachTagsSection reach={reach} onAdd={onAdd} /> : null}
      {access ? (
        <>
          <SectionHeading>Who has access</SectionHeading>
          {access.restricted ? (
            <Rows>
              {access.groups.map((group) => (
                <ListRow key={group.name} title={group.name} end={<Chip tone={group.level === "Can see" ? undefined : "accent"}>{group.level}</Chip>} />
              ))}
            </Rows>
          ) : (
            <EmptyCard words="Nobody is restricted yet." />
          )}
          {access.restricted && access.groups.length === 1 ? <EmptyCard words="No other groups have access." /> : null}
        </>
      ) : null}
      {mayManage.state === "ready" && mayManage.data ? <Button to={backlogAccessPath(backlogId)}>Change who has access</Button> : null}
      <p className="sub">A group that can edit can also move and see.</p>
    </Shell>
  );
}
