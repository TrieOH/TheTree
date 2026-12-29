import { Skeleton } from "@trieoh/ui-solid";

export const ReportSkeleton = () => (
  <div class="grid gap-4 lg:grid-cols-6">
    <Skeleton class="h-40 w-full rounded-xl lg:col-span-6" />
    <Skeleton class="h-90 w-full rounded-xl lg:col-span-4" />
    <Skeleton class="h-90 w-full rounded-xl lg:col-span-2" />
  </div>
);
