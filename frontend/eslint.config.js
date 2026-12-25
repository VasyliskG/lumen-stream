import js from '@eslint/js';
import jsxA11y from 'eslint-plugin-jsx-a11y-x';
import reactHooks from 'eslint-plugin-react-hooks';
import reactRefresh from 'eslint-plugin-react-refresh';
import globals from 'globals';
import tseslint from 'typescript-eslint';

const inDictionary = 'Texts of the interface belong to the dictionaries in src/i18n.';
const cyrillic = [
  'Literal[raw=/\\p{Script=Cyrillic}/u]',
  'TemplateElement[value.raw=/\\p{Script=Cyrillic}/u]',
  'JSXText[value=/\\p{Script=Cyrillic}/u]',
].map((selector) => ({ selector, message: inDictionary }));
const textAttributes =
  'aria-label|aria-description|aria-valuetext|alt|title|placeholder|label|hint|submitLabel';
const anyLanguage = [
  'JSXText[value=/\\p{L}/u]',
  // Not the values that a condition compares with.
  `JSXAttribute[name.name=/^(${textAttributes})$/] Literal[value=/\\p{L}/u]:not(BinaryExpression > Literal)`,
  `JSXAttribute[name.name=/^(${textAttributes})$/] TemplateElement[value.raw=/\\p{L}/u]`,
].map((selector) => ({ selector, message: inDictionary }));

export default tseslint.config(
  { ignores: ['dist'] },
  {
    files: ['**/*.{ts,tsx}'],
    extends: [js.configs.recommended, ...tseslint.configs.recommended, jsxA11y.configs.recommended],
    languageOptions: {
      ecmaVersion: 2022,
      globals: globals.browser,
    },
    plugins: {
      'react-hooks': reactHooks,
      'react-refresh': reactRefresh,
    },
    rules: {
      ...reactHooks.configs.recommended.rules,
      'react-refresh/only-export-components': ['warn', { allowConstantExport: true }],
    },
  },
  {
    // The languages except Ukrainian: a text copied without a translation is an error.
    files: ['src/i18n/**'],
    ignores: ['src/i18n/uk/**', '**/*.test.tsx'],
    rules: { 'no-restricted-syntax': ['error', ...cyrillic] },
  },
  {
    files: ['src/**/*.{ts,tsx}'],
    ignores: ['src/i18n/**', 'src/test/**', '**/*.test.tsx', 'src/api/platform.ts'],
    rules: { 'no-restricted-syntax': ['error', ...cyrillic, ...anyLanguage] },
  },
  {
    // The dictionaries have elements inside sentences, but no components.
    files: ['src/i18n/{uk,en}/*.tsx'],
    rules: { 'react-refresh/only-export-components': 'off' },
  },
);
