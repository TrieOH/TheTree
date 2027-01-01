type Names<T extends string> = Readonly<Partial<Record<T, unknown>>>;

/** The names in a record, with the type they have there. */
export const keysOf = <T extends string>(record: Names<T>) =>
  Object.keys(record) as T[];

/** The text as one of the names in a record, if it is one. */
export const keyIn = <T extends string>(
  record: Names<T>,
  text: string | undefined,
) => keysOf(record).find((name) => name === text);
