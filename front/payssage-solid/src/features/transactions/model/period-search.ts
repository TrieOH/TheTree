import { Schema } from "@trieoh/front-core-solid/effect-schema";
import { choice } from "@/shared/lib/search-choice";

/** The fields that keep a period in the URL. `readPeriod` makes sense of them. */
export const periodSearch = {
  period: choice(["7d", "30d", "90d", "all", "custom"]),
  from: Schema.optional(Schema.String),
  to: Schema.optional(Schema.String),
};
