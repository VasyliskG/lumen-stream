import { useId, useState } from 'react';
import { useMessages } from '../i18n/context.ts';
import { Icon } from './Icon.tsx';
import { chooseTheme, currentTheme, themes } from './theme.ts';

export function ThemeChoice() {
  const t = useMessages();
  const [chosen, setChosen] = useState(currentTheme);
  const name = useId();
  return (
    <fieldset className="theme">
      <legend className="visually-hidden">{t.common.theme}</legend>
      {themes.map((theme) => (
        <label key={theme} title={t.common.themes[theme]}>
          <input
            type="radio"
            name={name}
            aria-label={t.common.themes[theme]}
            checked={theme === chosen}
            onChange={() => {
              chooseTheme(theme);
              setChosen(theme);
            }}
          />
          <Icon name={theme} />
        </label>
      ))}
    </fieldset>
  );
}
