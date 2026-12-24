import { BFF_PATH, handleBffRequest } from "./features/auths/api/bff-handler";

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    const url = new URL(request.url);
    if (request.method === "POST" && url.pathname === BFF_PATH) {
      return handleBffRequest(request, env);
    }
    return env.ASSETS.fetch(request);
  },
};
