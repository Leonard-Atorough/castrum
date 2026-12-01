import type { Config } from "@docusaurus/types";
import type * as Preset from "@docusaurus/preset-classic";

const config: Config = {
  title: "Castrum",
  url: "https://leonard-atorough.github.io",
  baseUrl: "/castrum/",
  onBrokenLinks: "throw",
  onBrokenAnchors: "throw",
  presets: [
    [
      "classic",
      {
        docs: {
          sidebarPath: "./sidebars.ts",
          versions: {
            current: {
              label: "Development",
            },
          },
        },
        blog: {},
        theme: {
          customCss: "./src/css/custom.css",
        },
      } satisfies Preset.Options,
    ],
  ],
  themeConfig: {
    navbar: {
      title: "Castrum",
      items: [
        {
          type: "docSidebar",
          sidebarId: "docsSidebar",
          position: "left",
          label: "Documentation",
        },
        {
          to: `blog`,
          label: "Posts",
          position: "left",
        },
        {
          href: "https://github.com/leonard-atorough/castrum",
          label: "GitHub",
          position: "right",
        },
        {
          type: "docsVersionDropdown",
          position: "right",
        },
      ],
    },
  } satisfies Preset.ThemeConfig,
};

export default config;
