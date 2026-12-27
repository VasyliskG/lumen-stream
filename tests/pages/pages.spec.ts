import { readFileSync } from 'node:fs';
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { newAddress } from '../stack.ts';
import type { Pages } from './data.setup.ts';

let pages: Pages;
test.beforeAll(() => {
  pages = JSON.parse(readFileSync('test-results/pages.json', 'utf8')) as Pages;
});

/** Opens a page and waits until nothing on it is loading. */
async function open(page: Page, path: string) {
  await page.goto(path);
  await expect(page.locator('h1')).toBeVisible();
  // "Завантажуємо відео…"
  const texts = page.locator('main [role=status]').filter({ hasText: /…$/ });
  await expect(
    texts.or(page.locator('.skeleton, main [aria-busy=true]')),
    `${path} is still loading`,
  ).toHaveCount(0);
}

async function violations(page: Page, place: string): Promise<string[]> {
  // The buttons of the queue show the key that presses them, and their names do not have it.
  const { violations } = await new AxeBuilder({ page })
    .disableRules('label-content-name-mismatch')
    .analyze();
  return violations.flatMap(({ id, nodes }) =>
    nodes.map(
      ({ target, failureSummary }) => `${place}: ${id} ${target.join(' ')}\n${failureSummary}`,
    ),
  );
}

for (const colorScheme of ['light', 'dark'] as const) {
  for (const width of [1440, 360]) {
    for (const who of ['guest', 'user'] as const) {
      test(`${who}, ${colorScheme}, ${width} px: axe finds nothing`, async ({ browser }) => {
        const context = await browser.newContext({
          colorScheme,
          viewport: { width, height: 800 },
          storageState: who === 'user' ? pages.state : undefined,
          extraHTTPHeaders: { 'X-Forwarded-For': newAddress() },
        });
        const page = await context.newPage();
        const found: string[] = [];
        for (const path of pages[who]) {
          await open(page, path);
          found.push(...(await violations(page, path)));
          const extra = await page.evaluate(
            () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
          );
          if (extra > 0) found.push(`${path}: is ${extra} px wider than the window`);
        }
        await context.close();
        expect(found.join('\n\n')).toBe('');
      });
    }
  }
}

test('windows and the menu pass axe too', async ({ browser }) => {
  const context = await browser.newContext({ storageState: pages.state });
  const page = await context.newPage();
  const found: string[] = [];
  await open(page, '/playlists');
  await page.getByRole('button', { name: 'Створити плейлист' }).click();
  found.push(...(await violations(page, 'new playlist')));
  await page.getByRole('button', { name: 'Скасувати' }).click();
  await page.getByRole('button', { name: /^Видалити/ }).click();
  found.push(...(await violations(page, 'question')));
  await page.getByRole('button', { name: 'Скасувати' }).click();
  await page.getByRole('button', { name: /^Меню/ }).click();
  found.push(...(await violations(page, 'menu')));
  await context.close();
  expect(found.join('\n\n')).toBe('');
});

/** What is wrong with the element that has the focus now, or null at the end of the page. */
function checkFocus(): { name: string; problems: string[] } | null {
  type Seen = Window & { lastFocus?: Element };
  const seen = window as Seen;
  const element = document.activeElement;
  if (!element || element === document.body) return null;
  const problems: string[] = [];
  const name = `<${element.tagName.toLowerCase()} class="${element.className}"> ${element.textContent.trim().slice(0, 40)}`;
  if (element instanceof HTMLElement && element.tabIndex > 0) problems.push('has its own order');
  const last = seen.lastFocus;
  if (last && !(last.compareDocumentPosition(element) & Node.DOCUMENT_POSITION_FOLLOWING)) {
    problems.push('comes after an element that is below it');
  }
  seen.lastFocus = element;

  const hasOutline = (part: Element, pseudo?: string) => {
    const { outlineStyle, outlineWidth } = getComputedStyle(part, pseudo);
    return outlineStyle !== 'none' && parseFloat(outlineWidth) > 0;
  };
  // Cards and hidden inputs show the focus on the box around them or beside them.
  let isMarked = hasOutline(element, '::after');
  for (let part: Element | null = element; part && !isMarked; part = part.parentElement) {
    isMarked = hasOutline(part);
  }
  const next = element.nextElementSibling;
  if (!isMarked && !(next && hasOutline(next))) problems.push('does not show the focus');

  const box = element.getBoundingClientRect();
  const isOnScreen =
    box.bottom > 0 && box.right > 0 && box.top < innerHeight && box.left < innerWidth;
  if (!isOnScreen) problems.push('has the focus outside the window');
  return { name, problems };
}

for (const width of [1440, 360]) {
  test(`the focus goes through every page in order, ${width} px`, async ({ browser }) => {
    const found: string[] = [];
    for (const who of ['guest', 'user'] as const) {
      const context = await browser.newContext({
        viewport: { width, height: 800 },
        storageState: who === 'user' ? pages.state : undefined,
        extraHTTPHeaders: { 'X-Forwarded-For': newAddress() },
      });
      const page = await context.newPage();
      for (const path of pages[who]) {
        await open(page, path);
        let steps = 0;
        for (; steps < 300; steps++) {
          await page.keyboard.press('Tab');
          const focus = await page.evaluate(checkFocus);
          if (!focus) break;
          found.push(...focus.problems.map((problem) => `${path}: ${focus.name} ${problem}`));
        }
        // The header alone has more than three stops.
        if (steps < 3 || steps === 300) found.push(`${path}: ${steps} stops`);
      }
      await context.close();
    }
    expect(found.join('\n')).toBe('');
  });
}
