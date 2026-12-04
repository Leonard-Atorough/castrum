import type { Config } from "@docusaurus/types";
import type * as Preset from "@docusaurus/preset-classic";
import type { BlogContent } from "@docusaurus/plugin-content-blog";

const config: Config = {
  title: "Castrum",
  url: "https://leonard-atorough.github.io",
  baseUrl: "/castrum/",
  onBrokenLinks: "throw",
  onBrokenAnchors: "throw",
  plugins: [
    () => ({
      name: "homepage-posts",
      allContentLoaded({ allContent, actions }) {
        const blog = allContent["docusaurus-plugin-content-blog"]?.default as
          | BlogContent
          | undefined;
        if (!blog) {
          throw new Error("The homepage requires the default blog plugin.");
        }
        const posts = blog.blogPosts
          .filter(({ metadata }) => !metadata.unlisted)
          .sort((a, b) => b.metadata.date.getTime() - a.metadata.date.getTime())
          .slice(0, 3)
          .map(({ metadata }) => ({
            title: metadata.title,
            permalink: metadata.permalink,
            date: metadata.date.toISOString(),
          }));
        actions.setGlobalData(posts);
      },
    }),
  ],
  presets: [
    [
      "classic",
      {
        docs: {
          sidebarPath: "./sidebars.ts",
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
      ],
    },
  } satisfies Preset.ThemeConfig,
};

export default config;
