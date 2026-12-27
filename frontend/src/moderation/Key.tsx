/** The key that does the same as the button. Screen readers get it from the button. */
export function Key({ letter }: { letter: string }) {
  return <kbd aria-hidden="true">{letter}</kbd>;
}
