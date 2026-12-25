import { screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { guest, menuItem, mockServer, openPage, user } from '../test/app.tsx';
import { nextPath } from './guards.ts';

const password = 'long enough password';

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => vi.unstubAllGlobals());

describe('registration', () => {
  async function fill(actions: ReturnType<typeof openPage>['actions']) {
    await actions.type(await screen.findByLabelText('Ім’я'), ' Олена ');
    await actions.type(screen.getByLabelText('Електронна пошта'), user.email);
    await actions.type(screen.getByLabelText('Пароль'), password);
    await actions.click(screen.getByRole('button', { name: 'Створити акаунт' }));
  }

  it('creates an account, saves the chosen topics and opens the home page', async () => {
    const calls = mockServer({
      'POST /auth/register': { status: 201, body: user },
      'GET /categories': {
        status: 200,
        body: [
          { id: 1, slug: 'education', name: 'Освіта', nameEn: 'Education' },
          { id: 4, slug: 'music', name: 'Музика', nameEn: 'Music' },
        ],
      },
      'PUT /me/categories': { status: 204 },
    });
    const { actions, location } = openPage('/register');
    await fill(actions);

    const save = await screen.findByRole('button', { name: 'Зберегти теми' });
    expect(save).toBeDisabled();
    await actions.click(await screen.findByRole('checkbox', { name: 'Музика' }));
    await actions.click(save);

    await waitFor(() => expect(location()).toBe('/'));
    expect(calls).toContainEqual({
      key: 'POST /auth/register',
      body: { displayName: 'Олена', email: user.email, password },
    });
    expect(calls).toContainEqual({ key: 'PUT /me/categories', body: { categoryIds: [4] } });
    expect(screen.getByText('Олена')).toBeInTheDocument();
  });

  it('does not return to the topics after they are skipped', async () => {
    mockServer({
      'POST /auth/register': { status: 201, body: user },
      'GET /categories': { status: 200, body: [] },
    });
    const { actions, location } = openPage('/register?next=%2Fwelcome');
    await fill(actions);
    await actions.click(await screen.findByRole('link', { name: 'Пропустити' }));

    await waitFor(() => expect(location()).toBe('/'));
  });

  it('explains invalid fields without calling the server', async () => {
    const calls = mockServer({});
    const { actions } = openPage('/register');
    await actions.type(await screen.findByLabelText('Пароль'), 'short');
    await actions.click(screen.getByRole('button', { name: 'Створити акаунт' }));

    const name = screen.getByLabelText('Ім’я');
    expect(name).toBeInvalid();
    expect(name).toHaveFocus();
    expect(name).toHaveAccessibleDescription(/від 2 до 50 символів/);
    expect(screen.getByLabelText('Електронна пошта')).toBeInvalid();
    expect(screen.getByLabelText('Пароль')).toHaveAccessibleDescription(/щонайменше 10/);
    expect(calls.map((call) => call.key)).toEqual(['GET /me']);
  });

  it('points to the email that is already registered', async () => {
    mockServer({ 'POST /auth/register': { status: 409, body: { error: 'taken' } } });
    const { actions } = openPage('/register');
    await fill(actions);

    expect(await screen.findByText(/вже існує/)).toBeInTheDocument();
    expect(screen.getByLabelText('Електронна пошта')).toHaveFocus();
    expect(screen.getByLabelText('Пароль')).toHaveValue(password);
  });
});

describe('sign-in', () => {
  async function signIn(actions: ReturnType<typeof openPage>['actions']) {
    await actions.type(await screen.findByLabelText('Електронна пошта'), user.email);
    await actions.type(screen.getByLabelText('Пароль'), password);
    await actions.click(screen.getByRole('button', { name: 'Увійти' }));
  }

  it('returns to the page that asked for it', async () => {
    mockServer({
      'POST /auth/login': { status: 200, body: user },
      'GET /categories': { status: 200, body: [] },
    });
    const { actions, location } = openPage('/welcome');
    await screen.findByRole('heading', { name: 'Вхід' });
    expect(location()).toBe('/login?next=%2Fwelcome');
    await signIn(actions);

    expect(await screen.findByRole('heading', { name: 'Що вам цікаво?' })).toBeInTheDocument();
  });

  it.each([
    [{ status: 401 }, 'Неправильна пошта або пароль.'],
    [{ status: 403 }, 'Цей акаунт заблоковано адміністратором.'],
    [
      { status: 429, headers: { 'Retry-After': '241' } },
      'Забагато спроб. Спробуйте через 5 хвилин.',
    ],
    [{ status: 502 }, 'Сервер тимчасово не працює. Спробуйте трохи пізніше.'],
  ])('explains the answer %o', async (reply, message) => {
    mockServer({ 'POST /auth/login': reply });
    const { actions } = openPage('/login');
    await signIn(actions);

    expect(await screen.findByRole('alert')).toHaveTextContent(message);
  });

  it('shows and hides the password', async () => {
    mockServer({});
    const { actions } = openPage('/login');
    const input = await screen.findByLabelText('Пароль');
    expect(input).toHaveAttribute('type', 'password');
    await actions.click(screen.getByRole('button', { name: 'Показати пароль' }));
    expect(input).toHaveAttribute('type', 'text');
    await actions.click(screen.getByRole('button', { name: 'Сховати пароль' }));
    expect(input).toHaveAttribute('type', 'password');
  });

  it('is skipped for a signed-in user', async () => {
    mockServer({ 'GET /me': { status: 200, body: user } });
    const { location } = openPage('/login');
    await screen.findByText('Олена');
    await waitFor(() => expect(location()).toBe('/'));
  });
});

describe('session', () => {
  it('ends with the sign-out button', async () => {
    let session = true;
    mockServer({
      'GET /me': () => (session ? { status: 200, body: user } : guest),
      'POST /auth/logout': () => {
        session = false;
        return { status: 204 };
      },
    });
    const { actions } = openPage('/');
    await actions.click(await menuItem('button', 'Вийти'));

    expect(await screen.findByRole('link', { name: 'Увійти' })).toBeInTheDocument();
    expect(screen.queryByText('Олена')).not.toBeInTheDocument();
  });

  it('expires while topics are being chosen', async () => {
    mockServer({
      'GET /me': { status: 200, body: user },
      'GET /categories': {
        status: 200,
        body: [{ id: 1, slug: 'education', name: 'Освіта', nameEn: 'Education' }],
      },
      'PUT /me/categories': guest,
    });
    const { actions, location } = openPage('/welcome');
    await actions.click(await screen.findByRole('checkbox', { name: 'Освіта' }));
    await actions.click(screen.getByRole('button', { name: 'Зберегти теми' }));

    await screen.findByRole('heading', { name: 'Вхід' });
    expect(location()).toBe('/login?next=%2Fwelcome');
  });
});

it('reports an unknown address', async () => {
  mockServer({});
  openPage('/nope');
  expect(await screen.findByRole('heading', { name: 'Такої сторінки немає' })).toBeInTheDocument();
});

it.each([
  ['/login', '/'],
  ['/login?next=%2Fwelcome%3Fa%3D1', '/welcome?a=1'],
  ['/login?next=https%3A%2F%2Fevil.example%2F', '/'],
  ['/login?next=%2F%2Fevil.example', '/'],
  ['/login?next=%2F%5Cevil.example', '/'],
  ['/login?next=%2Flogin%3Fa%3D1', '/'],
  ['/login?next=javascript%3Aalert(1)', '/'],
])('nextPath(%s) is %s', (url, want) => {
  expect(nextPath(url)).toBe(want);
});
