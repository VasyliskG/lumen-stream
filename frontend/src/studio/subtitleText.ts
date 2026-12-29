import { characters } from '../ui/validate.ts';

const maxRows = 2;
export const maxRowLength = 42;

/** Whether the platform can break the text into two rows for the screen. */
export function fitsScreen(text: string): boolean {
  let rows = 0;
  let length = Infinity;
  for (const word of text.split(/\s+/).filter(Boolean)) {
    const added = characters(word);
    if (added > maxRowLength) return false;
    if (length + 1 + added <= maxRowLength) {
      length += 1 + added;
    } else {
      rows += 1;
      length = added;
    }
  }
  return rows <= maxRows;
}
