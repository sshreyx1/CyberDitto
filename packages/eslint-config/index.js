// Shared ESLint flat config for the web workspace.
//
// Lives in its own package so typescript-eslint resolves its `typescript`
// peer to 6.0.x here, while the apps keep TypeScript 7 (the native
// compiler, which has no JS API for typescript-eslint to drive) for `tsc`.
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTypescript from "eslint-config-next/typescript";
import tseslint from "typescript-eslint";

const strictTs = {
  files: ["**/*.ts", "**/*.tsx"],
  plugins: { "@typescript-eslint": tseslint.plugin },
  rules: {
    // MASTER_PLAN §8.5: TypeScript strict, no `any`.
    "@typescript-eslint/no-explicit-any": "error",
    "@typescript-eslint/no-unused-vars": ["error", { argsIgnorePattern: "^_", varsIgnorePattern: "^_" }],
    "@typescript-eslint/consistent-type-imports": ["error", { fixStyle: "inline-type-imports" }],
  },
};

const ignores = {
  ignores: [".next/**", "node_modules/**", "playwright-report/**", "test-results/**", "next-env.d.ts"],
};

/** For Next.js apps. */
export const next = [ignores, ...nextVitals, ...nextTypescript, strictTs];

/** For React libraries that are not a Next app (packages/ui). */
export const library = [
  ignores,
  ...nextVitals,
  ...nextTypescript,
  strictTs,
  { rules: { "@next/next/no-html-link-for-pages": "off" } },
];
