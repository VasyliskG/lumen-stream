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
  const dateTime = new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeStyle: 'short' });

  return {
    number: (n: number) => number.format(n),
    /** 0.35 is 35%. */
    percent: (share: number) => percent.format(share),
    date: (iso: string) => date.format(new Date(iso)),
    dateTime: (iso: string) => dateTime.format(new Date(iso)),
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
