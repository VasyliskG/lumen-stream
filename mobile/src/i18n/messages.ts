import { useLocales } from 'expo-localization';
import { en } from './en.ts';
import { uk } from './uk.ts';

/** All texts of the application. Ukrainian is the main language, English repeats its keys. */
export type Messages = typeof uk;

/** A text that is chosen now and shown later, in the language that the phone has then. */
export type Text = (t: Messages) => string;

const languages: Record<string, Messages> = { uk, en };

/** The first known language of the phone, otherwise Ukrainian. */
export function messagesFor(locales: { languageCode: string | null }[]): Messages {
  for (const { languageCode } of locales) {
    if (languageCode && Object.hasOwn(languages, languageCode))
      return languages[languageCode] ?? uk;
  }
  return uk;
}

export const useMessages = () => messagesFor(useLocales());
