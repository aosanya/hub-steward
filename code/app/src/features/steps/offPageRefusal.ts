import type { StepRefused } from "./api";

const namedQuestion = /the (?:question|detail) "((?:\\.|[^"\\])*)"/;

const questionNamedIn = (sentence: string) => namedQuestion.exec(sentence)?.[1].replace(/\\(.)/g, "$1");

export const namesQuestionOffPage = (refused: StepRefused, onPage: { prompt: string }[]) => {
  const named = refused.reason === "invalid" ? questionNamedIn(refused.sentence) : undefined;
  return named !== undefined && !onPage.some((question) => question.prompt === named);
};
