import { useSyncExternalStore } from 'react';
import { Appearance } from 'react-native';
import { read, write } from '../storage.ts';

export const themes = ['system', 'light', 'dark'] as const;
export const languages = ['system', 'uk', 'en'] as const;

type Settings = {
  theme: (typeof themes)[number];
  language: (typeof languages)[number];
};

/** Without a choice the application follows the phone. */
let settings: Settings = {
  theme: known(themes, read('theme')),
  language: known(languages, read('language')),
};
const listeners = new Set<() => void>();
applyTheme();

function known<Value extends string>(values: readonly Value[], saved: string | null) {
  return values.find((value) => value === saved) ?? ('system' as const);
}

/** Android changes the whole application, so `useColorScheme` and system dialogs follow. */
function applyTheme() {
  Appearance.setColorScheme(settings.theme === 'system' ? 'auto' : settings.theme);
}

function change(next: Partial<Settings>) {
  settings = { ...settings, ...next };
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export const useSettings = () => useSyncExternalStore(subscribe, () => settings);

export function chooseTheme(theme: Settings['theme']) {
  write('theme', theme === 'system' ? null : theme);
  change({ theme });
  applyTheme();
}

export function chooseLanguage(language: Settings['language']) {
  write('language', language === 'system' ? null : language);
  change({ language });
}
