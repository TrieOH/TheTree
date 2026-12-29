import { Schema } from "@trieoh/front-core-solid/effect-schema";
import { AuditEntryAction } from "@trieoh/payssage-api/schemas";
import { periodSearch } from "@/features/transactions/model/period-search";
import { choice } from "@/shared/lib/search-choice";

/** The filters of an audit log, for the search of any page that has one. */
export const auditSearch = {
  ...periodSearch,
  action: choice(Object.values(AuditEntryAction)),
  /** The ID of one thing, to see all that was done to it. */
  target: Schema.optional(Schema.String),
};
