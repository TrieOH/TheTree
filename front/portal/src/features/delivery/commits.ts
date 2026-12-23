import { REPO } from "./model";

// Which commits a release carried isn't stored anywhere: GitHub already knows,
// and answers anyone for a public repo. The reader's browser asks when a
// release is opened, up to 60 times an hour, so each answer is kept.

export interface Comparison {
  /** Newest first, merges left out. */
  commits: { sha: string; message: string }[];
}

export const compareUrl = (from: string, to: string) => `https://github.com/${REPO}/compare/${from}...${to}`;

const kept = new Map<string, Promise<Comparison>>();

interface CompareResponse {
  commits: { sha: string; commit: { message: string }; parents: unknown[] }[];
}

/** What went in between two tags. */
export function loadComparison(from: string, to: string): Promise<Comparison> {
  const path = `${encodeURIComponent(from)}...${encodeURIComponent(to)}`;
  const hit = kept.get(path);
  if (hit) return hit;
  const answer = fetch(`https://api.github.com/repos/${REPO}/compare/${path}`).then(async (response) => {
    if (!response.ok) throw new Error(`GitHub answered ${response.status}`);
    const body = (await response.json()) as CompareResponse;
    return {
      commits: body.commits
        .filter((c) => c.parents.length < 2)
        .map((c) => ({ sha: c.sha, message: c.commit.message }))
        .reverse(),
    };
  });
  kept.set(path, answer);
  answer.catch(() => kept.delete(path));
  return answer;
}
