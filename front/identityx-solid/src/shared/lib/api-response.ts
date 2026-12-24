export function assertDataResponse(response: {
  status: number;
}): asserts response is { status: 200 | 201 } {
  if (response.status !== 200 && response.status !== 201) throw response;
}
