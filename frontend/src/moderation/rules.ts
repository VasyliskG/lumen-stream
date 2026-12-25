import { ApiError, type Rule, type RuleInput } from '../api/client.ts';
import type { Messages, Text } from '../i18n/messages.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import type { FieldErrors, FormFailure } from '../ui/Form.tsx';
import { characters, onlyErrors } from '../ui/validate.ts';

export type RuleKind = Rule['kind'];

export const noService: Text = (t) => t.moderation.noService;

const maxRules = 1000; // the limit of the service
const maxWordLength = 200;

/** Limits of the service for the value; a stop word has none. */
export const ranges: Partial<Record<RuleKind, { min: number; max: number }>> = {
  max_links: { min: 0, max: 1000 },
  max_length: { min: 1, max: 20000 },
};

export const kindOrder: RuleKind[] = ['stop_word', 'max_links', 'max_length'];

export const actions: RuleInput['action'][] = ['review', 'reject'];

/** The word in quotes or "At most 3 links". */
export function ruleName(t: Messages, { kind, value }: Pick<Rule, 'kind' | 'value'>): string {
  if (kind === 'stop_word') return t.moderation.stopWord(value);
  const max = Number(value);
  return kind === 'max_links' ? t.moderation.maxLinks(max) : t.moderation.maxCharacters(max);
}

/** The service compares Latin letters as the Cyrillic ones they look like. */
export const hasLatin = (value: string) => /\p{Script=Latin}/u.test(value);

export function validateRule({ kind, value }: RuleInput): FieldErrors<RuleInput> {
  const range = ranges[kind];
  if (range) {
    const n = Number(value);
    const isRight = /^\d+$/.test(value) && n >= range.min && n <= range.max;
    return onlyErrors({
      value: isRight ? undefined : (t) => t.moderation.rangeWrong(range.min, range.max),
    });
  }
  return onlyErrors({
    value: !/[\p{L}\p{N}]/u.test(value)
      ? (t) => t.moderation.wordRequired
      : characters(value) > maxWordLength
        ? (t) => t.moderation.wordLong(maxWordLength)
        : undefined,
  });
}

export function ruleFailure(error: unknown, ruleCount: number): FormFailure<RuleInput> {
  if (error instanceof ApiError) {
    if (error.status === 400 && error.fields.value) {
      return { fields: { value: (t) => t.moderation.valueRefused } };
    }
    if (error.status === 409) {
      return ruleCount >= maxRules
        ? { message: (t) => t.moderation.tooManyRules(maxRules) }
        : { fields: { value: (t) => t.moderation.sameRule } };
    }
  }
  return { message: errorMessage(error, noService) };
}

export const sameRule = (a: RuleInput, b: RuleInput) =>
  a.kind === b.kind && a.value === b.value && a.action === b.action && a.isEnabled === b.isEnabled;
