import { cn } from "#/shared/lib/utils";

export function FormError({
  children,
  className,
}: {
  children: string;
  className?: string;
}) {
  return (
    <p
      role="alert"
      className={cn(
        "text-sm text-destructive empty:hidden dark:text-destructive-foreground",
        className,
      )}
    >
      {children}
    </p>
  );
}
