// ESLint flat config — the deterministic static-analysis gate for the Svelte 5 +
// TypeScript frontend. Run with `make lint-web` (or `npm run lint`); CI runs it
// in the "Lint, vet and test" job. The rule set is deliberately pinned: every
// rule below must pass on a clean checkout.
//
// Linting is type-aware (`projectService`) so the TypeScript typing converted
// into this codebase is actually enforced, not just decorative. `prettier` owns
// formatting; eslint-config-prettier disables the stylistic rules that would
// otherwise fight it (the two must agree on line width and quoting).
import js from '@eslint/js'
import ts from 'typescript-eslint'
import svelte from 'eslint-plugin-svelte'
import security from 'eslint-plugin-security'
import prettier from 'eslint-config-prettier'
import globals from 'globals'

export default ts.config(
  {
    ignores: [
      'dist/**',
      'node_modules/**',
      'coverage/**',
      'playwright-report/**',
      'test-results/**',
      // Plain-JS tooling configs live outside the app's tsconfig; they are
      // covered by Prettier but not by the type-aware lint pass.
      'svelte.config.js',
      'eslint.config.js'
    ]
  },
  js.configs.recommended,
  ...ts.configs.recommendedTypeChecked,
  ...svelte.configs['flat/recommended'],
  // Security (SAST) for the frontend: flags eval/dynamic code, unsafe regex,
  // non-literal fs/require, prototype injection, possible timing attacks and
  // bidi/invisible characters. The plugin ships its recommended rules at "warn"
  // severity; every one is raised to "error" so the gate actually fails on a
  // finding instead of printing a warning nobody reads.
  {
    ...security.configs.recommended,
    rules: {
      ...Object.fromEntries(Object.keys(security.configs.recommended.rules).map((rule) => [rule, 'error'])),
      // detect-object-injection is the plugin's known-noisiest rule: it flags
      // every `obj[key]` access, which in typed TypeScript is normal record and
      // array indexing, not an injection sink. TypeScript already bounds the
      // key type. The rest of the security rule set stays on.
      'security/detect-object-injection': 'off'
    }
  },
  prettier,
  ...svelte.configs['flat/prettier'],
  {
    languageOptions: {
      parserOptions: {
        projectService: true,
        tsconfigRootDir: import.meta.dirname,
        extraFileExtensions: ['.svelte']
      },
      globals: {
        ...globals.browser,
        ...globals.node
      }
    },
    rules: {
      // A leading underscore is the project's idiom for "intentionally unused".
      '@typescript-eslint/no-unused-vars': ['error', { argsIgnorePattern: '^_', varsIgnorePattern: '^_' }]
    }
  },
  {
    // `.svelte` and `.svelte.ts` files are parsed by the Svelte parser, which
    // delegates the <script lang="ts"> block to the TypeScript parser.
    files: ['**/*.svelte', '**/*.svelte.ts', '**/*.svelte.js'],
    languageOptions: {
      parserOptions: {
        parser: ts.parser
      }
    }
  },
  {
    // Tests deliberately mock async APIs (so `async` methods without an
    // `await` are idiomatic) and reach into loosely-typed JSON, so the
    // type-safety family and the no-floating-promises rule are relaxed here.
    // The application code under src/ (excluding tests) keeps all of them.
    files: ['**/*.test.ts', 'src/test/**/*.ts', 'e2e/**/*.ts'],
    rules: {
      '@typescript-eslint/no-non-null-assertion': 'off',
      '@typescript-eslint/no-explicit-any': 'off',
      '@typescript-eslint/require-await': 'off',
      '@typescript-eslint/no-floating-promises': 'off',
      '@typescript-eslint/no-unsafe-assignment': 'off',
      '@typescript-eslint/no-unsafe-member-access': 'off',
      '@typescript-eslint/no-unsafe-argument': 'off',
      '@typescript-eslint/no-unsafe-call': 'off',
      '@typescript-eslint/no-unsafe-return': 'off'
    }
  }
)
