import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

import { EventPage, UsageSummary } from './usage.models';

/** Única parte do frontend que conhece as URLs e o formato de erro da API. */
@Injectable({ providedIn: 'root' })
export class UsageApi {
  private readonly http = inject(HttpClient);

  getSummary(developerId: string, month: string): Observable<UsageSummary> {
    return this.http.get<UsageSummary>(`${this.developerUrl(developerId)}/summary`, {
      params: { month },
    });
  }

  getEvents(developerId: string, limit: number, nextToken?: string): Observable<EventPage> {
    return this.http.get<EventPage>(`${this.developerUrl(developerId)}/events`, {
      params: nextToken ? { limit, next_token: nextToken } : { limit },
    });
  }

  private developerUrl(developerId: string): string {
    return `/api/developers/${encodeURIComponent(developerId)}`;
  }
}

export function isNotFound(error: unknown): boolean {
  return error instanceof HttpErrorResponse && error.status === 404;
}

/** Usa as mensagens da API quando o problema está na consulta (400). */
export function describeError(error: unknown): string {
  if (error instanceof HttpErrorResponse && error.status === 400) {
    const errors: { field?: string; message: string }[] = error.error?.errors ?? [];
    if (errors.length > 0) {
      return errors
        .map(({ field, message }) => (field ? `${field}: ${message}` : message))
        .join('; ');
    }
  }
  return 'Não foi possível consultar a API. Verifique se ela está no ar e tente de novo.';
}
