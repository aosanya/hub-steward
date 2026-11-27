import { useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { useBackOrHome } from "../../app/useBackOrHome";
import { openAgencyId } from "../../shared/wakala/openAgency";
import { useLanguage } from "../../shared/language/language";
import { filled } from "../../features/risks/labels";
import { doSomethingPath, routes } from "../../app/routes";
import { Button } from "../../shared/ui/Button";
import { Card } from "../../shared/ui/Card";
import { LoadFailed, LoadingLine } from "../../shared/ui/LoadState";
import { Shell } from "../../app/Shell";
import { agree, readInForce, readMine, versionNumber, withdraw, type ConsentText, type MyConsent } from "./api";
import { settle, unsettle } from "./settled";
import "./consent.css";

type Loaded = { kind: "loading" } | { kind: "unreached" } | { kind: "ready"; consent: ConsentText; mine: MyConsent };
type Failure = "none" | "agree" | "withdraw";

const returnPath = (state: unknown, agencyId: string) => {
  const from = (state as { from?: unknown } | null)?.from;
  const own = `/a/${agencyId}/`;
  return typeof from === "string" && from.startsWith(own) && !from.startsWith(routes.consent.pathIn(agencyId, {})) ? from : doSomethingPath();
};

export function ConsentPage() {
  const { words } = useLanguage();
  const navigate = useNavigate();
  const { state } = useLocation();
  const goBack = useBackOrHome();
  const agencyId = openAgencyId();
  const [loaded, setLoaded] = useState<Loaded>({ kind: "loading" });
  const [failure, setFailure] = useState<Failure>("none");

  useEffect(() => {
    let live = true;
    Promise.all([readInForce(agencyId), readMine(agencyId)])
      .then(([consent, mine]) => live && setLoaded(consent ? { kind: "ready", consent, mine } : { kind: "unreached" }))
      .catch(() => live && setLoaded({ kind: "unreached" }));
    return () => {
      live = false;
    };
  }, [agencyId]);

  const showing = (consent: ConsentText, mine: MyConsent) => {
    setFailure("none");
    setLoaded({ kind: "ready", consent, mine });
  };

  const give = async (consent: ConsentText, was: MyConsent) => {
    try {
      await agree(agencyId);
      settle(agencyId);
      if (was === "none") navigate(returnPath(state, agencyId), { replace: true });
      else showing(consent, "agreed");
    } catch {
      setFailure("agree");
    }
  };

  const takeBack = async (consent: ConsentText) => {
    try {
      await withdraw(agencyId);
      unsettle(agencyId);
      showing(consent, "withdrawn");
    } catch {
      setFailure("withdraw");
    }
  };

  if (loaded.kind !== "ready") {
    return (
      <Shell tabless title={words.consentTitle}>
        {loaded.kind === "loading" ? <LoadingLine words={words.consentLoading} /> : <LoadFailed words={words.consentUnreached} />}
      </Shell>
    );
  }

  const { consent, mine } = loaded;
  const sub =
    mine === "agreed"
      ? filled(words.consentAgreedTo, { version: versionNumber(consent.version) })
      : mine === "withdrawn"
        ? words.consentWithdrew
        : undefined;
  const back = mine === "none" ? undefined : goBack;

  return (
    <Shell tabless title={words.consentTitle} sub={sub} onBack={back}>
      <div className="consent-column">
        <Card>
          {consent.clauses.map((clause) => (
            <p key={clause} className="consent-text">
              {clause}
            </p>
          ))}
        </Card>
        {mine === "agreed" ? (
          <Button onClick={() => takeBack(consent)}>{words.consentWithdraw}</Button>
        ) : (
          <Button kind="primary" onClick={() => give(consent, mine)}>
            {mine === "none" ? words.consentAgree : words.consentAgreeAgain}
          </Button>
        )}
        {failure !== "none" ? (
          <p className="note" role="alert">
            {failure === "agree" ? words.consentNotSaved : words.consentNotWithdrawn}
          </p>
        ) : null}
      </div>
    </Shell>
  );
}
