import type { ReactNode } from "react";
import { ListRow } from "../../shared/ui/ListRow";
import { Section } from "../../shared/ui/Section";
import { rowTitleOf, shownAnswerOf, type DeclaredRecord, type DeclaredRow } from "../menu/declaredRecord";

type Props = { record: DeclaredRecord; row: DeclaredRow; position?: number; foot?: ReactNode; after?: ReactNode };

const noAnswer = "—";

export function HomeRowFacts({ record, row, position = 1, foot, after }: Props) {
  return (
    <div className="person-page">
      <div className="title-block">
        <h1 className="person-name">{rowTitleOf(record, row, position)}</h1>
      </div>
      <div className="sections">
        <Section
          word={record.name}
          plain
          all
          counted={false}
          foot={foot}
          rows={record.questions.map((question) => <ListRow key={question.prompt} title={question.prompt} meta={shownAnswerOf(question, row) || noAnswer} />)}
        />
        {after}
      </div>
    </div>
  );
}
