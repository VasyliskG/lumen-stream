import { useRouter } from 'expo-router';
import { StyleSheet, View } from 'react-native';
import { useMessages } from '../i18n/messages.ts';
import { Button } from '../ui/Button.tsx';
import { Txt } from '../ui/Txt.tsx';
import { space, useColors } from '../ui/theme.ts';
import { hideEnded, useSession } from './session.ts';

type Props = {
  /** On a page without a header: the height of the bar of the system. */
  topInset: number;
};

/** Without it the application would quietly turn into the one of a guest. */
export function EndedNotice({ topInset }: Props) {
  const t = useMessages();
  const colors = useColors();
  const router = useRouter();
  const { hasEnded } = useSession();
  if (!hasEnded) return null;
  return (
    <View
      accessibilityLiveRegion="polite"
      style={[styles.notice, { backgroundColor: colors.raised, paddingTop: space.m + topInset }]}
    >
      <Txt>{t.common.sessionExpired}</Txt>
      <View style={styles.buttons}>
        <Button label={t.common.signIn} onPress={() => router.push('/login')} />
        <Button isQuiet label={t.common.close} onPress={hideEnded} />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  notice: { padding: space.m, gap: space.s },
  buttons: { flexDirection: 'row', flexWrap: 'wrap', gap: space.s },
});
