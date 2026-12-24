import { ApiError, type Rule, type RuleInput } from '../api/client.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import type { FieldErrors, FormFailure } from '../ui/Form.tsx';
import { count } from '../ui/format.ts';
import { characters, onlyErrors } from '../ui/validate.ts';

export type RuleKind = Rule['kind'];

export const noService = 'Сервіс модерації не відповідає. Спробуйте трохи пізніше.';

const maxRules = 1000; // the limit of the service
const maxWordLength = 200;

type KindText = {
  title: string;
  about: string;
  valueLabel: string;
  /** Limits of the service; a stop word has none. */
  range?: { min: number; max: number };
};

export const ruleKinds: Record<RuleKind, KindText> = {
  stop_word: {
    title: 'Стоп-слова',
    about:
      'Спрацьовує, коли в тексті є це слово або фраза цілком. Великі літери й повтори літер не заважають, а інші форми слова — окремі правила: «казино» не знайде «казиношний».',
    valueLabel: 'Слово або фраза',
  },
  max_links: {
    title: 'Кількість посилань',
    about: 'Спрацьовує, коли в одному тексті більше посилань, ніж дозволено.',
    valueLabel: 'Скільки посилань дозволено',
    range: { min: 0, max: 1000 },
  },
  max_length: {
    title: 'Довжина тексту',
    about: 'Спрацьовує, коли один текст довший, ніж дозволено.',
    valueLabel: 'Скільки символів дозволено',
    range: { min: 1, max: 20000 },
  },
};

export const kindOrder: RuleKind[] = ['stop_word', 'max_links', 'max_length'];

export const actionLabels: Record<RuleInput['action'], string> = {
  review: 'На перевірку',
  reject: 'Відхилити',
};

/** "«казино»", "Не більше 3 посилань". */
export function ruleName({ kind, value }: Pick<Rule, 'kind' | 'value'>): string {
  if (kind === 'stop_word') return `«${value}»`;
  const forms =
    kind === 'max_links'
      ? { one: 'посилання', few: 'посилань', many: 'посилань' }
      : { one: 'символу', few: 'символів', many: 'символів' };
  return `Не більше ${count(Number(value), forms)}`;
}

/** The service compares Latin letters as the Cyrillic ones they look like. */
export const hasLatin = (value: string) => /\p{Script=Latin}/u.test(value);

export function validateRule({ kind, value }: RuleInput): FieldErrors<RuleInput> {
  const { range } = ruleKinds[kind];
  if (range) {
    const n = Number(value);
    const isRight = /^\d+$/.test(value) && n >= range.min && n <= range.max;
    return onlyErrors({
      value: isRight ? undefined : `Вкажіть ціле число від ${range.min} до ${range.max}`,
    });
  }
  return onlyErrors({
    value: !/[\p{L}\p{N}]/u.test(value)
      ? 'Вкажіть слово: потрібна хоча б одна літера або цифра'
      : characters(value) > maxWordLength
        ? `Слово або фраза має бути не довша за ${maxWordLength} символів`
        : undefined,
  });
}

export function ruleFailure(error: unknown, ruleCount: number): FormFailure<RuleInput> {
  if (error instanceof ApiError) {
    if (error.status === 400 && error.fields.value) {
      return { fields: { value: 'Це значення не підходить, перевірте довжину й символи' } };
    }
    if (error.status === 409) {
      return ruleCount >= maxRules
        ? { message: `Правил уже ${maxRules}. Видаліть непотрібне, щоб додати нове.` }
        : { fields: { value: 'Таке правило вже є' } };
    }
  }
  return { message: errorMessage(error, noService) };
}

export const sameRule = (a: RuleInput, b: RuleInput) =>
  a.kind === b.kind && a.value === b.value && a.action === b.action && a.isEnabled === b.isEnabled;
