import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { chattingInARoom, endInAgencies, farmers, openApp, startInAgencies, stubWakala, where } from "../../journeys/inAgency.test-support";
import { words } from "../../shared/language/words";
import { swahili } from "../../shared/language/swahili";
import { settle, unsettle } from "./settled";

const sheet = "We keep your answers and messages so the council can hear what residents think.";

const published = { version: "v3", language: "en", clauses: [{ key: "consent", text: sheet }] };

const homePath = `/a/${farmers.id}/home`;
const consentPath = `/a/${farmers.id}/consent`;
const doSomethingPath = `/a/${farmers.id}/do-something`;
const chatPath = `/a/${farmers.id}/chat`;
const roomPath = `/a/${farmers.id}/chat/r1/threads?from=list`;

const layered = [
  "Working together in this agency",
  "We keep three things.\n1. Messages\n2. Tenders\n3. You write",
];
const layeredText = { version: "v1", language: "en", clauses: layered.map((text, index) => ({ key: `c${index}`, text })) };

const neverAgreed = {
  custody_get_my_consent: () => ({ status: "none" }),
  custody_get_in_force_consent: () => published,
  custody_agree_consent: () => ({ id: "c1", mechanics_version_id: "v3" }),
};

beforeEach(() => {
  window.localStorage.clear();
  startInAgencies();
  unsettle(farmers.id);
});

afterEach(endInAgencies);

describe("the Consent screen on first opening a hub", () => {
  it("shows the in-force text with one Agree button and no tab bar before the tabs", async () => {
    stubWakala(neverAgreed);
    openApp(homePath);
    expect(await screen.findByText(sheet)).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: words.consentTitle })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: words.consentAgree })).toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Main" })).toBeNull();
    expect(where()).toBe(consentPath);
  });

  it("records the agreement for the hub and lands on the page the resident opened", async () => {
    const wakala = stubWakala(neverAgreed);
    openApp(homePath);
    await userEvent.click(await screen.findByRole("button", { name: words.consentAgree }));
    await waitFor(() => expect(where()).toBe(homePath));
    expect(wakala.named("custody_agree_consent")).toHaveLength(1);
    expect(wakala.named("custody_agree_consent")[0].instance).toBe(farmers.id);
  });

  it("returns to the Chat the resident was opening when they agree", async () => {
    stubWakala({ ...chattingInARoom, ...neverAgreed });
    openApp(chatPath);
    await userEvent.click(await screen.findByRole("button", { name: words.consentAgree }));
    await waitFor(() => expect(where()).toBe(chatPath));
  });

  it("returns to the deep page, with its query, the resident was opening when they agree", async () => {
    stubWakala({ ...chattingInARoom, ...neverAgreed });
    openApp(roomPath);
    await userEvent.click(await screen.findByRole("button", { name: words.consentAgree }));
    await waitFor(() => expect(where()).toBe(roomPath));
  });

  it("keeps the line breaks and numbered lines of a clause", async () => {
    stubWakala({ ...neverAgreed, custody_get_in_force_consent: () => layeredText });
    openApp(homePath);
    const text = await screen.findByText((_, node) => node?.tagName === "P" && node.textContent === layered[1]);
    expect(text).toHaveClass("consent-text");
    expect(text.textContent).toBe(layered[1]);
  });

  it("puts the text and the one Agree button in a readable column", async () => {
    stubWakala(neverAgreed);
    openApp(homePath);
    const agree = await screen.findByRole("button", { name: words.consentAgree });
    const column = agree.closest(".consent-column");
    expect(column).not.toBeNull();
    expect(column).toContainElement(screen.getByText(sheet));
  });

  it("lands on Do Something when the consent screen was opened directly", async () => {
    stubWakala(neverAgreed);
    openApp(consentPath);
    await userEvent.click(await screen.findByRole("button", { name: words.consentAgree }));
    await waitFor(() => expect(where()).toBe(doSomethingPath));
  });

  it("does not ask again once the resident has agreed, wherever they go next", async () => {
    const wakala = stubWakala(neverAgreed);
    openApp(homePath);
    await userEvent.click(await screen.findByRole("button", { name: words.consentAgree }));
    const askedBeforeAgreeing = wakala.named("custody_get_my_consent").length;
    await waitFor(() => expect(where()).toBe(homePath));
    expect(screen.queryByRole("heading", { name: words.consentTitle })).toBeNull();
    expect(wakala.named("custody_get_my_consent")).toHaveLength(askedBeforeAgreeing);
  });

  it("asks again after a withdrawal", async () => {
    stubWakala({ ...neverAgreed, custody_get_my_consent: () => ({ status: "withdrawn" }) });
    openApp(homePath);
    expect(await screen.findByRole("button", { name: words.consentAgreeAgain })).toBeInTheDocument();
    expect(where()).toBe(consentPath);
  });

  it("goes straight to the tabs when the resident has already agreed", async () => {
    const wakala = stubWakala({ ...neverAgreed, custody_get_my_consent: () => ({ status: "agreed" }) });
    openApp(homePath);
    await waitFor(() => expect(wakala.named("custody_get_my_consent")).toHaveLength(1));
    await waitFor(() => expect(screen.getByRole("navigation", { name: "Main" })).toBeInTheDocument());
    expect(where()).toBe(homePath);
    expect(wakala.named("custody_agree_consent")).toHaveLength(0);
  });

  it("does not stop a resident when no consent text is published yet", async () => {
    stubWakala({ ...neverAgreed, custody_get_in_force_consent: () => ({}) });
    openApp(homePath);
    await waitFor(() => expect(screen.getByRole("navigation", { name: "Main" })).toBeInTheDocument());
    expect(where()).toBe(homePath);
  });

  it("says the consent was not recorded when the hub refuses it, and stays on the screen", async () => {
    stubWakala({
      ...neverAgreed,
      custody_agree_consent: () => {
        throw new Error("no mechanics version");
      },
    });
    openApp(homePath);
    await userEvent.click(await screen.findByRole("button", { name: words.consentAgree }));
    expect(await screen.findByRole("alert")).toHaveTextContent(words.consentNotSaved);
    expect(where()).toBe(consentPath);
  });

  it("reads the screen in the chosen language", async () => {
    window.localStorage.setItem("hub.language", "sw");
    stubWakala(neverAgreed);
    openApp(homePath);
    expect(await screen.findByRole("button", { name: swahili.consentAgree })).toBeInTheDocument();
  });
});

const standing = () => {
  let status = "agreed";
  return {
    ...neverAgreed,
    custody_get_my_consent: () => ({ status, mechanics_version_id: "m3" }),
    custody_agree_consent: () => {
      status = "agreed";
      return { id: "c2", mechanics_version_id: "m3" };
    },
    custody_withdraw_consent: () => {
      status = "withdrawn";
      return { status };
    },
  };
};

const openFromMenu = async () => {
  settle(farmers.id);
  openApp(homePath);
  await userEvent.click(await screen.findByRole("button", { name: "Menu" }));
  await userEvent.click(screen.getByRole("menuitem", { name: "Consent" }));
};

describe("the Consent entry in the Menu drawer", () => {
  it("opens the agreed screen: the version, the text and one Withdraw button", async () => {
    stubWakala(standing());
    await openFromMenu();
    expect(await screen.findByText(sheet)).toBeInTheDocument();
    expect(where()).toBe(consentPath);
    expect(screen.getByRole("heading", { name: words.consentTitle })).toBeInTheDocument();
    expect(screen.getByText("You agreed to version 3")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: words.consentWithdraw })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: words.consentAgree })).toBeNull();
    expect(screen.queryByRole("navigation", { name: "Main" })).toBeNull();
    expect(screen.getByRole("button", { name: "Menu" })).toBeInTheDocument();
  });

  it("withdraws for the hub and then offers Agree again under You withdrew your consent", async () => {
    const wakala = stubWakala(standing());
    await openFromMenu();
    await userEvent.click(await screen.findByRole("button", { name: words.consentWithdraw }));
    expect(await screen.findByText(words.consentWithdrew)).toBeInTheDocument();
    expect(wakala.named("custody_withdraw_consent")).toHaveLength(1);
    expect(wakala.named("custody_withdraw_consent")[0].instance).toBe(farmers.id);
    expect(screen.getByText(sheet)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: words.consentAgreeAgain })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: words.consentWithdraw })).toBeNull();
    expect(where()).toBe(consentPath);
  });

  it("agrees again and returns to the agreed screen without leaving it", async () => {
    const wakala = stubWakala(standing());
    await openFromMenu();
    await userEvent.click(await screen.findByRole("button", { name: words.consentWithdraw }));
    await userEvent.click(await screen.findByRole("button", { name: words.consentAgreeAgain }));
    expect(await screen.findByText("You agreed to version 3")).toBeInTheDocument();
    expect(wakala.named("custody_agree_consent")).toHaveLength(1);
    expect(screen.getByRole("button", { name: words.consentWithdraw })).toBeInTheDocument();
    expect(where()).toBe(consentPath);
  });

  it("says the consent was not withdrawn when the hub refuses it, and keeps Withdraw", async () => {
    stubWakala({
      ...standing(),
      custody_withdraw_consent: () => {
        throw new Error("refused");
      },
    });
    await openFromMenu();
    await userEvent.click(await screen.findByRole("button", { name: words.consentWithdraw }));
    expect(await screen.findByRole("alert")).toHaveTextContent(words.consentNotWithdrawn);
    expect(screen.getByRole("button", { name: words.consentWithdraw })).toBeInTheDocument();
  });

  it("takes the resident back to the screen they came from", async () => {
    stubWakala(standing());
    await openFromMenu();
    await userEvent.click(await screen.findByRole("button", { name: "Back" }));
    expect(where()).toBe(homePath);
  });
});
