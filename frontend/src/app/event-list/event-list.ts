import { CurrencyPipe, DatePipe, DecimalPipe } from '@angular/common';
import { Component, input, output } from '@angular/core';

import { TOOLS, Tool, UsageEvent } from '../usage/usage.models';

@Component({
  selector: 'app-event-list',
  imports: [CurrencyPipe, DatePipe, DecimalPipe],
  templateUrl: './event-list.html',
  styleUrl: './event-list.css',
})
export class EventList {
  readonly events = input.required<UsageEvent[]>();
  readonly hasMore = input(false);
  readonly loadingMore = input(false);
  readonly error = input<string | null>(null);
  readonly loadMore = output<void>();

  protected tool(id: Tool) {
    return TOOLS.find((tool) => tool.id === id)!;
  }
}
