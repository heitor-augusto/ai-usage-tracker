import { CurrencyPipe, DatePipe, DecimalPipe } from '@angular/common';
import { Component, input } from '@angular/core';

import { TOOLS, UsageSummary as Summary, unitFor } from '../usage/usage.models';

/** Cards com os totais do mês e a tabela por ferramenta. */
@Component({
  selector: 'app-usage-summary',
  imports: [CurrencyPipe, DatePipe, DecimalPipe],
  templateUrl: './usage-summary.html',
  styleUrl: './usage-summary.css',
})
export class UsageSummary {
  readonly summary = input.required<Summary>();
  protected readonly tools = TOOLS;
  protected readonly unitFor = unitFor;
}
