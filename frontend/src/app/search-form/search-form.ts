import { Component, inject, input, output } from '@angular/core';
import { NonNullableFormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';

import { UsageQuery } from '../usage/usage.models';

@Component({
  selector: 'app-search-form',
  imports: [ReactiveFormsModule],
  templateUrl: './search-form.html',
  styleUrl: './search-form.css',
})
export class SearchForm {
  readonly loading = input(false);
  readonly search = output<UsageQuery>();

  protected readonly form = inject(NonNullableFormBuilder).group({
    developerId: ['', [Validators.required, Validators.pattern(/\S/)]],
    // Mês corrente em UTC, o mesmo critério que a API usa.
    month: [
      new Date().toISOString().slice(0, 7),
      [Validators.required, Validators.pattern(/^\d{4}-(0[1-9]|1[0-2])$/)],
    ],
  });

  protected submit(): void {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      return;
    }
    const { developerId, month } = this.form.getRawValue();
    this.search.emit({ developerId: developerId.trim(), month });
  }
}
