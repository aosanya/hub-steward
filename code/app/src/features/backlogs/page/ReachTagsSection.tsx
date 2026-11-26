import { useState } from "react";
import { Button } from "../../../shared/ui/Button";
import { EmptyCard } from "../../../shared/ui/LoadState";
import { ListRow, Rows } from "../../../shared/ui/ListRow";
import { SectionHeading } from "../../../shared/ui/SectionHeading";
import type { BacklogReach } from "./reachTags";

type Props = { reach: BacklogReach; onAdd?: (tagId: string) => Promise<void> };

export function ReachTagsSection({ reach, onAdd }: Props) {
  const [adding, setAdding] = useState("");
  const add = async (tagId: string) => {
    if (!onAdd) return;
    setAdding(tagId);
    try {
      await onAdd(tagId);
    } finally {
      setAdding("");
    }
  };
  return (
    <section aria-labelledby="reach-tags">
      <SectionHeading id="reach-tags">Reach tags</SectionHeading>
      {reach.tags.length > 0 ? (
        <Rows>
          {reach.tags.map((name) => (
            <ListRow key={name} title={name} />
          ))}
        </Rows>
      ) : (
        <EmptyCard words="This backlog carries no reach tag." />
      )}
      {onAdd && reach.addable.length > 0 ? (
        <Rows>
          {reach.addable.map((tag) => (
            <ListRow
              key={tag.id}
              title={tag.name}
              meta="A tag of your group"
              end={
                <Button aria-label={`Add ${tag.name}`} disabled={adding !== ""} onClick={() => void add(tag.id)}>
                  Add
                </Button>
              }
            />
          ))}
        </Rows>
      ) : null}
    </section>
  );
}
