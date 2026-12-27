const tones = 5; // .avatar-0 … .avatar-4 in styles/parts.css

/** The first letter of a name. The same name always has the same colour. */
export function Avatar({ name, isLarge = false }: { name: string; isLarge?: boolean }) {
  const letters = [...name.trim()];
  const sum = letters.reduce((total, letter) => total + (letter.codePointAt(0) ?? 0), 0);
  return (
    <span
      className={`avatar avatar-${sum % tones}${isLarge ? ' avatar-large' : ''}`}
      aria-hidden="true"
    >
      {letters[0]?.toLocaleUpperCase()}
    </span>
  );
}
