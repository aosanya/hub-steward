import { useState } from "react";
import { hubPath } from "../../api";
import { byName, matching } from "../../data/listView";
import { listCountedTags, type CountedTag } from "../../data/tags";
import { useI18n } from "../../i18n";
import { useLoaded } from "../../shell/useLoaded";
import { Card, Chip, Detail, Empty, FilterBar, Icon, Stack, Tabs } from "../../ui";

export type GroupsTab = "groups" | "tags";

export const tagsTabPath = (hubId: string) => hubPath(hubId, "groups") + "?tab=tags";

export function GroupsTabs({ hubId, current }: { hubId: string; current: GroupsTab }) {
  const { t } = useI18n();
  return (
    <Tabs
      items={[
        { to: hubPath(hubId, "groups"), label: t("menu.groups"), current: current === "groups" },
        { to: tagsTabPath(hubId), label: t("groups.tabTags"), current: current === "tags" },
      ]}
    />
  );
}

function SystemChip() {
  const { t } = useI18n();
  return (
    <Chip kind="mute">
      <Icon name="lock" size={12} />
      {t("tags.system")}
    </Chip>
  );
}

function TagCard({ tag }: { tag: CountedTag }) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  return (
    <Card title={tag.name} open={open} onToggle={() => setOpen(!open)} actions={tag.system ? <SystemChip /> : undefined}>
      <Detail
        pairs={[
          [t("tags.groups"), String(tag.groups)],
          [t("tags.rows"), tag.system ? t("tags.everyRow") : String(tag.rows)],
          [t("tags.backlogs"), tag.system ? t("tags.everyBacklog") : String(tag.backlogs)],
        ]}
      />
    </Card>
  );
}

const systemFirst = (tags: CountedTag[]) => [...tags.filter((tag) => tag.system), ...byName(tags.filter((tag) => !tag.system), (tag) => tag.name)];

export function TagsList({ hubId }: { hubId: string }) {
  const { t } = useI18n();
  const { state } = useLoaded(() => listCountedTags(hubId), [hubId]);
  const [search, setSearch] = useState("");
  if (state.kind === "loading") return null;
  if (state.kind === "failed") return <Empty text={t("loadFailed")} failed />;
  const shown = systemFirst(matching(state.value, (tag) => [tag.name], search));
  return (
    <>
      <FilterBar placeholder={t("tags.search")} chips={[]} search={search} onSearch={setSearch} />
      {shown.length === 0 ? (
        <Empty text={t("noRows")} />
      ) : (
        <Stack gap={20}>
          {shown.map((tag) => (
            <TagCard key={tag.id} tag={tag} />
          ))}
        </Stack>
      )}
    </>
  );
}
