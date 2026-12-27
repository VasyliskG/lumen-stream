const js = require('@eslint/js');
const reactHooks = require('eslint-plugin-react-hooks');
const tseslint = require('typescript-eslint');

const message = 'Texts of the interface belong to the dictionaries in src/i18n.';
const textProps =
  'label|fullLabel|hint|text|title|placeholder|accessibilityLabel|accessibilityHint';
const texts = [
  'Literal[raw=/\\p{Script=Cyrillic}/u]',
  'TemplateElement[value.raw=/\\p{Script=Cyrillic}/u]',
  'JSXText[value=/\\p{L}/u]',
  `JSXAttribute[name.name=/^(${textProps})$/] > Literal[value=/\\p{L}/u]`,
].map((selector) => ({ selector, message }));

module.exports = tseslint.config(
  { ignores: ['android', 'ios', '.expo', 'src/api/platform.ts'] },
  {
    files: ['**/*.{ts,tsx}'],
    extends: [js.configs.recommended, ...tseslint.configs.recommended],
    plugins: { 'react-hooks': reactHooks },
    rules: reactHooks.configs.recommended.rules,
  },
  {
    files: ['src/**/*.{ts,tsx}'],
    ignores: ['src/i18n/**', 'src/test/**', '**/*.test.{ts,tsx}'],
    rules: { 'no-restricted-syntax': ['error', ...texts] },
  },
);
