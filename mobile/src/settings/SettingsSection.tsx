import { StyleSheet, View } from 'react-native';
import { useMessages } from '../i18n/messages.ts';
import { Choice } from '../ui/Choice.tsx';
import { space } from '../ui/theme.ts';
import { Txt } from '../ui/Txt.tsx';
import { chooseLanguage, chooseTheme, languages, themes, useSettings } from './settings.ts';

/** The language and the theme of the application, when they differ from the phone. */
export function SettingsSection() {
  const t = useMessages();
  const { theme, language } = useSettings();
  const languageNames = { system: t.common.themes.system, ...t.mobile.languages };
  return (
    <View>
      <Txt kind="heading">{t.common.settings}</Txt>
      <Txt tone="muted">{t.mobile.language}</Txt>
      <View style={styles.wide}>
        <Choice
          label={t.mobile.language}
          value={language}
          options={languages.map((value) => ({ value, label: languageNames[value] }))}
          onChoose={chooseLanguage}
        />
      </View>
      <Txt tone="muted">{t.common.theme}</Txt>
      <View style={styles.wide}>
        <Choice
          label={t.common.theme}
          value={theme}
          options={themes.map((value) => ({ value, label: t.common.themes[value] }))}
          onChoose={chooseTheme}
        />
      </View>
    </View>
  );
}

// The rows scroll up to the edges of the screen.
const styles = StyleSheet.create({ wide: { marginHorizontal: -space.m } });
