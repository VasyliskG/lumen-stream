import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Subtitles } from '../api/client.ts';
import { mockServer, openPage, user } from '../test/app.tsx';
import { fitsScreen } from './subtitleText.ts';

vi.mock('../watch/playback.ts', () => ({ play: () => ({ stop: () => 0 }) }));

const address = '/studio/videos/v1/subtitles';
const line = (startMs: number, text: string, draftText: string | null = null) => ({
  startMs,
  endMs: startMs + 2000,
  text,
  draftText,
});
const subtitles: Subtitles = {
  version: 3,
  status: 'published',
  reason: null,
  isEnabled: true,
  isAutomatic: true,
  lines: [line(1000, 'Ми вийшли на говерлу'), line(65_000, 'Далі був дощ')],
};

function open(own: Subtitles, extra: Parameters<typeof mockServer>[0] = {}) {
  const calls = mockServer({
    'GET /me': { status: 200, body: { ...user, roles: ['author', 'viewer'], channelId: 'c1' } },
    'GET /studio/videos/v1': {
      status: 200,
      body: { id: 'v1', title: 'Похід', status: 'published' },
    },
    [`GET ${address}`]: { status: 200, body: own },
    ...extra,
  });
  return { calls, ...openPage(address) };
}

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => vi.unstubAllGlobals());

it('sends only the changed lines and tells what viewers see meanwhile', async () => {
  const updated: Subtitles = {
    ...subtitles,
    version: 4,
    status: 'moderation',
    lines: [
      line(1000, 'Ми вийшли на говерлу', 'Ми вийшли на Говерлу'),
      line(65_000, 'Далі був дощ'),
    ],
  };
  const { actions, calls } = open(subtitles, {
    [`PUT ${address}`]: { status: 200, body: updated },
  });
  const field = await screen.findByRole('textbox', { name: 'Текст о 0:01' });
  await actions.clear(field);
  await actions.type(field, 'Ми вийшли на Говерлу');
  expect(screen.getByText('Не збережено: 1 рядок')).toBeInTheDocument();
  await actions.click(screen.getByRole('button', { name: 'Зберегти зміни' }));

  expect(await screen.findByText('Збережено, текст на перевірці')).toBeInTheDocument();
  expect(calls.find(({ key }) => key === `PUT ${address}`)?.body).toEqual({
    version: 3,
    lines: [{ startMs: 1000, text: 'Ми вийшли на Говерлу' }],
  });
  expect(screen.getByText('Глядачі поки бачать: Ми вийшли на говерлу')).toBeInTheDocument();
  expect(screen.getByText('На перевірці')).toBeInTheDocument();
});

it('keeps the typed text when the subtitles have changed elsewhere', async () => {
  const { actions } = open(subtitles, {
    [`PUT ${address}`]: { status: 409, body: { error: 'changed' } },
  });
  const field = await screen.findByRole('textbox', { name: 'Текст о 1:05' });
  await actions.type(field, ' і град');
  await actions.click(screen.getByRole('button', { name: 'Зберегти зміни' }));
  expect(await screen.findByText(/змінилися в іншій вкладці/)).toBeInTheDocument();
  expect(field).toHaveValue('Далі був дощ і град');
});

it('does not send a line that is too long for the screen', async () => {
  const { actions, calls } = open(subtitles);
  const field = await screen.findByRole('textbox', { name: 'Текст о 0:01' });
  fireEvent.change(field, { target: { value: 'слово '.repeat(20) } });
  await actions.click(screen.getByRole('button', { name: 'Зберегти зміни' }));
  expect(field).toHaveFocus();
  expect(field).toHaveAccessibleDescription(/Скоротіть/);
  expect(calls.some(({ key }) => key.startsWith('PUT'))).toBe(false);
});

it('plays the video from a line', async () => {
  const { actions } = open(subtitles);
  const button = await screen.findByRole('button', { name: 'Відтворити з 1:05' });
  const video = screen.getByLabelText<HTMLVideoElement>('Відео для перевірки субтитрів');
  video.play = vi.fn(() => Promise.resolve());
  await actions.click(button);
  expect(video.currentTime).toBe(65);
  expect(video.play).toHaveBeenCalled();
});

it('turns the subtitles off for viewers', async () => {
  let isEnabled = true;
  const { actions, calls } = open(subtitles, {
    [`GET ${address}`]: () => ({ status: 200, body: { ...subtitles, isEnabled } }),
    [`PUT ${address}/visibility`]: (body) => {
      ({ isEnabled } = body as { isEnabled: boolean });
      return { status: 204 };
    },
  });
  const box = await screen.findByRole('checkbox', { name: 'Показувати субтитри глядачам' });
  await actions.click(box);
  await waitFor(() => expect(box).not.toBeChecked());
  expect(calls.find(({ key }) => key.endsWith('/visibility'))?.body).toEqual({ isEnabled: false });
});

it('explains why there is nothing to correct', async () => {
  open({ ...subtitles, status: 'missing', lines: [] });
  const main = await screen.findByRole('main');
  expect(await within(main).findByText(/Субтитрів ще немає/)).toBeInTheDocument();
  expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
});

it('measures the text like the platform does', () => {
  expect(fitsScreen('')).toBe(true);
  expect(fitsScreen(`${'а'.repeat(42)} ${'б'.repeat(42)}`)).toBe(true);
  expect(fitsScreen(`${'а'.repeat(42)} ${'б'.repeat(42)} в`)).toBe(false);
  expect(fitsScreen('а'.repeat(43))).toBe(false);
});
