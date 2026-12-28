import type { ExpoConfig } from 'expo/config';

/**
 * The development version may use plain HTTP, because a computer in a home network has no
 * certificate. It is a separate application, so it never replaces the real one on a phone.
 */
const isDevelopment = process.env.APP_VARIANT === 'development';

/** The address that the application starts with. Without it the application asks for one. */
const serverUrl = process.env.LUMEN_SERVER_URL;
if (serverUrl && !isDevelopment && !serverUrl.startsWith('https://')) {
  throw new Error('LUMEN_SERVER_URL must start with https:// outside of the development version');
}

const room = '#151a33';

const config: ExpoConfig = {
  name: isDevelopment ? 'lumen dev' : 'lumen-stream',
  slug: 'lumen-stream',
  scheme: isDevelopment ? 'lumen-stream-dev' : 'lumen-stream',
  version: '0.1.0',
  orientation: 'portrait',
  userInterfaceStyle: 'automatic',
  icon: './assets/icon.png',
  android: {
    package: isDevelopment ? 'ua.lumenstream.dev' : 'ua.lumenstream',
    adaptiveIcon: { foregroundImage: './assets/icon-foreground.png', backgroundColor: room },
    // expo-video and expo-image do not need them, the template adds them for every project.
    blockedPermissions: [
      'android.permission.READ_EXTERNAL_STORAGE',
      'android.permission.WRITE_EXTERNAL_STORAGE',
      'android.permission.SYSTEM_ALERT_WINDOW',
    ],
  },
  ios: { bundleIdentifier: 'ua.lumenstream' },
  plugins: [
    'expo-router',
    'expo-secure-store',
    'expo-localization',
    'expo-image',
    'expo-status-bar',
    ['expo-video', { supportsBackgroundPlayback: false, supportsPictureInPicture: false }],
    ['expo-build-properties', { android: { usesCleartextTraffic: isDevelopment } }],
  ],
  // Expo turns an empty value into {}, which looks like an address.
  extra: { isDevelopment, ...(serverUrl && { serverUrl }) },
};

export default config;
