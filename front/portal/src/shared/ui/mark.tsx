/** Growth rings: the portal's mark, for a repo called TheTree. */
export function Mark(props: { class?: string; plain?: boolean }) {
  return (
    <svg viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="2.6" class={props.class} aria-hidden="true">
      <circle cx="16" cy="16" r="14" />
      <circle cx="14.6" cy="17.4" r="8.6" />
      <circle cx="13.4" cy="18.6" r="3.6" fill={props.plain ? "currentColor" : "var(--accent)"} stroke="none" />
    </svg>
  );
}
