export type CsvValue = string | number | null;

/** A text that begins like a formula would run in a spreadsheet, and viewers write some of the texts. */
const safe = (text: string) => (/^[=+\-@\t\r]/.test(text) ? `'${text}` : text);

function cell(value: CsvValue): string {
  if (value === null) return '';
  if (typeof value === 'number') return String(value);
  const text = safe(value);
  return /[",\r\n]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text;
}

/** A missing number is an empty cell, so it does not look like zero. */
export const toCsv = (rows: CsvValue[][]) =>
  rows.map((row) => `${row.map(cell).join(',')}\r\n`).join('');

export function downloadCsv(name: string, rows: CsvValue[][]) {
  // Without the mark at the start Excel does not read Cyrillic letters.
  const url = URL.createObjectURL(new Blob(['\uFEFF', toCsv(rows)], { type: 'text/csv' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = `${name}.csv`;
  link.click();
  URL.revokeObjectURL(url);
}
