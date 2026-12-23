import { Component, DestroyRef, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Subject, catchError, forkJoin, map, of, startWith, switchMap, takeUntil } from 'rxjs';

import { EventList } from './event-list/event-list';
import { SearchForm } from './search-form/search-form';
import { UsageSummary } from './usage-summary/usage-summary';
import { UsageApi, describeError, isNotFound } from './usage/usage-api';
import { UsageEvent, UsageQuery, UsageSummary as Summary } from './usage/usage.models';

const PAGE_SIZE = 10;

/** A tela está sempre em exatamente um destes estados. */
type ViewState =
  | { status: 'idle' }
  | { status: 'loading' }
  | { status: 'empty'; developerId: string }
  | { status: 'error'; message: string }
  | {
      status: 'loaded';
      developerId: string;
      summary: Summary;
      events: UsageEvent[];
      nextToken?: string;
    };

@Component({
  selector: 'app-root',
  imports: [SearchForm, UsageSummary, EventList],
  templateUrl: './app.html',
  styleUrl: './app.css',
})
export class App {
  private readonly api = inject(UsageApi);
  private readonly destroyRef = inject(DestroyRef);
  private readonly searches = new Subject<UsageQuery>();

  protected readonly state = signal<ViewState>({ status: 'idle' });
  protected readonly loadingMore = signal(false);
  protected readonly loadMoreError = signal<string | null>(null);
  protected readonly loadMoreStatus = signal('');

  constructor() {
    // switchMap cancela a consulta anterior quando uma nova começa. Sem isso,
    // uma resposta atrasada poderia mostrar os dados da pessoa errada.
    this.searches
      .pipe(
        switchMap((query) => this.load(query)),
        takeUntilDestroyed(),
      )
      .subscribe((state) => this.state.set(state));
  }

  protected search(query: UsageQuery): void {
    this.loadMoreError.set(null);
    this.loadMoreStatus.set('');
    this.loadingMore.set(false);
    this.searches.next(query);
  }

  protected loadMore(): void {
    const current = this.state();
    if (current.status !== 'loaded' || !current.nextToken || this.loadingMore()) {
      return;
    }
    this.loadingMore.set(true);
    this.loadMoreError.set(null);
    this.loadMoreStatus.set('');

    this.api
      .getEvents(current.developerId, PAGE_SIZE, current.nextToken)
      .pipe(takeUntil(this.searches), takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (page) => {
          this.state.set({
            ...current,
            events: [...current.events, ...page.items],
            nextToken: page.next_token,
          });
          const count = page.items.length;
          const total = current.events.length + count;
          const loaded =
            count === 1
              ? `1 novo evento carregado (${total} no total).`
              : `${count} novos eventos carregados (${total} no total).`;
          this.loadMoreStatus.set(page.next_token ? loaded : `${loaded} Não há mais eventos.`);
          this.loadingMore.set(false);
        },
        error: (error: unknown) => {
          this.loadMoreError.set(describeError(error));
          this.loadingMore.set(false);
        },
      });
  }

  private load({ developerId, month }: UsageQuery) {
    return forkJoin({
      summary: this.api.getSummary(developerId, month),
      page: this.api.getEvents(developerId, PAGE_SIZE),
    }).pipe(
      map(({ summary, page }): ViewState => ({
        status: 'loaded',
        developerId,
        summary,
        events: page.items,
        nextToken: page.next_token,
      })),
      // O erro é tratado aqui dentro para não encerrar o fluxo de buscas.
      catchError((error: unknown) =>
        of<ViewState>(
          isNotFound(error)
            ? { status: 'empty', developerId }
            : { status: 'error', message: describeError(error) },
        ),
      ),
      startWith<ViewState>({ status: 'loading' }),
    );
  }
}
