import { useLocation, useNavigate } from "react-router-dom";
import { rowTitleOf, shownAnswerOf } from "../../app/menu/declaredRecord";
import { routes } from "../../app/routes";
import { Card } from "../../shared/ui/Card";
import { ListRow, Rows } from "../../shared/ui/ListRow";
import type { MemberStep } from "../steps/api";
import { useAssistantWords } from "./assistantWords";
import type { Sheet } from "./results";

export const stepPathOf = (step: { id: string; orderId?: string }) => routes.step.path({ stepId: step.id }, step.orderId ? { order: step.orderId } : undefined);

export const useOpenStep = () => {
  const navigate = useNavigate();
  const here = useLocation();
  const { name } = useAssistantWords(null);
  return (step: { id: string; orderId?: string }) => navigate(stepPathOf(step), { state: { from: { path: here.pathname + here.search, title: name } } });
};

export function SheetCards({ sheet }: { sheet: Sheet }) {
  return (
    <>
      {sheet.rows.map((row, at) => {
        const title = rowTitleOf(sheet.record, row, at + 1);
        return (
          <Card key={row.id} title={title}>
            <Rows>
              {sheet.record.questions
                .filter((question) => shownAnswerOf(question, row) !== "" && shownAnswerOf(question, row) !== title)
                .map((question) => (
                  <ListRow key={question.prompt} title={question.prompt} meta={shownAnswerOf(question, row)} />
                ))}
            </Rows>
          </Card>
        );
      })}
    </>
  );
}

export function StepRows({ steps }: { steps: MemberStep[] }) {
  const open = useOpenStep();
  return (
    <Rows>
      {steps.map((step) => (
        <ListRow key={`${step.id}:${step.orderId}`} title={step.formName || step.title} meta={[step.workflowName, step.state === "waiting" ? "Waiting for you" : ""]} end="›" onClick={() => open(step)} />
      ))}
    </Rows>
  );
}
