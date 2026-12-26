import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { App } from './app';
import { UsageEvent, UsageSummary } from './usage/usage.models';

const summary: UsageSummary = {
  developer_id: 'dev-1',
  month: '2026-12',
  total_cost_usd: 42.5,
  total_events: 3,
  by_tool: {
    devin: { quantity: 2, cost_usd: 40, events: 1 },
    copilot: { quantity: 30, cost_usd: 2.5, events: 2 },
    bedrock: { quantity: 0, cost_usd: 0, events: 0 },
  },
  last_activity: '2026-12-15T10:30:00Z',
};

const event = (id: string): UsageEvent => ({
  event_id: id,
  tool: 'devin',
  quantity: 1,
  cost_usd: 1,
  timestamp: '2026-12-15T10:30:00Z',
});

describe('App', () => {
  let fixture: ComponentFixture<App>;
  let http: HttpTestingController;

  beforeEach(async () => {
    TestBed.configureTestingModule({
      imports: [App],
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    fixture = TestBed.createComponent(App);
    http = TestBed.inject(HttpTestingController);
    await fixture.whenStable();
  });

  const element = () => fixture.nativeElement as HTMLElement;
  const text = () => element().textContent ?? '';
  const summaryTitle = () => element().querySelector('app-usage-summary h2')?.textContent;
  const eventRows = () => element().querySelectorAll('app-event-list tbody tr').length;
  const loadMoreButton = () => element().querySelector<HTMLButtonElement>('app-event-list button')!;
  const pageStatus = () => element().querySelector('app-event-list [role=status]');
  const summaryRequest = (id: string) =>
    http.expectOne((r) => r.url === `/api/developers/${id}/summary`);
  const eventsRequest = (id: string) =>
    http.expectOne((r) => r.url === `/api/developers/${id}/events`);

  async function search(developerId: string) {
    const input = element().querySelector<HTMLInputElement>('#developer-id')!;
    input.value = developerId;
    input.dispatchEvent(new Event('input'));
    element().querySelector('form')!.dispatchEvent(new Event('submit'));
    await fixture.whenStable();
  }

  async function showFirstPage() {
    await search('dev-1');
    summaryRequest('dev-1').flush(summary);
    eventsRequest('dev-1').flush({ items: [event('a')], next_token: 'pagina-2' });
    await fixture.whenStable();
  }

  it('recusa um mês que não existe sem chamar a API', async () => {
    const month = element().querySelector<HTMLInputElement>('#month')!;
    // Navegadores sem seletor de mês tratam o campo como texto.
    month.type = 'text';
    month.value = '2026-13';
    month.dispatchEvent(new Event('input'));
    await search('dev-1');

    http.expectNone(() => true);
    expect(text()).toContain('Informe o mês no formato AAAA-MM');
  });

  it('mostra carregando e depois os dados', async () => {
    const month = element().querySelector<HTMLInputElement>('#month')!;
    month.value = '2026-11';
    month.dispatchEvent(new Event('input'));
    await search('dev-1');
    expect(text()).toContain('Carregando');

    summaryRequest('dev-1').flush({ ...summary, developer_id: 'dev-123' });
    eventsRequest('dev-1').flush({ items: [event('a')] });
    await fixture.whenStable();

    expect(text()).not.toContain('Carregando');
    expect(summaryTitle()).toBe('Resumo de dev-123 em 2026-12');
    expect(text()).toContain('42.50');
    expect(eventRows()).toBe(1);
  });

  it('mantém o título do resumo ao editar os campos sem consultar', async () => {
    await showFirstPage();
    expect(summaryTitle()).toBe('Resumo de dev-1 em 2026-12');

    const developer = element().querySelector<HTMLInputElement>('#developer-id')!;
    developer.value = 'dev-2';
    developer.dispatchEvent(new Event('input'));
    const month = element().querySelector<HTMLInputElement>('#month')!;
    month.value = '2026-11';
    month.dispatchEvent(new Event('input'));
    await fixture.whenStable();

    http.expectNone(() => true);
    expect(summaryTitle()).toBe('Resumo de dev-1 em 2026-12');
  });

  it('mostra o estado vazio quando a API responde 404', async () => {
    await search('dev-x');
    summaryRequest('dev-x').flush({}, { status: 404, statusText: 'Not Found' });
    await fixture.whenStable();

    expect(text()).toContain('Nenhum evento encontrado para dev-x');
  });

  it('mostra a unidade no singular ou plural, e ferramenta desconhecida pelo id', async () => {
    await search('dev-1');
    summaryRequest('dev-1').flush(summary);
    eventsRequest('dev-1').flush({
      items: [
        { ...event('a'), tool: 'outra-ferramenta' },
        { ...event('b'), quantity: 2 },
        event('c'),
      ],
    });
    await fixture.whenStable();

    const rows = element().querySelectorAll<HTMLTableRowElement>('app-event-list tbody tr');
    expect(rows.length).toBe(3);
    expect(rows[0].cells[1].textContent?.trim()).toBe('outra-ferramenta');
    expect(rows[0].cells[2].textContent?.trim()).toBe('1');
    expect(rows[1].cells[2].textContent?.trim()).toBe('2 ACUs');
    expect(rows[2].cells[2].textContent?.trim()).toBe('1 ACU');
  });

  it('mostra o erro e permite consultar de novo', async () => {
    await search('dev-1');
    const pendingEvents = eventsRequest('dev-1');
    summaryRequest('dev-1').flush({}, { status: 500, statusText: 'Server Error' });
    expect(pendingEvents.cancelled).toBe(true);
    await fixture.whenStable();
    expect(element().querySelector('[role=alert]')?.textContent).toContain('Não foi possível');

    await search('dev-1');
    summaryRequest('dev-1').flush(summary);
    eventsRequest('dev-1').flush({ items: [event('a')] });
    await fixture.whenStable();
    expect(eventRows()).toBe(1);
  });

  it('não consulta a API sem developer_id', async () => {
    await search('   ');
    http.expectNone(() => true);
    expect(text()).toContain('Informe o developer_id');
  });

  it('avisa quando a pessoa não teve consumo no mês', async () => {
    await search('dev-1');
    summaryRequest('dev-1').flush({ ...summary, total_events: 0, last_activity: null });
    eventsRequest('dev-1').flush({ items: [event('a')] });
    await fixture.whenStable();

    expect(text()).toContain('dev-1 não teve consumo em 2026-12');
    expect(eventRows()).toBe(1);
  });

  it('mantém a lista e permite tentar de novo quando carregar mais falha', async () => {
    await search('dev-1');
    summaryRequest('dev-1').flush(summary);
    eventsRequest('dev-1').flush({ items: [event('a')], next_token: 'pagina-2' });
    await fixture.whenStable();

    const button = loadMoreButton();
    button.focus();
    button.click();
    eventsRequest('dev-1').flush({}, { status: 500, statusText: 'Server Error' });
    await fixture.whenStable();

    expect(eventRows()).toBe(1);
    expect(element().querySelector('app-event-list [role=alert]')).not.toBeNull();
    expect(element().querySelector<HTMLButtonElement>('app-event-list button')!.disabled).toBe(
      false,
    );
    expect(button.ownerDocument.activeElement).toBe(button);
    expect(button.getAttribute('aria-disabled')).toBe('false');
    button.click();
    eventsRequest('dev-1').flush({ items: [event('b')] });
    await fixture.whenStable();
    expect(eventRows()).toBe(2);
  });

  it('descarta a próxima página se outra pessoa for consultada', async () => {
    await search('dev-1');
    summaryRequest('dev-1').flush(summary);
    eventsRequest('dev-1').flush({ items: [event('a')], next_token: 'pagina-2' });
    await fixture.whenStable();
    element().querySelector<HTMLButtonElement>('app-event-list button')!.click();
    const nextPage = eventsRequest('dev-1');

    await search('dev-2');

    expect(nextPage.cancelled).toBe(true);
  });

  it('acrescenta a próxima página ao carregar mais', async () => {
    await search('dev-1');
    summaryRequest('dev-1').flush(summary);
    eventsRequest('dev-1').flush({ items: [event('a')], next_token: 'pagina-2' });
    await fixture.whenStable();

    element().querySelector<HTMLButtonElement>('app-event-list button')!.click();
    const request = eventsRequest('dev-1');
    expect(request.request.params.get('next_token')).toBe('pagina-2');
    request.flush({ items: [event('b')] });
    await fixture.whenStable();

    expect(eventRows()).toBe(2);
    expect(element().querySelector('app-event-list button')).toBeNull();
  });

  it('anuncia a página intermediária e mantém o foco no botão', async () => {
    await showFirstPage();
    const status = pageStatus();
    expect(status?.textContent?.trim()).toBe('');
    const button = loadMoreButton();
    button.focus();
    button.click();
    await fixture.whenStable();
    expect(button.disabled).toBe(false);
    expect(button.getAttribute('aria-disabled')).toBe('true');
    expect(button.ownerDocument.activeElement).toBe(button);
    button.click();
    eventsRequest('dev-1').flush({ items: [event('b'), event('c')], next_token: 'pagina-3' });
    await fixture.whenStable();

    expect(pageStatus()).toBe(status);
    expect(status?.textContent?.trim()).toBe('2 novos eventos carregados (3 no total).');
    expect(button.ownerDocument.activeElement).toBe(button);
  });

  it('anuncia a última página e leva o foco ao título da lista', async () => {
    await showFirstPage();
    const button = loadMoreButton();
    button.focus();
    button.click();
    eventsRequest('dev-1').flush({ items: [event('b')] });
    await fixture.whenStable();

    expect(pageStatus()?.textContent?.trim()).toBe(
      '1 novo evento carregado (2 no total). Não há mais eventos.',
    );
    expect(button.ownerDocument.activeElement).toBe(element().querySelector('app-event-list h2'));
  });

  it('preserva o foco quando a pessoa sai do botão antes da última página', async () => {
    await showFirstPage();
    const button = loadMoreButton();
    button.focus();
    button.click();
    const input = element().querySelector<HTMLInputElement>('#developer-id')!;
    input.focus();
    eventsRequest('dev-1').flush({ items: [event('b')] });
    await fixture.whenStable();

    expect(input.ownerDocument.activeElement).toBe(input);
  });

  it('limpa o aviso da paginação em uma nova consulta', async () => {
    await showFirstPage();
    loadMoreButton().click();
    eventsRequest('dev-1').flush({ items: [event('b')] });
    await fixture.whenStable();
    expect(pageStatus()?.textContent).toContain('1 novo evento carregado');

    await showFirstPage();

    expect(pageStatus()?.textContent?.trim()).toBe('');
  });
});
