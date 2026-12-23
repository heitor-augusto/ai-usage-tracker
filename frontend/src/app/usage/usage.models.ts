export type Tool = 'devin' | 'copilot' | 'bedrock';

export interface UsageEvent {
  event_id: string;
  tool: string;
  quantity: number;
  cost_usd: number;
  timestamp: string;
}

export interface EventPage {
  items: UsageEvent[];
  next_token?: string;
}

export interface ToolUsage {
  quantity: number;
  cost_usd: number;
  events: number;
}

export interface UsageSummary {
  developer_id: string;
  month: string;
  total_cost_usd: number;
  total_events: number;
  by_tool: Record<Tool, ToolUsage>;
  last_activity: string | null;
}

export interface UsageQuery {
  developerId: string;
  month: string;
}

export interface ToolInfo {
  name: string;
  unit: string;
  unitPlural: string;
}

/** Nome e unidade de cada ferramenta, na ordem em que aparecem na tela. */
export const TOOLS: readonly (ToolInfo & { id: Tool })[] = [
  { id: 'devin', name: 'Devin', unit: 'ACU', unitPlural: 'ACUs' },
  { id: 'copilot', name: 'GitHub Copilot', unit: 'requisição', unitPlural: 'requisições' },
  { id: 'bedrock', name: 'Amazon Bedrock', unit: 'token', unitPlural: 'tokens' },
];

export function unitFor(tool: ToolInfo, quantity: number): string {
  return quantity === 1 ? tool.unit : tool.unitPlural;
}
