import Link from "@docusaurus/Link";
import Layout from "@theme/Layout";
import useBaseUrl from "@docusaurus/useBaseUrl";
import { usePluginData } from "@docusaurus/useGlobalData";
import styles from "./index.module.css";

const sections = [
  {
    prompt: "Want to get started quickly? Follow the",
    title: "Getting Started Tutorial",
    to: "/docs/getting%20started",
  },
  {
    prompt: "Dive deeper into the framework with our",
    title: "API Guides",
    to: "/docs/guides",
  },
  {
    prompt: "For more information on implementation details see our",
    title: "Go Documentation",
    to: "https://pkg.go.dev/github.com/Leonard-Atorough/castrum",
  },
];

type RecentPost = {
  title: string;
  permalink: string;
  date: string;
};

const features = [
  {
    number: "01",
    title: "ECS framework in Go",
    description:
      "Represent game objects with entities and Go struct components. Typed queries give systems direct access to the data they need.",
  },
  {
    number: "02",
    title: "Reusable, data-driven scenes",
    description:
      "Build scenes in Go or describe them as data. Spawn them with different properties, compose hierarchies, and preload their assets.",
  },
  {
    number: "03",
    title: "Animation states",
    description:
      "Give characters reusable animation sets with states like idle, run, and attack. Layer tracks, blend transitions, and respond to playback signals.",
  },
  {
    number: "04",
    title: "Sound with space to play",
    description:
      "Play music and sound effects, mix them on separate buses, and place sounds in the world with distance-based attenuation.",
  },
  {
    number: "05",
    title: "And more",
    description:
      "Bring your game together with cameras, collision detection, input bindings, timers, and more.",
  },
];

export default function Home() {
  const splashImage = useBaseUrl("/0-4-0-splash.png");
  const recentPosts = usePluginData("homepage-posts", undefined, { failfast: true }) as RecentPost[];

  return (
    <Layout title="Home" description="A Go-first ECS framework for 2D games, built on Ebitengine.">
      <main className={styles.home}>
        <aside className={`${styles.container} ${styles.release}`} aria-label="Latest release">
          <span>
            <strong>Latest release:</strong> Castrum v0.4.0
          </span>
          <Link to="/blog/castrum-0-4-0">Release notes &rarr;</Link>
        </aside>

        <header className={`${styles.container} ${styles.hero}`}>
          <div className={styles.heroCopy}>
            <p className={styles.eyebrow}>A 2D game framework for Go</p>
            <h1>Castrum</h1>
            <p className={styles.lede}>
              Castrum is an ECS framework for building 2D games in Go. Its built on Ebitengine which
              provides rendering, input, audio and window management.
            </p>
          </div>
          <figure className={styles.heroFigure}>
            <img
              src={splashImage}
              alt="A samurai stands beneath clouds and a crescent moon in a pixel-art mountain landscape"
            />
          </figure>
        </header>

        <section
          className={`${styles.container} ${styles.features}`}
          aria-labelledby="features-heading"
        >
          <div className={styles.featuresIntro}>
            <p className={styles.eyebrow}>What Castrum brings</p>
            <h2 id="features-heading">Tooling for building 2D games</h2>
          </div>
          <div className={styles.featureGrid}>
            {features.map((feature) => (
              <article className={styles.feature} key={feature.number}>
                <div className={styles.featureTitle}>
                  <span className={styles.featureNumber} aria-hidden="true">
                    {feature.number}
                  </span>
                  <h3>{feature.title}</h3>
                </div>
                <p>{feature.description}</p>
              </article>
            ))}
          </div>
        </section>

        <section className={`${styles.container} ${styles.section}`} aria-labelledby="docs-heading">
          <h2 id="docs-heading">Documentation</h2>
          <nav className={styles.sectionButtons} aria-labelledby="docs-heading">
            {sections.map((section) => (
              <Link className={styles.sectionButton} key={section.title} to={section.to}>
                <span>
                  <span className={styles.sectionPrompt}>{section.prompt}</span>
                  <span className={styles.sectionTitle}>{section.title}</span>
                </span>
                <span aria-hidden="true">&rarr;</span>
              </Link>
            ))}
          </nav>
        </section>

        {recentPosts.length > 0 && (
          <section className={`${styles.container} ${styles.recentPosts}`} aria-labelledby="posts-heading">
            <h2 id="posts-heading">Recent posts</h2>
            <div className={styles.postList}>
              {recentPosts.map((post) => (
                <article className={styles.post} key={post.permalink}>
                  <time dateTime={post.date}>
                    {new Intl.DateTimeFormat("en", {
                      year: "numeric",
                      month: "short",
                      day: "numeric",
                      timeZone: "UTC",
                    }).format(new Date(post.date))}
                  </time>
                  <h3><Link to={post.permalink}>{post.title}</Link></h3>
                </article>
              ))}
            </div>
          </section>
        )}
      </main>
    </Layout>
  );
}
