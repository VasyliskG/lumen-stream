import { focusManager, QueryClientProvider } from '@tanstack/react-query';
import { DarkTheme, DefaultTheme, Stack, ThemeProvider } from 'expo-router';
import { StatusBar } from 'expo-status-bar';
import { useEffect, useState } from 'react';
import { AppState, useColorScheme, View } from 'react-native';
import { SafeAreaProvider, SafeAreaView } from 'react-native-safe-area-context';
import { followSession, newQueryClient } from '../api/queries.ts';
import { useMessages } from '../i18n/messages.ts';
import { ServerForm } from '../session/ServerForm.tsx';
import { useSession } from '../session/session.ts';
import { useColors } from '../ui/theme.ts';

/** The tabs stay under a page that was opened from a link. */
export const unstable_settings = { anchor: '(tabs)' };

export default function RootLayout() {
  const t = useMessages();
  const colors = useColors();
  const isDark = useColorScheme() === 'dark';
  const { server } = useSession();
  const [queryClient] = useState(newQueryClient);

  useEffect(() => followSession(queryClient), [queryClient]);
  // Old data is loaded again when the user comes back to the application.
  useEffect(() => {
    const { remove } = AppState.addEventListener('change', (state) =>
      focusManager.setFocused(state === 'active'),
    );
    return remove;
  }, []);

  const base = isDark ? DarkTheme : DefaultTheme;
  const theme = {
    ...base,
    colors: {
      ...base.colors,
      primary: colors.action,
      background: colors.wall,
      card: colors.wall,
      text: colors.ink,
      border: colors.hairline,
    },
  };

  return (
    <SafeAreaProvider>
      <StatusBar style={isDark ? 'light' : 'dark'} />
      <QueryClientProvider client={queryClient}>
        <ThemeProvider value={theme}>
          {server ? (
            <Stack screenOptions={{ headerBackButtonDisplayMode: 'minimal' }}>
              <Stack.Screen name="(tabs)" options={{ headerShown: false }} />
              <Stack.Screen name="videos/[videoId]" options={{ title: t.common.video }} />
              <Stack.Screen name="shorts/[videoId]" options={{ headerShown: false }} />
              <Stack.Screen name="playlists/index" options={{ title: t.common.playlists }} />
              <Stack.Screen
                name="playlists/[playlistId]"
                options={{ title: t.playlists.playlist }}
              />
              <Stack.Screen name="login" options={{ title: t.auth.signInTitle }} />
              <Stack.Screen name="register" options={{ title: t.auth.registerTitle }} />
              <Stack.Screen name="server" options={{ title: t.mobile.server }} />
            </Stack>
          ) : (
            <View style={{ flex: 1, backgroundColor: colors.wall }}>
              <SafeAreaView style={{ flex: 1 }}>
                <ServerForm />
              </SafeAreaView>
            </View>
          )}
        </ThemeProvider>
      </QueryClientProvider>
    </SafeAreaProvider>
  );
}
