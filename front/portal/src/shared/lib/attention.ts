/** One thing worth a look, and which part of its data explains it. */
export interface AttentionItem<Tab extends string = string> {
  id: string;
  tone: "warning" | "destructive";
  /** One plain sentence: what is off, with the numbers. */
  text: string;
  tab: Tab;
  /** The product it's about, when it's about one. */
  service?: string;
  /** The release, pull request or other thing it names. */
  ref?: string;
}
