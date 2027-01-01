import {
  getEventBySlugQuery,
  listJoinedEventsQuery,
  listOwnedEventsQuery,
  listPublicEventsQuery,
} from "@gen/queries";
import "./upload-association";

export const allPublicEventsQueryOptions = () => listPublicEventsQuery();

export const publicEventBySlugQueryOptions = (slug: string) =>
  getEventBySlugQuery(slug);

export const allOwnEventsQueryOptions = () => listOwnedEventsQuery();

export const allJoinedEventsQueryOptions = () => listJoinedEventsQuery();
