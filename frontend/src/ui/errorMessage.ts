import { ApiError } from '../api/client.ts';

const minuteForms: Record<Intl.LDMLPluralRule, string> = {
  zero: 'хвилин',
  one: 'хвилину',
  two: 'хвилини',
  few: 'хвилини',
  many: 'хвилин',
  other: 'хвилини',
};
const plural = new Intl.PluralRules('uk');

/** Explains an error that is not tied to a form field. */
export function errorMessage(error: unknown): string {
  if (!(error instanceof ApiError)) {
    return 'Немає зв’язку із сервером. Перевірте інтернет і спробуйте ще раз.';
  }
  if (error.status === 429) {
    const minutes = Math.ceil((error.retryAfterSeconds ?? 60) / 60);
    return `Забагато спроб. Спробуйте через ${minutes} ${minuteForms[plural.select(minutes)]}.`;
  }
  if (error.status === 401) return 'Сеанс завершився. Увійдіть ще раз.';
  if (error.status >= 500) return 'Сервер тимчасово не працює. Спробуйте трохи пізніше.';
  return 'Не вдалося виконати дію. Оновіть сторінку і спробуйте ще раз.';
}
