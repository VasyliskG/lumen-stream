/** Units for "ago" with their length in minutes, the longest first. */
const agoUnits: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 365 * 24 * 60],
  ['month', 30 * 24 * 60],
  ['week', 7 * 24 * 60],
  ['day', 24 * 60],
  ['hour', 60],
];

/** Counts days of the calendar where the user is, a day with a change of the clock too. */
const dayNumber = (date: Date) =>
  Date.UTC(date.getFullYear(), date.getMonth(), date.getDate()) / 86_400_000;

/** Dates and numbers in the way that is usual for the language. */
export function createFormat(language: string) {
  const number = new Intl.NumberFormat(language, { maximumFractionDigits: 4 });
  const percent = new Intl.NumberFormat(language, { style: 'percent' });
  const megabytes = new Intl.NumberFormat(language, {
    style: 'unit',
    unit: 'megabyte',
    maximumFractionDigits: 1,
  });
  const twoDigits = new Intl.NumberFormat(language, { minimumIntegerDigits: 2 });
  const date = new Intl.DateTimeFormat(language, { dateStyle: 'medium' });
  const day = new Intl.DateTimeFormat(language, { day: 'numeric', month: 'short' });
  const dateTime = new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeStyle: 'short' });

  const time = new Intl.DateTimeFormat(language, { timeStyle: 'short' });
  const fullDay = new Intl.DateTimeFormat(language, {
    weekday: 'long',
    day: 'numeric',
    month: 'long',
  });
  const weekdays = {
    long: new Intl.DateTimeFormat(language, { weekday: 'long' }),
    short: new Intl.DateTimeFormat(language, { weekday: 'short' }),
  };
  const nearDay = new Intl.RelativeTimeFormat(language, { numeric: 'auto' });
  const ago = new Intl.RelativeTimeFormat(language);
  return {
    number: (n: number) => number.format(n),
    /** 0.35 is 35%. */
    percent: (share: number) => percent.format(share),
    date: (iso: string) => date.format(new Date(iso)),
    /** A date without the year, for the axis of a chart. */
    day: (iso: string) => day.format(new Date(iso)),
    dateTime: (iso: string) => dateTime.format(new Date(iso)),
    time: (iso: string) => time.format(new Date(iso)),
    /** Monday is 0. */
    weekday: (day: number, width: 'long' | 'short') =>
      weekdays[width].format(new Date(2024, 0, 1 + day)), // 1 January 2024 was a Monday
    /** An hour of the clock, from 0 to 23. */
    hour: (hour: number) => time.format(new Date(2024, 0, 1, hour)),
    /** The heading of a day: "Today", "Yesterday", "Friday, December 25" or a date with the year. */
    calendarDay(iso: string) {
      const day = new Date(iso);
      const now = new Date();
      const daysAgo = dayNumber(now) - dayNumber(day);
      const isThisYear = day.getFullYear() === now.getFullYear();
      const text =
        daysAgo === 0 || daysAgo === 1
          ? nearDay.format(-daysAgo, 'day')
          : (isThisYear ? fullDay : date).format(day);
      return text.charAt(0).toLocaleUpperCase(language) + text.slice(1);
    },
    /** "3 days ago". Only whole units count, and the last minute is a minute too. */
    ago(iso: string) {
      const minutes = Math.max(1, Math.floor((Date.now() - Date.parse(iso)) / 60_000));
      const [unit, length] = agoUnits.find(([, length]) => minutes >= length) ?? ['minute', 1];
      return ago.format(-Math.floor(minutes / length), unit);
    },
    megabytes: (bytes: number) => megabytes.format(bytes / (1 << 20)),
    /**
     * 65 seconds is 1:05, an hour and one second is 1:00:01. Intl.DurationFormat
     * is missing in browsers that the site still supports.
     */
    duration(ms: number) {
      const total = Math.round(ms / 1000);
      const parts = [Math.floor(total / 3600), Math.floor(total / 60) % 60, total % 60];
      if (parts[0] === 0) parts.shift();
      return parts.map((part, i) => (i === 0 ? number : twoDigits).format(part)).join(':');
    },
  };
}

/**
 * Returns a function that puts a number and a word in the right form together.
 * TypeScript asks for all forms of the language; `rest` is used for fractions.
 */
export function createCount<Form extends Intl.LDMLPluralRule>(language: string, rest: Form) {
  const number = new Intl.NumberFormat(language);
  const plural = new Intl.PluralRules(language);
  return (n: number, forms: Record<Form, string>) => {
    const words: Partial<Record<Intl.LDMLPluralRule, string>> = forms;
    return `${number.format(n)} ${words[plural.select(n)] ?? forms[rest]}`;
  };
}
