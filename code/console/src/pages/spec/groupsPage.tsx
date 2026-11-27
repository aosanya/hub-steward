import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import { listDisabledGroups } from "../../data/disabledGroups";
import { byName, matching } from "../../data/listView";
import { useI18n } from "../../i18n";
import { Empty, FilterBar, Stack, PageHeader } from "../../ui";
import { CreateGroupForm } from "./groupsCreate";
import { GroupDetail } from "./groupsDetail";
import { GroupsCards } from "./groupsTable";
import { GroupsTabs, TagsList } from "./groupsTags";
import type { Outcome } from "./sendAction";
import { rowsOf } from "./usersLoad";
import { useLoaded } from "../../shell/useLoaded";
import { PendingNote } from "./usersParts";
import { groupLine } from "./usersRead";

function TagsTab({ hubId }: { hubId: string }) {
  const { t } = useI18n();
  return (
    <>
      <PageHeader title={t("menu.groups")} />
      <div className="content">
        <Stack>
          <GroupsTabs hubId={hubId} current="tags" />
          <TagsList hubId={hubId} />
        </Stack>
      </div>
    </>
  );
}

export function GroupsPage({ hubId }: { hubId: string }) {
  const [params] = useSearchParams();
  const openId = params.get("open");
  if (!openId && params.get("tab") === "tags") return <TagsTab hubId={hubId} />;
  return <GroupsList hubId={hubId} openId={openId} />;
}

function GroupsList({ hubId, openId }: { hubId: string; openId: string | null }) {
  const { t } = useI18n();
  const { state, reload } = useLoaded(async () => {
    const [rows, disabled] = await Promise.all([rowsOf("groups", hubId), listDisabledGroups(hubId).catch((): string[] => [])]);
    return { lines: rows.map(groupLine), disabled: new Set(disabled) };
  }, [hubId]);
  const [creating, setCreating] = useState(false);
  const [waiting, setWaiting] = useState(false);
  const [search, setSearch] = useState("");

  const create = () => {
    setWaiting(false);
    setCreating(true);
  };
  const created = (result: Outcome) => {
    setCreating(false);
    setWaiting(result === "accepted");
    if (result === "done") reload();
  };

  if (state.kind === "loading") return <PageHeader title={t("menu.groups")} actions={openId ? [] : [{ label: t("groups.create"), icon: "plus", primary: true, onClick: create }]} />;

  if (openId) {
    const loaded = state.kind === "ready" ? state.value : undefined;
    const group = loaded?.lines.find((candidate) => candidate.id === openId);
    return (
      <>
        <PageHeader title={group?.name ?? t("menu.groups")} />
        <div className="content">
          {group ? <GroupDetail hubId={hubId} group={group} disabled={loaded?.disabled.has(group.id) ?? false} onChanged={reload} /> : <Empty text={t(state.kind === "ready" ? "noRows" : "loadFailed")} failed={state.kind === "failed"} />}
        </div>
      </>
    );
  }

  return (
    <>
      <PageHeader title={t("menu.groups")} actions={[{ label: t("groups.create"), icon: "plus", primary: true, onClick: create }]} />
      <div className="content">
        <Stack>
          {waiting ? <PendingNote /> : null}
          {creating ? <CreateGroupForm hubId={hubId} onOutcome={created} onCancel={() => setCreating(false)} /> : null}
          <GroupsTabs hubId={hubId} current="groups" />
          {state.kind === "failed" ? (
            <Empty text={t("loadFailed")} failed />
          ) : (
            <>
              <FilterBar placeholder={t("groups.search")} chips={[]} search={search} onSearch={setSearch} />
              <GroupsCards
                hubId={hubId}
                disabled={state.value.disabled}
                lines={byName(
                  matching(state.value.lines, (line) => [line.name, line.aiRole], search),
                  (line) => line.name,
                )}
              />
            </>
          )}
        </Stack>
      </div>
    </>
  );
}
