import { useMutation, useQuery } from '@tanstack/react-query';
import { useRouter } from 'expo-router';
import { ScrollView, StyleSheet, View } from 'react-native';
import { meQuery } from '../../api/queries.ts';
import { useMessages } from '../../i18n/messages.ts';
import { signOut } from '../../session/signIn.ts';
import { SignInPrompt } from '../../session/SignInPrompt.tsx';
import { useSession } from '../../session/session.ts';
import { SettingsSection } from '../../settings/SettingsSection.tsx';
import { Button } from '../../ui/Button.tsx';
import { errorMessage } from '../../ui/errorMessage.ts';
import { Failure, Loading } from '../../ui/States.tsx';
import { Txt } from '../../ui/Txt.tsx';
import { space } from '../../ui/theme.ts';

export default function AccountScreen() {
  const t = useMessages();
  const router = useRouter();
  const { server, token } = useSession();
  const { data: user, error, refetch } = useQuery(meQuery);
  const leave = useMutation({ mutationFn: signOut });

  return (
    <ScrollView contentContainerStyle={styles.page}>
      {!token ? (
        <SignInPrompt text={t.mobile.guest} />
      ) : user ? (
        <View>
          <Txt kind="heading">{user.displayName}</Txt>
          <Txt tone="muted">{user.email}</Txt>
        </View>
      ) : error ? (
        <Failure error={error} onRetry={() => void refetch()} />
      ) : (
        <Loading label={t.common.wait} />
      )}
      {token && (
        <Button
          isQuiet
          icon="playlists"
          label={t.common.playlists}
          onPress={() => router.push('/playlists')}
        />
      )}
      {token && (
        <Button
          isQuiet
          label={t.common.signOut}
          isDisabled={leave.isPending}
          onPress={() => leave.mutate()}
        />
      )}
      {token && leave.error && (
        <Txt tone="error" accessibilityLiveRegion="polite">
          {errorMessage(leave.error)(t)}
        </Txt>
      )}
      <SettingsSection />
      <View>
        <Txt kind="heading">{t.mobile.server}</Txt>
        <Txt tone="muted">{server}</Txt>
      </View>
      <Button isQuiet label={t.mobile.changeServer} onPress={() => router.push('/server')} />
    </ScrollView>
  );
}

const styles = StyleSheet.create({ page: { padding: space.m, gap: space.m } });
