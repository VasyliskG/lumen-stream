import { ApiError, type Threshold } from '../api/client.ts';
import type { Messages, Text } from '../i18n/messages.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import type { FieldErrors, FormFailure } from '../ui/Form.tsx';
import { characters, onlyErrors } from '../ui/validate.ts';
import { categoryLabel } from './findings.ts';
import { noService } from './rules.ts';

export const maxThresholds = 50; // the limit of the service
const maxCategoryLength = 50;

/** A row of the form. The key stays the same when other rows are removed. */
export type Row = { key: number; threshold?: Threshold };

/** What is typed in, by the name of the field: "3.category". */
export type Typed = Record<string, string>;

type Part = keyof Threshold;
export const fieldName = ({ key }: Row, part: Part) => `${key}.${part}`;

/** 0.35 is 35. The rounding hides the error of binary fractions. */
export const toPercent = (share: number) => Number((share * 100).toFixed(4));

export function readThresholds(data: FormData): Typed {
  return Object.fromEntries([...data].map(([name, value]) => [name, String(value).trim()]));
}

export function toThresholds(rows: Row[], typed: Typed): Threshold[] {
  const text = (row: Row, part: Part) => typed[fieldName(row, part)] ?? '';
  return rows.map((row) => ({
    category: text(row, 'category'),
    reviewAt: Number(text(row, 'reviewAt')) / 100,
    rejectAt: Number(text(row, 'rejectAt')) / 100,
  }));
}

export function validateThresholds(rows: Row[], typed: Typed): FieldErrors<Typed> {
  const errors: Record<string, Text | undefined> = {};
  const seen = new Set<string>();
  for (const row of rows) {
    const category = typed[fieldName(row, 'category')] ?? '';
    errors[fieldName(row, 'category')] = !category
      ? (t) => t.moderation.categoryRequired
      : characters(category) > maxCategoryLength
        ? (t) => t.moderation.categoryLong(maxCategoryLength)
        : seen.has(category)
          ? (t) => t.moderation.categoryRepeated
          : undefined;
    seen.add(category);

    const review = percentError(typed[fieldName(row, 'reviewAt')]);
    const reject = percentError(typed[fieldName(row, 'rejectAt')]);
    const isReversed =
      Number(typed[fieldName(row, 'reviewAt')]) > Number(typed[fieldName(row, 'rejectAt')]);
    errors[fieldName(row, 'reviewAt')] =
      review ?? (!reject && isReversed ? (t) => t.moderation.reviewAboveReject : undefined);
    errors[fieldName(row, 'rejectAt')] = reject;
  }
  return onlyErrors(errors) as FieldErrors<Typed>;
}

function percentError(text: string | undefined): Text | undefined {
  const n = Number(text);
  return !text || !(n >= 0 && n <= 100) ? (t) => t.moderation.percentWrong : undefined;
}

export function thresholdsFailure(error: unknown, rows: Row[]): FormFailure<Typed> {
  if (error instanceof ApiError && error.status === 400) {
    const refused: Text = (t) => t.moderation.thresholdRefused;
    // The service names the fields by the position in the list: "0.category".
    const fields = Object.keys(error.fields).flatMap((field) => {
      const [position, part] = field.split('.');
      const row = rows[Number(position)];
      return row && part ? [[`${row.key}.${part}`, refused]] : [];
    });
    if (fields.length > 0) return { fields: Object.fromEntries(fields) as FieldErrors<Typed> };
  }
  return { message: errorMessage(error, noService) };
}

export const sameThresholds = (a: Threshold[], b: Threshold[]) =>
  a.length === b.length &&
  a.every((t, i) => {
    const other = b[i];
    return (
      t.category === other?.category &&
      t.reviewAt === other.reviewAt &&
      t.rejectAt === other.rejectAt
    );
  });

/** "nudity: 40 % / 80 %; spam: 50\u00a0% / 90 %". */
export function describeThresholds(t: Messages, thresholds: Threshold[]): string {
  if (thresholds.length === 0) return t.moderation.noThresholds;
  return thresholds
    .map(({ category, reviewAt, rejectAt }) =>
      t.moderation.threshold(categoryLabel(t, category), toPercent(reviewAt), toPercent(rejectAt)),
    )
    .join('; ');
}
