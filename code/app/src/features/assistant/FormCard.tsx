import { Button } from "../../shared/ui/Button";
import { Card } from "../../shared/ui/Card";
import { ListRow, Rows } from "../../shared/ui/ListRow";
import type { FormOffer } from "./agencyReads";
import { useOpenStep } from "./AgencyResults";

export const openFormWords = "Open the form";

export function FormCard({ offer }: { offer: FormOffer }) {
  const open = useOpenStep();
  return (
    <Card title={offer.title}>
      {offer.answers.length > 0 ? (
        <Rows>
          {offer.answers.map((one) => (
            <ListRow key={one.prompt} title={one.prompt} meta={one.answer} />
          ))}
        </Rows>
      ) : null}
      <Button kind="primary" onClick={() => open({ id: offer.stepId, orderId: offer.orderId })}>
        {openFormWords}
      </Button>
    </Card>
  );
}
