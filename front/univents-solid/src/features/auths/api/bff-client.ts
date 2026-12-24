import { httpBffTransport } from "@trieoh/front-core/auth/bff/client";
import { withBffResilience } from "@/shared/lib/resilient-transport";

export const bffTransport = withBffResilience(httpBffTransport);
