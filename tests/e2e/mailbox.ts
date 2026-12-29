import { expect, type Page } from '@playwright/test';

/** The API of Mailpit, see "mail" in infra/compose.yaml and the port in stack.sh. */
const mailbox = 'http://localhost:8125/api/v1';

type Found = { messages: { ID: string }[] };

async function read<T>(path: string): Promise<T> {
  const answer = await fetch(mailbox + path);
  if (!answer.ok) throw new Error(`mailbox ${path}: ${answer.status}`);
  return (await answer.json()) as T;
}

/** Waits for the letter and returns its text version. */
export async function readLetter(to: string, subject: string): Promise<string> {
  const query = new URLSearchParams({ query: `to:"${to}" subject:"${subject}"` });
  let found: Found['messages'] = [];
  await expect
    .poll(
      async () => {
        found = (await read<Found>(`/search?${query}`)).messages;
        return found.length;
      },
      { message: `letter "${subject}"`, timeout: 60_000 },
    )
    .toBe(1);
  return (await read<{ Text: string }>(`/message/${found[0]?.ID}`)).Text;
}

/** Opens the link from the letter. */
export async function openLetter(page: Page, to: string, subject: string) {
  const link = /https?:\/\/\S+/.exec(await readLetter(to, subject))?.[0];
  if (!link) throw new Error(`the letter "${subject}" has no link`);
  await page.goto(link);
}
