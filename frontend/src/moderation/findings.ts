import type { QueueItem } from '../api/client.ts';
import { labelOf, type Messages } from '../i18n/messages.ts';

export const categoryLabel = (t: Messages, category: string): string =>
  labelOf(t.moderation.categories, category) ?? category;

export const partLabel = (t: Messages, label: string): string =>
  labelOf(t.moderation.parts, label) ?? label;

type Finding = QueueItem['findings'][number];

/** The service explains its findings in English, for any application. */
function explain(t: Messages, { analyzer, category, confidence, explanation }: Finding): string {
  const word = /^contains the stop word "(.*)"$/.exec(explanation)?.[1];
  if (word) return t.moderation.foundWord(word);
  const limit = /^(\d+) (links|characters), the limit is (\d+)$/.exec(explanation);
  if (limit) {
    const [found, max] = [Number(limit[1]), Number(limit[3])];
    return limit[2] === 'links'
      ? t.moderation.foundLinks(found, max)
      : t.moderation.foundCharacters(found, max);
  }
  const name = labelOf(t.moderation.categories, category)?.toLowerCase() ?? category;
  if (analyzer === 'rules' || category === 'unchecked') return name;
  return t.moderation.foundByModel(name, confidence);
}

/** One line for each problem. The same problem of several frames is told once. */
export function describeFindings(t: Messages, findings: Finding[]): string[] {
  return [
    ...new Set(findings.map((f) => t.moderation.finding(partLabel(t, f.label), explain(t, f)))),
  ];
}
