import type { Messages } from './messages.ts';

/** The languages of the interface, The short name stands in the header. */
export const languages = {
  // Every language is written in itself.
  // eslint-disable-next-line no-restricted-syntax
  uk: { name: 'Українська', shortName: 'УК' },
  en: { name: 'English', shortName: 'EN' },
};

export type Language = keyof typeof languages;
export type LoadedLanguage = { language: Language; messages: Messages };

const storageKey = 'language';

function isLanguage(value: string | null | undefined): value is Language {
  return Boolean(value) && Object.hasOwn(languages, value ?? '');
}

/** The saved choice, then the settings of the browser, otherwise Ukrainian. */
export function preferredLanguage(): Language {
  const saved = savedLanguage();
  if (saved) return saved;
  const wanted = navigator.languages.map((tag) => tag.toLowerCase().split('-', 1)[0]);
  return wanted.find(isLanguage) ?? 'uk';
}

function savedLanguage(): Language | undefined {
  try {
    const saved = localStorage.getItem(storageKey);
    return isLanguage(saved) ? saved : undefined;
  } catch {
    return undefined; // the browser forbids the storage
  }
}

export function saveLanguage(language: Language) {
  try {
    localStorage.setItem(storageKey, language);
  } catch {
    // The choice works until the page is closed.
  }
}

/** Every language is a separate file, only the needed one is downloaded. */
export async function loadLanguage(language: Language): Promise<LoadedLanguage> {
  const { messages } = await (language === 'uk'
    ? import('./uk/index.ts')
    : import('./en/index.ts'));
  return { language, messages };
}
