export const agencyReadTools = ["agency_list_live_records", "agency_list_live_record_rows", "agency_list_my_open_steps"];

export const agencyWriteTool = "agency_submit_step_answers";

export const toolInfo = (name: string) => ({
  name,
  description: `${name} does its work`,
  inputSchema: { type: "object", properties: { instance_id: { type: "string" } }, required: ["instance_id"] },
});

export const records = {
  items: [
    {
      key: "RC-1",
      name: "Tenders",
      can_add_rows: true,
      workflow_id: "w1",
      questions: [
        { key: "q1", prompt: "Tender name", answer_type: "free_text", required: true },
        { key: "q2", prompt: "Budget", answer_type: "currency", required: false },
      ],
    },
    { key: "RC-2", name: "Clients", can_add_rows: true, workflow_id: "w2", questions: [{ key: "q1", prompt: "Client name", answer_type: "free_text", required: true }] },
  ],
};

export const tenderRows = {
  items: [
    { id: "r1", order_id: "o1", answers: { q1: "Water utility tariff review", q2: "12000" } },
    { id: "r2", order_id: "o2", answers: { q1: "Rural road survey", q2: "8000" } },
  ],
};

export const openSteps = {
  items: [
    {
      id: "s1",
      title: "Describe the tender",
      form_name: "Tender form",
      workflow_name: "Tender",
      kind: "fill_form",
      state: "start",
      order_id: "",
      questions: [
        { prompt: "Tender name", answer_type: "free_text", required: true },
        { prompt: "Budget", answer_type: "currency", required: false },
      ],
    },
    {
      id: "s2",
      title: "Add a client",
      form_name: "Client form",
      workflow_name: "Client",
      kind: "fill_form",
      state: "start",
      order_id: "",
      generated: true,
      row_action: "add",
      record_code: "RC-2",
      questions: [{ prompt: "Client name", answer_type: "free_text", required: true }],
    },
  ],
};

export const agencyReply = (name: string, args: Record<string, unknown>) => {
  if (name === "ai_list_chat_models") return { items: [{ id: "acc1", picked: true }] };
  if (name === "agency_list_publications") return { items: [] };
  if (name === "agency_list_live_records") return records;
  if (name === "agency_list_live_record_rows") return args.record_code === "RC-1" ? tenderRows : { items: [] };
  if (name === "agency_list_my_open_steps") return openSteps;
  if (name === "agency_list_my_sent_steps") return { items: [] };
  if (name === agencyWriteTool) return { done: true };
  return { items: [] };
};

export type Call = { id: string; name: string; arguments: Record<string, unknown> };

export const scriptedModel = (calls: Call[]) => {
  let sent = false;
  return (name: string, args: Record<string, unknown>) => {
    if (name !== "ai_chat_account") return agencyReply(name, args);
    const messages = args.messages as { role: string; content: string }[];
    if (!sent) {
      sent = true;
      return { message: { content: "", tool_calls: calls } };
    }
    return { message: { content: `Read: ${messages.filter((message) => message.role === "tool").map((message) => message.content).join(" | ")}` } };
  };
};
