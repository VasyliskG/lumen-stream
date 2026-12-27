/** Round whole numbers from zero to the first one that is not less than `most`, five at most. */
export function axisMarks(most: number): number[] {
  const power = 10 ** Math.floor(Math.log10(Math.max(1, most / 4)));
  const step = [1, 2, 5, 10].map((n) => n * power).find((n) => n * 4 >= most) ?? most;
  const count = Math.max(1, Math.ceil(most / step));
  return Array.from({ length: count + 1 }, (_, i) => i * step);
}

/** Up to four columns that get a label, more do not fit on a phone. The last one, today, always has it. */
export function everyNth(length: number): number[] {
  const step = Math.max(1, Math.ceil(length / 4));
  return Array.from({ length }, (_, i) => i).filter((i) => (length - 1 - i) % step === 0);
}
