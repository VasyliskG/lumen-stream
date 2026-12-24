import { createContext, useContext, useState } from 'react';
import type { Language, LoadedLanguage } from './languages.ts';
import type { Messages, Text } from './messages.ts';

type LanguageState = LoadedLanguage & {
  /** Downloads the texts and shows them. Throws when they cannot be downloaded. */
  choose: (language: Language) => Promise<void>;
};

export const LanguageContext = createContext<LanguageState | null>(null);

export function useLanguage(): LanguageState {
  const state = useContext(LanguageContext);
  if (!state) throw new Error('LanguageProvider is missing');
  return state;
}

/** The texts in the language of the interface. */
export function useMessages(): Messages {
  return useLanguage().messages;
}

/** State for a notice. It follows the language while it is on the screen. */
export function useText(): [string, (text?: Text) => void] {
  const t = useMessages();
  // In an object, because React would call a function instead of saving it.
  const [state, setState] = useState<{ text?: Text }>({});
  return [state.text?.(t) ?? '', (text) => setState({ text })];
}
