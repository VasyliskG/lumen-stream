import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Rule, RuleInput, Threshold } from '../api/client.ts';
import { mockServer, openPage, user } from '../test/app.tsx';

const word: Rule = {
  id: 'r1',
  kind: 'stop_word',
  value: 'казино',
  action: 'reject',
  isEnabled: true,
  createdAt: '2026-12-24T09:00:00Z',
};
const links: Rule = { ...word, id: 'r2', kind: 'max_links', value: '3', action: 'review' };
const nudity: Threshold = { category: 'nudity', reviewAt: 0.35, rejectAt: 0.8 };

/** The server with its own copy of the settings; `state` changes it from another tab. */
function settingsServer(rules: Rule[] = [], thresholds: Threshold[] = []) {
  const state = {
    rules,
    thresholds,
    refusal: undefined as { status: number; body: unknown } | undefined,
  };
  const byId = (id: string) => ({
    [`PUT /moderation/rules/${id}`]: (body: unknown) => {
      const old = state.rules.find((rule) => rule.id === id);
      if (state.refusal) return state.refusal;
      if (!old) return { status: 404, body: { error: 'rule not found' } };
      const rule = { ...old, ...(body as RuleInput) };
      state.rules = state.rules.map((other) => (other.id === id ? rule : other));
      return { status: 200, body: rule };
    },
    [`DELETE /moderation/rules/${id}`]: () => {
      const isKnown = state.rules.some((rule) => rule.id === id);
      state.rules = state.rules.filter((rule) => rule.id !== id);
      return isKnown ? { status: 204 } : { status: 404, body: { error: 'rule not found' } };
    },
  });
  const calls = mockServer({
    'GET /me': { status: 200, body: { ...user, roles: ['viewer', 'moderator'] } },
    'GET /moderation/rules': () => ({ status: 200, body: state.rules }),
    'POST /moderation/rules': (body) => {
      if (state.refusal) return state.refusal;
      const rule = { ...word, ...(body as RuleInput), id: 'new' };
      state.rules = [...state.rules, rule];
      return { status: 201, body: rule };
    },
    'GET /moderation/thresholds': () => ({ status: 200, body: state.thresholds }),
    'PUT /moderation/thresholds': (body) => {
      if (state.refusal) return state.refusal;
      state.thresholds = body as Threshold[];
      return { status: 200, body };
    },
    ...byId('r1'),
    ...byId('r2'),
  });
  const changes = () =>
    calls.filter(({ key }) => !key.startsWith('GET')).map(({ key, body }) => ({ key, body }));
  return { state, changes };
}

const button = (name: string) => screen.getByRole('button', { name });

beforeEach(() => {
  vi.stubGlobal('scrollTo', vi.fn());
  // jsdom has no dialogs.
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function () {
    this.open = false;
  };
});
afterEach(() => vi.unstubAllGlobals());

it('is hidden from other users', async () => {
  mockServer({ 'GET /me': { status: 200, body: user } });
  openPage('/moderation/rules');
  expect(await screen.findByRole('heading', { name: 'Такої сторінки немає' })).toBeVisible();
});

it('shows the rules by kind and finds them', async () => {
  settingsServer([links, { ...word, isEnabled: false }]);
  const { actions } = openPage('/moderation/rules');
  const table = await screen.findByRole('table', { name: 'Правила для текстів' });
  const rows = () => within(table).getAllByRole('row').slice(1);
  expect(rows()).toHaveLength(2);
  expect(rows()[0]).toHaveTextContent(/^«казино»Стоп-словаВідхилитиВимкнено/);
  expect(rows()[1]).toHaveTextContent(/^Не більше 3 посиланьКількість посилань/);
  const search = screen.getByRole('searchbox', { name: 'Знайти правило' });
  await actions.type(search, 'КАЗ');
  expect(rows()).toHaveLength(1);
  await actions.selectOptions(screen.getByRole('combobox', { name: 'Вид правила' }), 'max_links');
  expect(screen.getByText('Таких правил немає.')).toBeVisible();
  expect(screen.getByText(/Зміни діють для наступних перевірок/)).toBeVisible();
  expect(screen.getByRole('link', { name: 'Черга' })).toHaveAttribute('href', '/moderation');
  expect(screen.getByRole('link', { name: 'Правила й пороги' })).toHaveAttribute(
    'aria-current',
    'page',
  );
});

it('adds a stop word and warns about Latin letters', async () => {
  const { changes } = settingsServer();
  const { actions } = openPage('/moderation/rules');
  await actions.click(await screen.findByRole('button', { name: 'Додати правило' }));
  const value = screen.getByRole('textbox', { name: 'Слово або фраза' });
  expect(value).toHaveFocus();
  await actions.click(button('Додати'));
  expect(value).toHaveFocus();
  expect(value).toBeInvalid();

  await actions.type(value, ' лотерея ');
  expect(screen.queryByText(/Слово латиницею/)).not.toBeInTheDocument();
  await actions.clear(value);
  await actions.type(value, 'cop');
  expect(screen.getByText(/Слово латиницею/)).toBeVisible();
  await actions.click(button('Додати'));
  expect(await screen.findByText('Додано: «cop».')).toBeVisible();
  expect(await screen.findByText('«cop»')).toBeVisible();
  expect(changes()).toEqual([
    {
      key: 'POST /moderation/rules',
      body: { kind: 'stop_word', value: 'cop', action: 'review', isEnabled: true },
    },
  ]);
  // The form is ready for the next word.
  const next = screen.getByRole('textbox', { name: 'Слово або фраза' });
  expect(next).toHaveValue('');
  expect(next).toHaveFocus();
  await actions.click(button('Закрити'));
  expect(button('Додати правило')).toHaveFocus();
});

it('checks the limits of numbers', async () => {
  const { changes } = settingsServer();
  const { actions } = openPage('/moderation/rules');
  await actions.click(await screen.findByRole('button', { name: 'Додати правило' }));
  const dialog = within(screen.getByRole('dialog', { name: 'Нове правило' }));
  const kind = dialog.getByRole('combobox', { name: 'Вид правила' });
  await actions.selectOptions(kind, 'Довжина тексту');
  const value = screen.getByRole('textbox', { name: 'Скільки символів дозволено' });
  for (const wrong of ['0', '20001', '1.5', 'сто']) {
    await actions.clear(value);
    await actions.type(value, wrong);
    await actions.click(button('Додати'));
    expect(screen.getByText('Вкажіть ціле число від 1 до 20000')).toBeVisible();
  }
  expect(changes()).toEqual([]);
  await actions.clear(value);
  await actions.type(value, '500');
  await actions.click(button('Додати'));
  expect(await screen.findByText('Не більше 500 символів')).toBeVisible();
});

it('tells about a repeated rule and a silent service', async () => {
  const { state } = settingsServer([word]);
  const { actions } = openPage('/moderation/rules');
  await actions.click(await screen.findByRole('button', { name: 'Додати правило' }));
  const value = screen.getByRole('textbox', { name: 'Слово або фраза' });
  await actions.type(value, 'казино');
  state.refusal = { status: 409, body: { error: 'exists' } };
  await actions.click(button('Додати'));
  expect(await screen.findByText('Таке правило вже є')).toBeVisible();
  state.refusal = { status: 502, body: { error: 'unavailable' } };
  await actions.click(button('Додати'));
  expect(await screen.findByText(/Сервіс модерації не відповідає/)).toBeVisible();
  expect(value).toHaveValue('казино');
});

it('changes, switches off and deletes a rule', async () => {
  const { changes } = settingsServer([word]);
  const { actions } = openPage('/moderation/rules');
  await actions.click(await screen.findByRole('button', { name: 'Змінити: «казино»' }));
  const form = within(screen.getByRole('dialog', { name: 'Змінити: «казино»' }));
  const value = form.getByRole('textbox', { name: 'Слово або фраза' });
  expect(value).toHaveFocus();
  await actions.clear(value);
  await actions.type(value, 'лотерея');
  await actions.click(button('Зберегти'));
  await waitFor(() => expect(button('Змінити: «лотерея»')).toHaveFocus());

  await actions.click(button('Вимкнути: «лотерея»'));
  expect(await screen.findByText('Вимкнено: «лотерея».')).toBeVisible();
  expect(button('Увімкнути: «лотерея»')).toHaveFocus();

  await actions.click(button('Видалити: «лотерея»'));
  const dialog = screen.getByRole('dialog', { name: 'Видалити правило «лотерея»?' });
  await actions.click(within(dialog).getByRole('button', { name: 'Видалити' }));
  expect(await screen.findByText('Видалено: «лотерея».')).toHaveFocus();
  expect(screen.queryByText('«лотерея»')).not.toBeInTheDocument();
  const saved = { kind: 'stop_word', value: 'лотерея', action: 'reject' };
  expect(changes()).toEqual([
    { key: 'PUT /moderation/rules/r1', body: { ...saved, isEnabled: true } },
    { key: 'PUT /moderation/rules/r1', body: { ...saved, isEnabled: false } },
    { key: 'DELETE /moderation/rules/r1', body: undefined },
  ]);
});

it('does not replace a rule that has changed in another tab', async () => {
  const { state, changes } = settingsServer([word, links]);
  const { actions } = openPage('/moderation/rules');
  await actions.click(await screen.findByRole('button', { name: 'Змінити: «казино»' }));
  state.rules = [{ ...word, action: 'review' }, links];
  await actions.click(button('Зберегти'));
  expect(await screen.findByText(/Зараз: «казино», На перевірку · увімкнено/)).toBeVisible();
  expect(changes()).toEqual([]);
  await actions.click(button('Зберегти'));
  expect(await screen.findByText('Збережено: «казино».')).toBeVisible();
  expect(state.rules[0]?.action).toBe('reject');

  state.rules = [];
  await actions.click(button('Вимкнути: Не більше 3 посилань'));
  expect(await screen.findByText('Правило Не більше 3 посилань вже видалили.')).toHaveFocus();
  expect(screen.queryByText('Не більше 3 посилань')).not.toBeInTheDocument();
});

it('saves thresholds in percent', async () => {
  const { changes } = settingsServer([], [nudity]);
  const { actions } = openPage('/moderation/rules');
  const review = await screen.findByRole('spinbutton', { name: 'На перевірку від' });
  expect(review).toHaveValue(35);
  await actions.clear(review);
  await actions.type(review, '81');
  await actions.click(button('Зберегти пороги'));
  expect(screen.getByText('Не більше за «Відхиляти від»')).toBeVisible();
  expect(review).toHaveFocus();
  await actions.clear(review);
  await actions.type(review, '7');

  await actions.click(button('Додати категорію'));
  const added = screen.getAllByRole('textbox', { name: 'Категорія' })[1]!;
  expect(added).toHaveFocus();
  await actions.type(added, 'nudity');
  await actions.click(button('Зберегти пороги'));
  expect(screen.getByText('Ця категорія вже є')).toBeVisible();
  await actions.clear(added);
  await actions.type(added, 'spam');
  await actions.click(button('Зберегти пороги'));
  expect(await screen.findByText('Пороги збережено.')).toBeVisible();
  expect(changes()).toEqual([
    {
      key: 'PUT /moderation/thresholds',
      body: [
        { ...nudity, reviewAt: 0.07 },
        { category: 'spam', reviewAt: 0.5, rejectAt: 0.9 },
      ],
    },
  ]);

  await actions.click(screen.getAllByRole('button', { name: 'Прибрати категорію' })[0]!);
  await actions.click(button('Зберегти пороги'));
  await waitFor(() => expect(changes()).toHaveLength(2));
  expect(changes()[1]?.body).toEqual([{ category: 'spam', reviewAt: 0.5, rejectAt: 0.9 }]);
});

it('does not replace thresholds that have changed in another tab', async () => {
  const { state, changes } = settingsServer([], [nudity]);
  const { actions } = openPage('/moderation/rules');
  const review = await screen.findByRole('spinbutton', { name: 'На перевірку від' });
  await actions.clear(review);
  await actions.type(review, '10');
  state.thresholds = [{ ...nudity, reviewAt: 0.6 }];
  await actions.click(button('Зберегти пороги'));
  expect(await screen.findByText(/Зараз збережено: nudity: 60 % \/ 80 %/)).toBeVisible();
  expect(changes()).toEqual([]);
  expect(review).toHaveValue(10);

  await actions.click(button('покажіть збережені'));
  expect(screen.getByRole('spinbutton', { name: 'На перевірку від' })).toHaveValue(60);
  await actions.click(button('Зберегти пороги'));
  expect(await screen.findByText('Пороги збережено.')).toBeVisible();
});

it('shows which threshold the service refuses', async () => {
  const { state } = settingsServer([], [nudity]);
  const { actions } = openPage('/moderation/rules');
  const category = await screen.findByRole('textbox', { name: 'Категорія' });
  state.refusal = { status: 400, body: { error: 'invalid', fields: { '0.category': 'bad' } } };
  await actions.click(button('Зберегти пороги'));
  expect(await screen.findByText('Це значення не підходить')).toBeVisible();
  expect(category).toHaveFocus();
});

it('moves the limits on the scale and keeps their order', async () => {
  const { changes } = settingsServer([], [nudity]);
  const { actions } = openPage('/moderation/rules');
  const review = await screen.findByRole('slider', { name: 'На перевірку від' });
  const reject = screen.getByRole('slider', { name: 'Відхиляти від' });
  expect(review).toHaveValue('35');
  fireEvent.change(review, { target: { value: '60' } });
  expect(screen.getByRole('spinbutton', { name: 'На перевірку від' })).toHaveValue(60);
  expect(screen.getByText(/До модератора: 60–80/)).toBeVisible();
  fireEvent.change(reject, { target: { value: '20' } });
  expect(screen.getByRole('spinbutton', { name: 'Відхиляти від' })).toHaveValue(60);
  await actions.click(button('Зберегти пороги'));
  await waitFor(() => expect(changes()).toHaveLength(1));
  expect(changes()[0]?.body).toEqual([{ category: 'nudity', reviewAt: 0.6, rejectAt: 0.6 }]);
});
