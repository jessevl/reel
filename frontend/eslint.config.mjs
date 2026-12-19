/**
 * @file eslint.config.mjs
 * @description ESLint flat config: typescript-eslint recommended plus React hooks; `any`, ts-ignore and non-null
 * assertions are errors. Modelled on Drift's and Harbour's configs.
 *
 * Reel's AGENTS.md sets what is restricted here: Lucide is never imported in app code (icons come from the
 * line kit), and the modules Frameer owns are imported from `@frameer/...`, never copied into the app.
 */
import js from '@eslint/js';
import globals from 'globals';
import reactHooks from 'eslint-plugin-react-hooks';
import reactRefresh from 'eslint-plugin-react-refresh';
import tseslint from 'typescript-eslint';

/** Modules that Frameer owns (`@frameer/...`); a same-named file in the app is a stale copy. */
const FRAMEER_OWNED = [
  'lib/colors',
  'lib/design-system',
  'lib/errors',
  'lib/haptics',
  'lib/iconUtils',
  'stores/confirmStore',
  'hooks/useAutoSave',
  'hooks/useClickOutside',
  'hooks/useHydration',
  'hooks/useLongPress',
  'hooks/useMobileDetection',
  'components/common',
  'api/claim',
  'lib/yardSignIn',
];

export default tseslint.config(
  {
    ignores: [
      'dist',
      'coverage',
      'playwright-report',
      'test-results',
      'src/frameer',
      'src/routeTree.gen.ts',
      'src/generated',
      'android',
      'native-shell',
    ],
  },
  {
    extends: [js.configs.recommended, ...tseslint.configs.recommended],
    files: ['**/*.{ts,tsx}'],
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
      'react-refresh/only-export-components': 'warn',
      '@typescript-eslint/ban-ts-comment': 'error',
      '@typescript-eslint/no-explicit-any': 'error',
      '@typescript-eslint/no-non-null-assertion': 'error',
      'no-restricted-imports': [
        'error',
        {
          paths: [{ name: 'lucide-react', message: 'Icons come from the line kit (LineIcon, @frameer/icons); never import Lucide in app code.' }],
          patterns: [
            {
              // Imports of the app's own files: through the alias, or relative.
              regex: `^(@/|\\.{1,2}/).*(${FRAMEER_OWNED.join('|')})(/.*)?$`,
              message: 'This module lives in Frameer. Import it from @frameer/... instead of keeping a copy in the app.',
            },
          ],
        },
      ],
    },
  },
);
