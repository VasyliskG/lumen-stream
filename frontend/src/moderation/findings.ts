import type { QueueItem } from '../api/client.ts';

/** Categories that the moderation service gives without machine-learning models. */
export const categoryLabels: Record<string, string> = {
  stop_word: 'Заборонені слова',
  max_links: 'Забагато посилань',
  max_length: 'Задовгий текст',
  unchecked: 'Не перевірено автоматично',
};

export function categoryLabel(category: string): string {
  return categoryLabels[category] ?? category;
}

const partLabels: Record<string, string> = {
  title: 'Назва',
  description: 'Опис',
  tags: 'Теги',
  comment: 'Коментар',
  frame: 'Кадри',
};

export function partLabel(label: string): string {
  return partLabels[label] ?? label;
}

type Finding = QueueItem['findings'][number];

/** The service explains its findings in English, for any application. */
function explain({ analyzer, category, confidence, explanation }: Finding): string {
  const word = /^contains the stop word "(.*)"$/.exec(explanation)?.[1];
  if (word) return `заборонене слово «${word}»`;
  const limit = /^(\d+) (links|characters), the limit is (\d+)$/.exec(explanation);
  if (limit) {
    return `${limit[2] === 'links' ? 'посилань' : 'символів'} ${limit[1]}, дозволено ${limit[3]}`;
  }
  const name = categoryLabels[category]?.toLowerCase() ?? category;
  if (analyzer === 'rules' || category === 'unchecked') return name;
  return `${name}, впевненість ${Math.round(confidence * 100)}%`;
}

/** One line for each problem. The same problem of several frames is told once. */
export function describeFindings(findings: Finding[]): string[] {
  return [...new Set(findings.map((f) => `${partLabel(f.label)}: ${explain(f)}`))];
}
