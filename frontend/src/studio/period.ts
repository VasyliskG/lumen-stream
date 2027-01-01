import { useSearchParams } from 'react-router';
import type { DayViews, StatsDays, StatsPeriod } from '../api/client.ts';

export const periods: StatsDays[] = [7, 28, 90];

const isDate = (text: string | null): text is string => /^\d{4}-\d\d-\d\d$/.test(text ?? '');

function readPeriod(params: URLSearchParams): StatsPeriod {
  const [from, to] = [params.get('from'), params.get('to')];
  if (isDate(from) && isDate(to)) return { from, to };
  if (params.get('allTime') === 'true') return { allTime: true };
  return { days: periods.find((value) => String(value) === params.get('days')) ?? 28 };
}

/** The period for the address of another page. */
export const periodSearch = (period: StatsPeriod) =>
  new URLSearchParams(
    Object.entries(period).map(([name, value]) => [name, String(value)]),
  ).toString();

/** The period stays in the address, so a link and the Back button keep it. */
export function usePeriod(): [StatsPeriod, (period: StatsPeriod) => void] {
  const [params, setParams] = useSearchParams();
  return [readPeriod(params), (period) => setParams(periodSearch(period), { replace: true })];
}

/** The date where the author is, some days ago. */
export function dateBefore(days: number): string {
  const date = new Date();
  date.setDate(date.getDate() - days);
  const two = (n: number) => String(n).padStart(2, '0');
  return `${date.getFullYear()}-${two(date.getMonth() + 1)}-${two(date.getDate())}`;
}

export type Step = 'day' | 'week' | 'month';
export type Bar = { from: string; to: string; views: number };

/** A chart has room for about ninety bars, so a long period is shown by weeks or months. */
export function groupDays(days: DayViews[]): { step: Step; bars: Bar[] } {
  const step: Step = days.length <= 92 ? 'day' : days.length <= 644 ? 'week' : 'month';
  const bars: Bar[] = [];
  for (const { date, views } of days) {
    const last = bars.at(-1);
    const isNew =
      step === 'day' ||
      (step === 'week' ? new Date(`${date}T00:00:00Z`).getUTCDay() === 1 : date.endsWith('-01'));
    if (!last || isNew) bars.push({ from: date, to: date, views });
    else {
      last.to = date;
      last.views += views;
    }
  }
  return { step, bars };
}
