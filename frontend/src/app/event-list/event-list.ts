import { CurrencyPipe, DatePipe, DecimalPipe } from '@angular/common';
import { Component, ElementRef, OnChanges, input, output, viewChild } from '@angular/core';

import { TOOLS, ToolInfo, UsageEvent, unitFor } from '../usage/usage.models';

@Component({
  selector: 'app-event-list',
  imports: [CurrencyPipe, DatePipe, DecimalPipe],
  templateUrl: './event-list.html',
  styleUrl: './event-list.css',
})
export class EventList implements OnChanges {
  readonly events = input.required<UsageEvent[]>();
  readonly hasMore = input(false);
  readonly loadingMore = input(false);
  readonly error = input<string | null>(null);
  readonly status = input('');
  readonly loadMore = output<void>();

  private readonly heading = viewChild.required<ElementRef<HTMLHeadingElement>>('heading');
  private readonly button = viewChild<ElementRef<HTMLButtonElement>>('moreButton');

  ngOnChanges(): void {
    const button = this.button()?.nativeElement;
    // Move o foco antes de o botão sair do DOM.
    if (!this.hasMore() && button && button.ownerDocument.activeElement === button) {
      this.heading().nativeElement.focus();
    }
  }

  protected readonly unitFor = unitFor;

  protected tool(id: string): ToolInfo {
    return TOOLS.find((tool) => tool.id === id) ?? { name: id, unit: '', unitPlural: '' };
  }
}
