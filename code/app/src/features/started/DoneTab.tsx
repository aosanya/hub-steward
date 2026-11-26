import { useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { openAgencyId } from "../../shared/wakala/openAgency";
import { useLoad } from "../forms/useLoad";
import { doneSources, newestFirst, type DoneClient, type DoneItem, type DonePage } from "./done";
import { useLanguage } from "../../shared/language/language";
import type { Words } from "../../shared/language/words";
import { Button } from "../../shared/ui/Button";
import { dateTimeWords, shortDayWords } from "../../shared/ui/days";
import { ListRow, Rows } from "../../shared/ui/ListRow";
import { EmptyCard, LoadFailed, LoadingLine } from "../../shared/ui/LoadState";

const allFailedWords = "Your finished tasks could not be loaded.";

const someFailedWords = "Some of your finished tasks could not be loaded.";

const nothingFinishedWords = "Nothing finished yet";

const showMoreWords = "Show more";

const dayLine = (item: DoneItem) => shortDayWords(item.endedAt) ?? "";

const stateOf = (item: DoneItem, words: Words) => (item.sentBack ? words.doneSentBack : item.state);

const reasonLine = (item: DoneItem, words: Words) => {
  if (item.sentBack?.reason) return words.doneSentBackReason.replace("{at}", dateTimeWords(item.sentBack.at) ?? item.sentBack.at).replace("{reason}", item.sentBack.reason);
  if (item.note?.reason) return words.doneNoteReason.replace("{reason}", item.note.reason);
  return "";
};

function DoneRows({ items }: { items: DoneItem[] }) {
  const navigate = useNavigate();
  const backTo = useLocation().pathname;
  const { words } = useLanguage();
  return (
    <Rows>
      {items.map((item) => (
        <ListRow
          key={item.id}
          title={item.title || item.workflow}
          meta={[[item.workflow, stateOf(item, words)].filter(Boolean).join(" · "), dayLine(item), reasonLine(item, words)]}
          end={item.path ? "›" : undefined}
          onClick={item.path ? () => navigate(item.path, { state: { backTo } }) : undefined}
        />
      ))}
    </Rows>
  );
}

function DonePages({ first, client }: { first: DonePage; client: DoneClient }) {
  const [page, setPage] = useState(first);
  const [reading, setReading] = useState(false);
  const readOn = async () => {
    setReading(true);
    const asked = doneSources.filter((source) => page.next?.[source] != null);
    const fresh: DonePage = await client.read(page.next).catch(() => ({ items: [], failed: asked, next: page.next }));
    setPage({ items: newestFirst([...page.items, ...fresh.items]), failed: fresh.failed, next: fresh.next });
    setReading(false);
  };
  const { items, failed, next } = page;
  if (items.length === 0 && failed.length > 0) return <LoadFailed words={someFailedWords} onRetry={readOn} />;
  if (items.length === 0 && next === null) return <EmptyCard words={nothingFinishedWords} />;
  return (
    <>
      <DoneRows items={items} />
      {failed.length > 0 ? <LoadFailed words={someFailedWords} onRetry={readOn} /> : null}
      {failed.length === 0 && next !== null ? (
        <Button onClick={readOn} disabled={reading}>
          {showMoreWords}
        </Button>
      ) : null}
    </>
  );
}

export function DoneTab({ client }: { client: DoneClient }) {
  const [attempt, setAttempt] = useState(0);
  const finished = useLoad(() => client.read(null), `done:${openAgencyId()}:${attempt}`);
  if (finished.state === "error") return <LoadFailed words={allFailedWords} onRetry={() => setAttempt(attempt + 1)} />;
  if (finished.state === "loading") return <LoadingLine />;
  return <DonePages first={finished.data} client={client} />;
}
