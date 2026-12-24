import { ApiError } from '../api/client.ts';
import { count } from './format.ts';

/** Explains an error that is not tied to a form field. A 502 means that a service
 * behind the server does not answer, and some pages can tell more about it. */
export function errorMessage(error: unknown, badGateway?: string): string {
  if (!(error instanceof ApiError)) {
    return 'Немає зв’язку із сервером. Перевірте інтернет і спробуйте ще раз.';
  }
  if (error.status === 429) {
    const minutes = Math.ceil((error.retryAfterSeconds ?? 60) / 60);
    const wait = count(minutes, { one: 'хвилину', few: 'хвилини', many: 'хвилин' });
    return `Забагато спроб. Спробуйте через ${wait}.`;
  }
  if (error.status === 401) return 'Сеанс завершився. Увійдіть ще раз.';
  if (error.status === 502 && badGateway) return badGateway;
  if (error.status >= 500) return 'Сервер тимчасово не працює. Спробуйте трохи пізніше.';
  return 'Не вдалося виконати дію. Оновіть сторінку і спробуйте ще раз.';
}
