import { Tabs } from 'expo-router/js-tabs';
import type { ComponentProps } from 'react';
import { View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useMessages } from '../../i18n/messages.ts';
import { EndedNotice } from '../../session/EndedNotice.tsx';
import { Icon, type IconName } from '../../ui/Icon.tsx';
import { Txt } from '../../ui/Txt.tsx';
import { useColors } from '../../ui/theme.ts';

type Options = ComponentProps<typeof Tabs.Screen>['options'];

export default function TabsLayout() {
  const t = useMessages();
  const colors = useColors();
  const { top } = useSafeAreaInsets();

  const tab = (title: string, icon: IconName): Options => ({
    title,
    tabBarIcon: ({ color, focused }) => (
      <Icon name={icon} color={focused ? colors.action : String(color)} />
    ),
    // Five labels stand side by side, so they grow only a little with the text of the phone.
    tabBarLabel: ({ color }) => (
      <Txt numberOfLines={1} maxFontSizeMultiplier={1.2} style={{ fontSize: 12, color }}>
        {title}
      </Txt>
    ),
  });

  return (
    <View style={{ flex: 1, backgroundColor: colors.wall }}>
      <Tabs
        screenOptions={{
          tabBarActiveTintColor: colors.action,
          tabBarInactiveTintColor: colors.muted,
        }}
        screenLayout={({ children, options }) => (
          <View style={{ flex: 1 }}>
            <EndedNotice topInset={options.headerShown === false ? top : 0} />
            {children}
          </View>
        )}
      >
        <Tabs.Screen name="index" options={tab(t.common.home, 'home')} />
        <Tabs.Screen
          name="shorts"
          // The video takes the whole height.
          options={{ ...tab(t.mobile.shorts.title, 'shorts'), headerShown: false }}
        />
        <Tabs.Screen name="catalog" options={tab(t.catalog.allVideos, 'catalog')} />
        <Tabs.Screen name="history" options={tab(t.common.history, 'history')} />
        <Tabs.Screen name="account" options={tab(t.common.account, 'account')} />
      </Tabs>
    </View>
  );
}
