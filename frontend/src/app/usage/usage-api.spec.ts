import { HttpErrorResponse, provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { UsageApi, describeError } from './usage-api';

describe('UsageApi', () => {
  let api: UsageApi;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    api = TestBed.inject(UsageApi);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('codifica o developer_id na URL', () => {
    api.getSummary('time a/dev?1', '2026-12').subscribe();
    http.expectOne('/api/developers/time%20a%2Fdev%3F1/summary?month=2026-12').flush({});
  });

  it('envia next_token só quando existe', () => {
    api.getEvents('dev-1', 10).subscribe();
    http.expectOne('/api/developers/dev-1/events?limit=10').flush({ items: [] });

    api.getEvents('dev-1', 10, 'abc').subscribe();
    http.expectOne('/api/developers/dev-1/events?limit=10&next_token=abc').flush({ items: [] });
  });
});

describe('describeError', () => {
  it('mostra as mensagens de validação da API', () => {
    const error = new HttpErrorResponse({
      status: 400,
      error: { errors: [{ field: 'month', message: 'formato inválido' }] },
    });
    expect(describeError(error)).toBe('month: formato inválido');
  });

  it('usa uma mensagem genérica quando a API está fora do ar', () => {
    expect(describeError(new HttpErrorResponse({ status: 0 }))).toContain('Não foi possível');
  });
});
