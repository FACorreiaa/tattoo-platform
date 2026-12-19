import type { Post } from "@/features/portfolio/portfolioQueries.ts";

/** How many posts the home's strip shows. */
const STRIP = 6;

function publishedTime(post: Post): number {
  return post.publishedAt === undefined ? 0 : Date.parse(post.publishedAt);
}

/** The newest published posts, as the public gallery orders them: `publishedAt`, then id, both descending. */
function newestPublished(posts: Post[]): Post[] {
  return posts
    .filter((post) => post.state === "published")
    .toSorted((one, other) => publishedTime(other) - publishedTime(one) || other.id.localeCompare(one.id))
    .slice(0, STRIP);
}

export { newestPublished };
