/**
 * Test mode is of the whole server, and the API doesn't say whether it is on.
 * So whoever runs a server like that says it to the console too.
 */
export const testMode = import.meta.env.VITE_INTENT_TEST_MODE === "true";
