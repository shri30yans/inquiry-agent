import js from "@eslint/js";
import reactHooks from "eslint-plugin-react-hooks";
import globals from "globals";
import tseslint from "typescript-eslint";

const featureAreas = [
  "agents",
  "analytics",
  "automations",
  "channels",
  "contacts",
  "escalations",
  "handling",
  "inbox",
  "knowledge",
  "members",
  "notifications",
  "overview",
  "pipeline",
  "saved-views",
  "session",
  "team",
  "templates",
];
const crossCuttingFeatures = new Set(["members", "saved-views", "session"]);

const featureBoundaries = featureAreas.map((feature) => ({
  files: [`src/features/${feature}/**/*`],
  rules: {
    "no-restricted-imports": [
      "error",
      {
        patterns: [
          {
            group: [
              "@/app",
              "@/app/**",
              ...featureAreas
                .filter((area) => area !== feature && !crossCuttingFeatures.has(area))
                .flatMap((area) => [
                  `@/features/${area}`,
                  `@/features/${area}/**`,
                  `../${area}`,
                  `../${area}/**`,
                  `../../${area}`,
                  `../../${area}/**`,
                ]),
            ],
            message:
              "Feature modules may import shared code and the session, members, and saved-views cross-cutting modules only.",
          },
        ],
      },
    ],
  },
}));

export default tseslint.config(
  { ignores: ["dist"] },
  js.configs.recommended,
  ...tseslint.configs.strictTypeChecked,
  reactHooks.configs.flat.recommended,
  {
    languageOptions: {
      globals: globals.browser,
      parserOptions: {
        projectService: true,
        tsconfigRootDir: import.meta.dirname,
      },
    },
    rules: {
      "@typescript-eslint/restrict-template-expressions": ["error", { allowNumber: true }],
    },
  },
  {
    files: ["src/shared/**/*"],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          patterns: [
            {
              group: [
                "@/app",
                "@/app/**",
                "@/features",
                "@/features/**",
                "../app",
                "../app/**",
                "../../app",
                "../../app/**",
                "../features",
                "../features/**",
                "../../features",
                "../../features/**",
              ],
              message: "Shared modules cannot import app or feature modules.",
            },
          ],
        },
      ],
    },
  },
  ...featureBoundaries,
  {
    files: ["eslint.config.js", "scripts/prerender-public.js", "e2e/**/*.cjs"],
    extends: [tseslint.configs.disableTypeChecked],
  },
  {
    files: ["e2e/**/*.cjs"],
    languageOptions: { globals: globals.node },
    rules: { "@typescript-eslint/no-require-imports": "off" },
  },
);
