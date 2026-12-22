// The APIs as the portal describes them. Status, success rate and p95
// come from stored Cloudflare and Grafana rollups in later phases; nothing
// here is ever fetched from the services themselves.

export type ServiceId = "identityx" | "payssage" | "univents" | "informd" | "wspr";

export interface Service {
  id: ServiceId;
  name: string;
  description: string;
  apiUrl: string;
  /** Its website, when it has one. */
  front?: string;
  dir: string;
  /** Where the analytics come from (never called directly). */
  analytics: {
    /** Cloudflare zone holding the API host. */
    zoneId: string;
    apiHost: string;
    /** Worker in front of the API container, and the website's Worker. */
    apiWorker: string;
    frontWorker?: string;
    neonProject: string;
  };
}

export const SERVICES: readonly Service[] = [
  {
    id: "identityx",
    name: "IdentityX",
    description: "Login, accounts, organizations, projects and API keys.",
    apiUrl: "https://api.identityx.trieoh.com",
    front: "https://identityx.com.br",
    dir: "api/identityx",
    analytics: {
      zoneId: "6fa6890c8818fbdec24d20546ab06f08",
      apiHost: "api.identityx.trieoh.com",
      apiWorker: "identityx-api",
      frontWorker: "identityx",
      neonProject: "polished-cherry-16008596",
    },
  },
  {
    id: "payssage",
    name: "Payssage",
    description: "Payments through MercadoPago.",
    apiUrl: "https://api.payssage.trieoh.com",
    front: "https://payssage.trieoh.com",
    dir: "api/payssage",
    analytics: {
      zoneId: "6fa6890c8818fbdec24d20546ab06f08",
      apiHost: "api.payssage.trieoh.com",
      apiWorker: "payssage-api",
      frontWorker: "payssage",
      neonProject: "morning-dust-60423037",
    },
  },
  {
    id: "univents",
    name: "Univents",
    description: "Events: tickets, check-in, badges and certificates.",
    apiUrl: "https://api.univents.com.br",
    front: "https://univents.com.br",
    dir: "api/univents",
    analytics: {
      zoneId: "d9faa8d4b3c1255a18993cd7aea4732f",
      apiHost: "api.univents.com.br",
      apiWorker: "univents-api",
      frontWorker: "univents",
      neonProject: "misty-rain-93311770",
    },
  },
  {
    id: "informd",
    name: "Informd",
    description: "Forms and their responses.",
    apiUrl: "https://api.informd.trieoh.com",
    front: "https://informd.trieoh.com",
    dir: "api/informd",
    analytics: {
      zoneId: "6fa6890c8818fbdec24d20546ab06f08",
      apiHost: "api.informd.trieoh.com",
      apiWorker: "informd-api",
      frontWorker: "informd",
      neonProject: "silent-leaf-43044269",
    },
  },
  {
    id: "wspr",
    name: "WSPR",
    description: "Keeps the services' secrets and hands them over when they start.",
    apiUrl: "https://api.wspr.trieoh.com",
    dir: "api/wspr",
    analytics: {
      zoneId: "6fa6890c8818fbdec24d20546ab06f08",
      apiHost: "api.wspr.trieoh.com",
      apiWorker: "wspr-api",
      neonProject: "fancy-sunset-48048165",
    },
  },
];

export function findService(id: string): Service | undefined {
  return SERVICES.find((service) => service.id === id);
}

export const REPO_URL = "https://github.com/TrieOH/TheTree";
