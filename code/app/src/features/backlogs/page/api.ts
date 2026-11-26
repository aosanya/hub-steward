import { hubBacklogsOf, taskTools } from "../shared/api";
import { mcpBacklogAccessClient } from "../access/api";
import { levelWords, rowsOf } from "../access/levels";
import { callTool } from "../../../shared/wakala/mcp";
import { addReachTag, readReachTags, type BacklogReach } from "./reachTags";

export type PageStep = { name: string; issues: number };

export type AccessLevel = "Can edit" | "Can move" | "Can see";

export type PageGroup = { name: string; level: AccessLevel };

export type PageAccess = { restricted: boolean; groups: PageGroup[] };

export type BacklogPageData = { name: string; steps: PageStep[]; noStep: number; access?: PageAccess; reach?: BacklogReach };

export type BacklogPageClient = {
  page: (backlogId: string) => Promise<BacklogPageData | undefined>;
  addReachTag?: (backlogId: string, tagId: string) => Promise<void>;
};

const accessOf = async (backlogId: string): Promise<PageAccess | undefined> => {
  try {
    const [reading, groups] = await Promise.all([mcpBacklogAccessClient.read(backlogId), mcpBacklogAccessClient.groups()]);
    const rows = rowsOf(reading, groups);
    return { restricted: reading.ownerGroup !== "", groups: rows.map((row) => ({ name: row.name, level: levelWords(row.level) as AccessLevel })) };
  } catch {
    return undefined;
  }
};

export const mcpBacklogPageClient: BacklogPageClient = {
  async page(backlogId) {
    const found = hubBacklogsOf(await callTool("", taskTools.backlogs, {})).find((one) => one.id === backlogId);
    if (!found) return undefined;
    const atSteps = found.steps.reduce((sum, step) => sum + step.issues, 0);
    const [access, reach] = await Promise.all([accessOf(backlogId), readReachTags(backlogId)]);
    return {
      name: found.name,
      steps: found.steps.map((step) => ({ name: step.name, issues: step.issues })),
      noStep: Math.max(found.issues - atSteps, 0),
      access,
      reach,
    };
  },
  addReachTag,
};
