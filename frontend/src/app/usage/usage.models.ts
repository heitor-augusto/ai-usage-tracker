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

/** Nome e unidade de cada ferramenta, na ordem em que aparecem na tela. */
export const TOOLS: readonly { id: Tool; name: string; unit: string }[] = [
  { id: 'devin', name: 'Devin', unit: 'ACUs' },
  { id: 'copilot', name: 'GitHub Copilot', unit: 'requisições' },
  { id: 'bedrock', name: 'Amazon Bedrock', unit: 'tokens' },
];
