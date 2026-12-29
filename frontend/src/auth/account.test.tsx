import { screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { menuItem, mockServer, openPage, user } from '../test/app.tsx';

const password = 'long enough password';
const unconfirmed = { ...user, mustConfirmEmail: true };

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => vi.unstubAllGlobals());

describe('forgotten password', () => {
  it('is hidden when the platform sends no letters', async () => {
    mockServer({ 'GET /auth/settings': { status: 200, body: { canResetPassword: false } } });
    openPage('/login');
    await screen.findByLabelText('Пароль');
    expect(screen.queryByRole('link', { name: 'Забули пароль?' })).not.toBeInTheDocument();
  });

  it('does not tell whether the account exists', async () => {
    const calls = mockServer({ 'POST /auth/password-reset': { status: 202 } });
    const { actions } = openPage('/login');
    await actions.click(await screen.findByRole('link', { name: 'Забули пароль?' }));
    // The page of the sign-in has a field with the same name.
    await screen.findByRole('heading', { name: 'Скидання пароля' });
    await actions.type(screen.getByLabelText('Електронна пошта'), user.email);
    await actions.click(screen.getByRole('button', { name: 'Надіслати посилання' }));

    expect(await screen.findByText(/Якщо акаунт із поштою olena@example.com існує/)).toBeVisible();
    expect(calls).toContainEqual({
      key: 'POST /auth/password-reset',
      body: { email: user.email },
    });
  });

  it('sets a new password with the key from the link and removes it from the address', async () => {
    const calls = mockServer({ 'PUT /auth/password-reset': { status: 204 } });
    const { actions, address } = openPage('/reset-password#secret-key');
    await actions.type(await screen.findByLabelText('Новий пароль'), password);
    expect(address()).toBe('/reset-password');
    await actions.click(screen.getByRole('button', { name: 'Зберегти пароль' }));

    expect(await screen.findByRole('heading', { name: 'Пароль змінено' })).toBeInTheDocument();
    expect(calls).toContainEqual({
      key: 'PUT /auth/password-reset',
      body: { key: 'secret-key', password },
    });
  });

  it('keeps the form after a common password and explains an old link', async () => {
    let status = 400;
    mockServer({
      'PUT /auth/password-reset': () => ({
        status,
        body: { error: 'no', fields: status === 400 ? { password: 'common' } : undefined },
      }),
    });
    const { actions } = openPage('/reset-password#secret-key');
    await actions.type(await screen.findByLabelText('Новий пароль'), 'password123');
    await actions.click(screen.getByRole('button', { name: 'Зберегти пароль' }));
    expect(await screen.findByText(/надто поширений/)).toBeInTheDocument();

    status = 404;
    await actions.click(screen.getByRole('button', { name: 'Зберегти пароль' }));
    expect(await screen.findByRole('heading', { name: 'Посилання не діє' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Попросити нове' })).toHaveAttribute(
      'href',
      '/forgot-password',
    );
  });
});

describe('confirmation of the email', () => {
  it('waits for the button', async () => {
    const calls = mockServer({ 'POST /auth/email-confirmation': { status: 204 } });
    const { actions, address } = openPage('/confirm-email#secret-key');
    const button = await screen.findByRole('button', { name: 'Підтвердити пошту' });
    await waitFor(() => expect(address()).toBe('/confirm-email'));
    expect(calls.map(({ key }) => key)).toEqual(['GET /me']);
    await actions.click(button);

    expect(await screen.findByRole('heading', { name: 'Пошту підтверджено' })).toBeInTheDocument();
    expect(calls).toContainEqual({
      key: 'POST /auth/email-confirmation',
      body: { key: 'secret-key' },
    });
  });

  it.each(['/confirm-email', '/confirm-email#old'])('explains the link %s', async (path) => {
    mockServer({ 'POST /auth/email-confirmation': { status: 404, body: { error: 'gone' } } });
    const { actions } = openPage(path);
    if (path.includes('#')) {
      await actions.click(await screen.findByRole('button', { name: 'Підтвердити пошту' }));
    }
    expect(await screen.findByRole('heading', { name: 'Посилання не діє' })).toBeInTheDocument();
  });

  it('is asked for in place of the form of a new video', async () => {
    const calls = mockServer({
      'GET /me': { status: 200, body: { ...unconfirmed, channelId: 'c1' } },
      'POST /me/email-confirmation': { status: 202 },
    });
    const { actions } = openPage('/studio/new');
    expect(await screen.findByText(/Щоб завантажувати відео/)).toBeInTheDocument();
    expect(screen.queryByLabelText('Назва')).not.toBeInTheDocument();
    await actions.click(screen.getByRole('button', { name: 'Надіслати ще раз' }));

    expect(await screen.findByText(/Новий лист уже в дорозі/)).toBeInTheDocument();
    expect(calls.map(({ key }) => key)).toContain('POST /me/email-confirmation');
  });
});

describe('settings', () => {
  const laptop = {
    id: 's1',
    deviceName: 'Firefox, Linux',
    createdAt: '2026-12-20T09:00:00Z',
    lastActiveAt: '2026-12-29T09:00:00Z',
    isCurrent: true,
  };
  const phone = { ...laptop, id: 's2', deviceName: 'Pixel 9', isCurrent: false };

  it('changes the password', async () => {
    let isRight = false;
    const calls = mockServer({
      'GET /me': { status: 200, body: user },
      'GET /me/sessions': { status: 200, body: [laptop] },
      'PUT /me/password': () =>
        isRight
          ? { status: 204 }
          : { status: 400, body: { error: 'no', fields: { currentPassword: 'is wrong' } } },
    });
    const { actions, location } = openPage('/');
    await actions.click(await menuItem('link', 'Налаштування'));
    const current = await screen.findByLabelText('Поточний пароль');
    expect(location()).toBe('/settings');
    await actions.type(current, 'old password');
    await actions.type(screen.getByLabelText('Новий пароль'), password);
    await actions.click(screen.getByRole('button', { name: 'Змінити пароль' }));
    expect(await screen.findByText('Поточний пароль неправильний')).toBeInTheDocument();

    isRight = true;
    await actions.click(screen.getByRole('button', { name: 'Змінити пароль' }));
    expect(await screen.findByText(/Пароль змінено/)).toBeInTheDocument();
    expect(screen.getByLabelText('Поточний пароль')).toHaveValue('');
    expect(calls).toContainEqual({
      key: 'PUT /me/password',
      body: { currentPassword: 'old password', newPassword: password },
    });
  });

  it('ends another session, but not the current one', async () => {
    let sessions = [laptop, phone];
    mockServer({
      'GET /me': { status: 200, body: user },
      'GET /me/sessions': () => ({ status: 200, body: sessions }),
      'DELETE /me/sessions/s2': () => {
        sessions = [laptop];
        return { status: 404, body: { error: 'gone' } }; // ended in another tab before
      },
    });
    const { actions } = openPage('/settings');
    const [first, second] = await waitFor(() => {
      const rows = screen
        .getAllByRole('listitem')
        .filter((row) => row.classList.contains('session'));
      expect(rows).toHaveLength(2);
      return rows as [HTMLElement, HTMLElement];
    });
    expect(first).toHaveTextContent('Цей пристрій');
    expect(within(first).queryByRole('button')).not.toBeInTheDocument();
    await actions.click(within(second).getByRole('button', { name: 'Завершити сеанс: Pixel 9' }));

    expect(await screen.findByText('Сеанс завершено.')).toBeInTheDocument();
    expect(screen.queryByText('Pixel 9')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Завершити всі інші' })).not.toBeInTheDocument();
  });
});
