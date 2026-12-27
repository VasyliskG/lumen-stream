import { screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { AdminUser, ApiKey, AuditEntry, Client } from '../api/client.ts';
import { menuItem, mockServer, openPage, user } from '../test/app.tsx';

const me: AdminUser = {
  ...user,
  roles: ['admin', 'viewer'],
  isBlocked: false,
  createdAt: '2026-12-01T09:00:00Z',
};
const taras: AdminUser = {
  ...me,
  id: 'u2',
  email: 'taras@example.com',
  displayName: 'Тарас',
  roles: ['viewer'],
};
const signedIn = { 'GET /me': { status: 200, body: me } };
const page = (items: unknown[], nextCursor: string | null = null) => ({
  status: 200,
  body: { items, nextCursor },
});
const button = (name: string) => screen.getByRole('button', { name });
const dialog = (name: string) => within(screen.getByRole('dialog', { name }));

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

it.each(['users', 'categories', 'clients', 'clients/c1', 'audit'])(
  'hides /admin/%s from moderators and guests',
  async (path) => {
    mockServer({ 'GET /me': { status: 200, body: { ...user, roles: ['moderator', 'viewer'] } } });
    openPage(`/admin/${path}`);
    expect(await screen.findByRole('heading', { name: 'Такої сторінки немає' })).toBeVisible();
    expect(
      screen.queryByRole('link', { name: 'Адміністрування', hidden: true }),
    ).not.toBeInTheDocument();

    mockServer({});
    const { location } = openPage(`/admin/${path}`);
    await waitFor(() =>
      expect(location()).toBe(`/login?next=${encodeURIComponent(`/admin/${path}`)}`),
    );
  },
);

it('has a link in the menu of an administrator', async () => {
  mockServer({
    ...signedIn,
    'GET /videos': page([]),
    'GET /categories': { status: 200, body: [] },
  });
  openPage('/');
  expect(await menuItem('link', 'Адміністрування')).toHaveAttribute('href', '/admin');
});

/** The server with its own copy of the users. */
function usersServer(...initial: AdminUser[]) {
  const state = { users: initial, refusal: undefined as number | undefined };
  const patch = (id: string) => ({
    [`PATCH /admin/users/${id}`]: (body: unknown) => {
      if (state.refusal) return { status: state.refusal, body: { error: 'refused' } };
      const updated = { ...state.users.find((u) => u.id === id)!, ...(body as object) };
      state.users = state.users.map((u) => (u.id === id ? updated : u));
      return { status: 200, body: updated };
    },
  });
  const calls = mockServer({
    'GET /me': () => ({ status: 200, body: state.users.find((u) => u.id === me.id) }),
    'GET /admin/users': (_, { q = '' }) =>
      page(state.users.filter((u) => (u.email + u.displayName).includes(q))),
    'GET /videos': page([]),
    'GET /categories': { status: 200, body: [] },
    ...patch(me.id),
    ...patch(taras.id),
  });
  const changes = () => calls.filter(({ key }) => key.startsWith('PATCH')).map((c) => c.body);
  return { state, calls, changes };
}

it('finds users and loads more of them', async () => {
  const calls = mockServer({
    ...signedIn,
    'GET /admin/users': (_, { q, cursor }) =>
      q ? page([]) : cursor ? page([taras]) : page([me], 'next'),
  });
  const { actions, location } = openPage('/admin');
  expect(await screen.findByText('Олена (це ви)')).toBeVisible();
  expect(location()).toBe('/admin/users');
  await actions.click(button('Показати ще'));
  expect(await screen.findByText('Тарас')).toBeVisible();
  expect(screen.getByText('taras@example.com')).toBeVisible();
  await actions.type(screen.getByRole('searchbox', { name: 'Ім’я або пошта' }), ' ніхто ');
  await actions.click(button('Знайти користувача'));
  expect(await screen.findByText('Нікого не знайдено.')).toBeVisible();
  expect(location()).toBe(`/admin/users?q=${encodeURIComponent('ніхто')}`);
  expect(calls.at(-1)?.query).toEqual({ q: 'ніхто', limit: '20' });
});

it('changes roles and blocks after a confirmation', async () => {
  const { changes } = usersServer(me, taras);
  const { actions } = openPage('/admin/users');
  await actions.click(await screen.findByRole('button', { name: 'Змінити ролі: Тарас' }));
  const roles = dialog('Ролі: Тарас');
  await actions.click(roles.getByRole('checkbox', { name: 'модератор' }));
  expect(screen.queryByText(/забираєте роль/)).not.toBeInTheDocument();
  await actions.click(roles.getByRole('button', { name: 'Зберегти ролі' }));
  expect(await screen.findByText('Ролі збережено: Тарас.')).toBeVisible();
  expect(screen.getByText('глядач, модератор')).toBeVisible();

  await actions.click(button('Заблокувати: Тарас'));
  expect(changes()).toHaveLength(1);
  await actions.click(
    dialog('Заблокувати користувача Тарас?').getByRole('button', { name: 'Заблокувати' }),
  );
  expect(await screen.findByText('Заблоковано: Тарас.')).toBeVisible();
  expect(screen.getByText('Заблокований')).toBeVisible();
  expect(button('Розблокувати: Тарас')).toBeVisible();
  expect(changes()).toEqual([{ roles: ['viewer', 'moderator'] }, { isBlocked: true }]);
});

it('does not take away a role that the user has got meanwhile', async () => {
  const { state, changes } = usersServer(me, taras);
  const { actions } = openPage('/admin/users');
  await actions.click(await screen.findByRole('button', { name: 'Змінити ролі: Тарас' }));
  state.users = [me, { ...taras, roles: ['author', 'viewer'] }];
  const roles = dialog('Ролі: Тарас');
  await actions.click(roles.getByRole('checkbox', { name: 'модератор' }));
  await actions.click(roles.getByRole('button', { name: 'Зберегти ролі' }));
  expect(await roles.findByText(/тим часом змінили. Зараз: автор, глядач/)).toBeVisible();
  expect(changes()).toEqual([]);
});

it('compares with the roles that the form has shown, not with newer ones', async () => {
  const { state, changes } = usersServer(me, taras);
  const { actions } = openPage('/admin/users');
  await actions.click(await screen.findByRole('button', { name: 'Змінити ролі: Тарас' }));
  state.users = [me, { ...taras, roles: ['author', 'viewer'] }];
  // The answer brings the new role into the list while the form is open.
  await actions.click(button('Заблокувати: Тарас'));
  await actions.click(
    dialog('Заблокувати користувача Тарас?').getByRole('button', { name: 'Заблокувати' }),
  );
  expect(await screen.findByText('автор, глядач')).toBeVisible();

  const roles = dialog('Ролі: Тарас');
  await actions.click(roles.getByRole('checkbox', { name: 'модератор' }));
  await actions.click(roles.getByRole('button', { name: 'Зберегти ролі' }));
  expect(await roles.findByText(/тим часом змінили/)).toBeVisible();
  expect(changes()).toEqual([{ isBlocked: true }]);
  // The second click is a decision made with the current roles in sight.
  await actions.click(roles.getByRole('button', { name: 'Зберегти ролі' }));
  expect(await screen.findByText('Ролі збережено: Тарас.')).toBeVisible();
});

it('explains why the last administrator stays', async () => {
  const { state } = usersServer(me);
  state.refusal = 409;
  const { actions } = openPage('/admin/users');
  await actions.click(await screen.findByRole('button', { name: 'Змінити ролі: Олена' }));
  const roles = dialog('Ролі: Олена');
  await actions.click(roles.getByRole('checkbox', { name: 'адміністратор' }));
  expect(roles.getByText(/забираєте роль адміністратора в себе/)).toBeVisible();
  await actions.click(roles.getByRole('button', { name: 'Зберегти ролі' }));
  expect(await roles.findByText(/останній активний адміністратор/)).toBeVisible();
});

it('leaves the panel after the own role is given up', async () => {
  usersServer(me, taras);
  const { actions, location } = openPage('/admin/users');
  await actions.click(await screen.findByRole('button', { name: 'Змінити ролі: Олена' }));
  const roles = dialog('Ролі: Олена');
  await actions.click(roles.getByRole('checkbox', { name: 'адміністратор' }));
  await actions.click(roles.getByRole('button', { name: 'Зберегти ролі' }));
  await waitFor(() => expect(location()).toBe('/'));
  await menuItem('link', 'Студія');
  await waitFor(() =>
    expect(
      screen.queryByRole('link', { name: 'Адміністрування', hidden: true }),
    ).not.toBeInTheDocument(),
  );
});

it('signs out after blocking the own account', async () => {
  usersServer(me, taras);
  const { actions, location } = openPage('/admin/users');
  await actions.click(await screen.findByRole('button', { name: 'Заблокувати: Олена' }));
  const question = dialog('Заблокувати користувача Олена?');
  expect(question.getByText(/Це ваш акаунт/)).toBeVisible();
  await actions.click(question.getByRole('button', { name: 'Заблокувати' }));
  expect(await screen.findByRole('link', { name: 'Увійти' })).toBeVisible();
  expect(location()).toBe('/');
});

it('closes the panel when somebody else has taken the role away', async () => {
  const { state } = usersServer(me, taras);
  const { actions } = openPage('/admin/users');
  await actions.click(await screen.findByRole('button', { name: 'Заблокувати: Тарас' }));
  state.users = [{ ...me, roles: ['viewer'] }, taras];
  state.refusal = 403;
  await actions.click(
    dialog('Заблокувати користувача Тарас?').getByRole('button', { name: 'Заблокувати' }),
  );
  expect(await screen.findByRole('heading', { name: 'Такої сторінки немає' })).toBeVisible();
});

it('adds and renames categories', async () => {
  const music = { id: 1, slug: 'music', name: 'Музика', nameEn: null };
  let taken = true;
  const calls = mockServer({
    ...signedIn,
    'GET /categories': { status: 200, body: [music] },
    'POST /admin/categories': (body) =>
      taken
        ? { status: 409, body: { error: 'taken', fields: { slug: 'is taken' } } }
        : { status: 201, body: { id: 2, ...(body as object) } },
    'PATCH /admin/categories/1': (body) => ({
      status: 200,
      body: { ...music, ...(body as object) },
    }),
  });
  const { actions } = openPage('/admin/categories');
  await screen.findByText('Музика');
  await actions.click(button('Додати категорію'));
  expect(screen.getByText('Без перекладу англійською')).toBeVisible();
  await actions.type(screen.getByRole('textbox', { name: 'Назва українською' }), ' Книги ');
  const slug = screen.getByRole('textbox', { name: 'Код для адреси' });
  const nameEn = screen.getByRole('textbox', { name: 'Назва англійською' });
  await actions.type(slug, 'books');
  await actions.click(button('Додати'));
  expect(nameEn).toHaveFocus();
  expect(nameEn).toBeInvalid();
  await actions.type(nameEn, 'Books');
  await actions.clear(slug);
  await actions.type(slug, 'Books');
  await actions.click(button('Додати'));
  expect(slug).toHaveFocus();
  expect(slug).toBeInvalid();
  await actions.clear(slug);
  await actions.type(slug, 'books');
  await actions.click(button('Додати'));
  expect(await screen.findByText('Категорія з таким кодом уже є')).toBeVisible();
  taken = false;
  await actions.click(button('Додати'));
  expect(await screen.findByText('Додано: Книги.')).toBeVisible();
  expect(button('Додати категорію')).toHaveFocus();
  expect(screen.getByRole('row', { name: /^Книги Books books/ })).toBeVisible();

  await actions.click(button('Перейменувати: Музика'));
  const list = dialog('Перейменувати: Музика');
  const name = list.getByRole('textbox', { name: 'Назва українською' });
  expect(name).toHaveFocus();
  await actions.clear(name);
  await actions.type(name, 'Пісні');
  await actions.type(list.getByRole('textbox', { name: 'Назва англійською' }), 'Songs');
  await actions.click(button('Зберегти'));
  await waitFor(() => expect(button('Перейменувати: Пісні')).toHaveFocus());
  expect(calls.at(-1)).toMatchObject({
    key: 'PATCH /admin/categories/1',
    body: { name: 'Пісні', nameEn: 'Songs' },
  });
});

const blog: Client = {
  id: 'c1',
  name: 'blog',
  requestsPerMinute: 60,
  isActive: true,
  createdAt: '2026-12-01T09:00:00Z',
};
const key: ApiKey = {
  id: 'k1',
  prefix: 'lsm_abcdefgh',
  scopes: ['check'],
  createdAt: '2026-12-01T09:00:00Z',
  revokedAt: null,
  isOwn: false,
};
const secret = 'lsm_abcdefgh-the-rest-of-the-key';
const keysPath = '/admin/moderation-clients/c1/keys';

function clientsServer(keys: ApiKey[] = []) {
  const state = { client: blog, keys };
  const calls = mockServer({
    ...signedIn,
    'GET /admin/moderation-clients': () => ({ status: 200, body: [state.client] }),
    'PUT /admin/moderation-clients/c1': (body) => {
      state.client = { ...state.client, ...(body as object) };
      return { status: 200, body: state.client };
    },
    [`GET ${keysPath}`]: () => ({ status: 200, body: state.keys }),
    [`POST ${keysPath}`]: () => {
      state.keys = [...state.keys, key];
      return { status: 201, body: { ...key, key: secret } };
    },
    [`DELETE ${keysPath}/k1`]: () => {
      state.keys = state.keys.map((k) => ({ ...k, revokedAt: '2026-12-02T09:00:00Z' }));
      return { status: 204 };
    },
  });
  return { state, calls };
}

it.each([
  [{ status: 502, body: { error: 'x', code: 'not_connected' } }, /не під’єднано/],
  [{ status: 502, body: { error: 'x', code: 'wrong_key' } }, /не приймає ключ/],
  [{ status: 502, body: { error: 'x', code: 'no_admin_scope' } }, /не має області admin/],
  [{ status: 502, body: { error: 'x' } }, /не відповідає. Перевірте, чи він запущений/],
])('tells what to do when the service cannot be managed: %o', async (reply, text) => {
  mockServer({
    ...signedIn,
    'GET /admin/moderation-clients': reply,
    'GET /admin/users': page([taras]),
  });
  const { actions } = openPage('/admin/clients');
  expect(await screen.findByText(text, undefined, { timeout: 3000 })).toBeVisible();
  expect(screen.queryByRole('button', { name: 'Додати клієнта' })).not.toBeInTheDocument();
  await actions.click(screen.getByRole('link', { name: 'Користувачі' }));
  expect(await screen.findByText('Тарас')).toBeVisible();
});

it('shows a new key once and keeps it nowhere', async () => {
  const { calls } = clientsServer();
  const { actions } = openPage('/admin/clients');
  await actions.click(await screen.findByRole('link', { name: 'blog' }));
  await actions.click(await screen.findByRole('button', { name: 'Видати ключ' }));
  expect(await screen.findByText('Виберіть хоча б одну область')).toBeVisible();
  await actions.click(screen.getByRole('checkbox', { name: /^check/ }));
  await actions.click(button('Видати ключ'));
  const field = await screen.findByRole('textbox', { name: 'Повний ключ' });
  expect(field).toHaveValue(secret);
  expect(calls.find((c) => c.key.startsWith('POST'))?.body).toEqual({ scopes: ['check'] });

  await actions.click(button('Скопіювати'));
  expect(await screen.findByText('Скопійовано.')).toBeVisible();
  expect(await navigator.clipboard.readText()).toBe(secret);
  expect(JSON.stringify({ ...localStorage, ...sessionStorage })).not.toContain(secret);

  // Another page and back: the key is gone.
  await actions.click(screen.getByRole('link', { name: 'Усі клієнти' }));
  await actions.click(await screen.findByRole('link', { name: 'blog' }));
  expect(await screen.findByText('lsm_abcdefgh…')).toBeVisible();
  expect(screen.queryByDisplayValue(secret)).not.toBeInTheDocument();
  expect(button('Видати ключ')).toBeVisible();
});

it('revokes a key and disables a client', async () => {
  const { state } = clientsServer([key]);
  const { actions } = openPage('/admin/clients/c1');
  await actions.click(await screen.findByRole('button', { name: 'Відкликати ключ lsm_abcdefgh…' }));
  await actions.click(
    dialog('Відкликати ключ lsm_abcdefgh…?').getByRole('button', { name: 'Відкликати' }),
  );
  expect(await screen.findByText('Ключ lsm_abcdefgh… відкликано.')).toHaveFocus();
  expect(screen.queryByRole('button', { name: /Відкликати ключ/ })).not.toBeInTheDocument();

  await actions.click(button('Вимкнути клієнта'));
  await actions.click(
    dialog('Вимкнути клієнта blog?').getByRole('button', { name: 'Вимкнути клієнта' }),
  );
  expect(await screen.findByText('Клієнта вимкнено.')).toBeVisible();
  expect(state.client.isActive).toBe(false);

  const limit = screen.getByRole('textbox', { name: 'Запитів на хвилину' });
  await actions.clear(limit);
  await actions.type(limit, '0');
  await actions.click(button('Зберегти зміни'));
  expect(screen.getByText('Ціле число від 1 до 10000')).toBeVisible();
  await actions.clear(limit);
  await actions.type(limit, '90');
  state.client = { ...state.client, isActive: true };
  await actions.click(button('Зберегти зміни'));
  expect(await screen.findByText(/клієнта змінили. Зараз: blog, 60 запитів/)).toBeVisible();
  await actions.click(button('Зберегти зміни'));
  expect(await screen.findByText('Зміни збережено.')).toBeVisible();
  expect(state.client).toMatchObject({ requestsPerMinute: 90, isActive: true });
});

it('protects the key of the platform', async () => {
  clientsServer([{ ...key, isOwn: true }]);
  openPage('/admin/clients/c1');
  expect(await screen.findByText(/Цим ключем користується платформа/)).toBeVisible();
  expect(screen.getByText(/Це клієнт самої платформи/)).toBeVisible();
  expect(screen.queryByRole('button', { name: /Відкликати ключ/ })).not.toBeInTheDocument();
  expect(screen.queryByRole('button', { name: 'Вимкнути клієнта' })).not.toBeInTheDocument();
});

const entry = (id: number, action: string, more: Partial<AuditEntry> = {}): AuditEntry => ({
  id,
  actorId: me.id,
  actorName: 'Олена',
  action,
  targetType: 'user',
  targetId: 'x1',
  targetName: null,
  details: {},
  createdAt: '2026-12-01T09:00:00Z',
  ...more,
});
const rule = { kind: 'stop_word', value: 'казино', action: 'review', isEnabled: true };
const entries = [
  entry(9, 'user.update', {
    actorId: null,
    actorName: null,
    targetName: 'Тарас (taras@example.com)',
    details: {
      before: { roles: ['viewer'], isBlocked: false },
      after: { roles: ['author', 'viewer'], isBlocked: false },
    },
  }),
  entry(8, 'moderation.rule.update', {
    actorId: null,
    actorName: null,
    targetType: 'moderation_rule',
    details: { before: rule, after: { ...rule, action: 'reject' } },
  }),
  entry(7, 'moderation.thresholds.update', {
    targetType: 'moderation_settings',
    details: { before: [], after: [{ category: 'toxicity', reviewAt: 0.5, rejectAt: 1 }] },
  }),
  entry(6, 'moderation.decide', {
    targetType: 'video',
    details: { checkId: 'id-of-check', outcome: 'reject', reason: 'Реклама', contentVersion: 1 },
  }),
  entry(5, 'moderation.key.create', {
    targetType: 'moderation_key',
    details: {
      before: null,
      after: { client: 'blog', prefix: 'lsm_abc', scopes: ['check', 'review'] },
    },
  }),
  entry(4, 'category.update', {
    targetType: 'category',
    details: { before: { slug: 'm', name: 'Музика' }, after: { slug: 'm', name: 'Пісні' } },
  }),
  entry(3, 'video.archive', { targetType: 'video', details: { a: { b: [1, true] }, c: null } }),
];

it('shows the log as sentences', async () => {
  mockServer({
    ...signedIn,
    'GET /admin/audit-log': (_, { cursor }) =>
      cursor ? page([entry(1, 'user.update')]) : page(entries, 'next'),
  });
  const { actions } = openPage('/admin/audit');
  const list = await screen.findByRole('table', { name: 'Журнал дій' });
  await within(list).findByText('Змінено користувача Тарас (taras@example.com)');
  const text = within(list)
    .getAllByRole('row')
    .slice(1)
    .map((item) => item.textContent.replaceAll(/\s/g, ' '));
  expect(text[0]).toContain('Ролі:глядач → автор, глядачКомандний рядок');
  expect(text[1]).toContain('Змінено правило модерації: «казино»Дія:На перевірку → Відхилити');
  expect(text[1]).toContain('Видалений або невідомий користувач');
  expect(text[2]).toContain('жодного порога → Токсичність: 50 % / 100 %');
  expect(text[3]).toContain('відео «видалено, x1»Рішення:відхилитиПричина:Реклама');
  expect(text[3]).not.toContain('id-of-check');
  expect(text[4]).toContain('Видано ключ модерації lsm_abc… (blog)Області:check, reviewОлена');
  expect(text[5]).toContain('Перейменовано категорію «Музика»Назва:Музика → Пісні');
  expect(text[6]).toContain('video.archiveОб’єкт:video, x1a:b: 1, такc:немає');
  expect(text.join()).not.toMatch(/[{}[\]"]/);
  await actions.click(button('Показати ще'));
  expect(await screen.findByText('Змінено користувача видалено, x1')).toBeVisible();
});

it('hides the service fields of a rule, but not of an unknown action', async () => {
  const rule = {
    id: 'id-of-rule',
    kind: 'stop_word',
    value: 'казино',
    action: 'reject',
    isEnabled: true,
    createdAt: '2026-12-24T09:00:00Z',
  };
  mockServer({
    ...signedIn,
    'GET /admin/audit-log': page([
      entry(3, 'moderation.rule.create', { details: { before: null, after: rule } }),
      entry(2, 'moderation.rule.update', {
        details: { before: rule, after: { ...rule, id: 'other', isEnabled: false } },
      }),
      entry(1, 'rule.archive', { details: { before: rule, after: null } }),
    ]),
  });
  openPage('/admin/audit');
  await screen.findByText('Додано правило модерації: «казино»');
  const [created, changed, unknown] = screen
    .getAllByRole('row')
    .slice(1)
    .map((row) => row.textContent);
  expect(created).toContain('Дія:Відхилити');
  expect(created).not.toMatch(/id-of-rule|createdAt|2026-12-24T/);
  expect(changed).toContain('Увімкнено:так → ні');
  expect(changed).not.toContain('id-of-rule');
  expect(unknown).toContain('id:id-of-rule');
});

it('shows decisions on names', async () => {
  const decided = (id: number, targetType: string, targetName: string | null) =>
    entry(id, 'moderation.decide', { targetType, targetName, details: { outcome: 'allow' } });
  mockServer({
    ...signedIn,
    'GET /admin/audit-log': page([
      decided(3, 'channel', '@karpaty'),
      decided(2, 'playlist', 'Тарас'),
      decided(1, 'playlist', null),
    ]),
  });
  openPage('/admin/audit');
  expect(
    await screen.findByText('Ухвалено рішення про назву й опис каналу @karpaty'),
  ).toBeVisible();
  expect(screen.getByText('Ухвалено рішення про назву плейлиста, власник Тарас')).toBeVisible();
  expect(screen.getByText(/назву плейлиста, власник видалено, x1/)).toBeVisible();
});

it('shows the log in English', async () => {
  mockServer({ ...signedIn, 'GET /admin/audit-log': page(entries) });
  openPage('/admin/audit', 'en');
  expect(await screen.findByText('Changed a moderation rule: “казино”')).toBeVisible();
  expect(screen.getByText('Command line')).toBeVisible();
  expect(screen.getByText('video.archive')).toBeVisible();
});

it('shows categories and automatic reasons in the log in English', async () => {
  const books = { slug: 'books', name: 'Книги', nameEn: 'Books' };
  mockServer({
    ...signedIn,
    'GET /admin/audit-log': page([
      entry(3, 'category.create', {
        targetType: 'category',
        details: { before: null, after: books },
      }),
      entry(2, 'category.update', {
        targetType: 'category',
        details: { before: { slug: 'music', name: 'Музика' }, after: { ...books, slug: 'music' } },
      }),
      entry(1, 'moderation.decide', {
        targetType: 'video',
        targetName: 'Похід',
        details: { outcome: 'allow', reason: 'no_violations' },
      }),
    ]),
  });
  openPage('/admin/audit', 'en');
  await screen.findByText('Added the category “Books”');
  const text = screen
    .getByRole('table', { name: 'Audit log' })
    .textContent.replaceAll('\u00a0', ' ');
  expect(text).toContain('Name:КнигиName in English:Books');
  expect(text).toContain('Renamed the category “Музика”');
  expect(text).toContain('Name in English:none → Books');
  expect(text).toContain('Reason:No violations found.');
});

it('shows reports and appeals as sentences', async () => {
  mockServer({
    ...signedIn,
    'GET /admin/audit-log': page([
      entry(3, 'report.decide', {
        targetType: 'video',
        targetName: 'Похід',
        details: { caseId: 'id-of-case', outcome: 'reject', reason: 'Насильство', reports: 2 },
      }),
      entry(2, 'appeal.create', {
        targetType: 'comment',
        targetName: 'Тарас',
        details: { before: null, after: { appeal: 'Це цитата' } },
      }),
      entry(1, 'appeal.decide', {
        targetType: 'channel',
        targetName: '@karpaty',
        details: { outcome: 'allow', reason: '', rejectedBy: 'moderator', isSameModerator: true },
      }),
    ]),
  });
  openPage('/admin/audit');
  const list = await screen.findByRole('table', { name: 'Журнал дій' });
  await within(list).findByText('Розглянуто скарги на відео «Похід»');
  const text = within(list)
    .getAllByRole('row')
    .slice(1)
    .map((item) => item.textContent);
  expect(text[0]).toContain('Людей поскаржилося:2');
  expect(text[0]).not.toContain('id-of-case');
  expect(text[1]).toContain('Подано апеляцію на коментар, автор ТарасТекст апеляції:Це цитата');
  expect(text[2]).toContain('Розглянуто апеляцію на назву й опис каналу @karpaty');
  expect(text[2]).toContain('Хто відхилив раніше:модератор');
  expect(text[2]).toContain('бо іншого модератора немає:так');
});
