import { useEffect, useRef, useState, type ReactNode } from 'react';
import { LanguageContext } from './context.ts';
import { loadLanguage, saveLanguage, type Language, type LoadedLanguage } from './languages.ts';

type Props = { initial: LoadedLanguage; children: ReactNode };

/** Gives the texts to the pages. A change of the language keeps their state. */
export function LanguageProvider({ initial, children }: Props) {
  const [current, setCurrent] = useState(initial);
  const wanted = useRef(initial.language);

  useEffect(() => {
    document.documentElement.lang = current.language;
  }, [current.language]);

  async function choose(language: Language) {
    wanted.current = language;
    const loaded = await loadLanguage(language);
    if (wanted.current !== language) return; // another choice was made meanwhile
    saveLanguage(language);
    setCurrent(loaded);
  }

  return <LanguageContext value={{ ...current, choose }}>{children}</LanguageContext>;
}
