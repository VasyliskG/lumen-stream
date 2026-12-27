module.exports = {
  preset: 'jest-expo/android',
  setupFiles: ['./src/polyfills.ts'],
  setupFilesAfterEnv: ['./src/test/setup.ts'],
  testMatch: ['<rootDir>/src/**/*.test.{ts,tsx}'],
  // The texts of the site have to use the same React, see metro.config.js.
  modulePaths: ['<rootDir>/node_modules'],
  moduleNameMapper: {
    '^react$': '<rootDir>/node_modules/react',
    '^react/(.*)$': '<rootDir>/node_modules/react/$1',
  },
  transformIgnorePatterns: [
    '/node_modules/(?!(.pnpm|react-native|@react-native|@react-native-community|expo|@expo|expo-modules-core|@formatjs|openapi-fetch|openapi-typescript-helpers|standard-navigation))',
  ],
};
