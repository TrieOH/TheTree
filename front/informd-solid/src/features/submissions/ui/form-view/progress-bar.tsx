export interface ProgressBarProps {
  currentStep: number;
  totalSteps: number;
}

export default function ProgressBar(props: ProgressBarProps) {
  const progress = () => ((props.currentStep + 1) / props.totalSteps) * 100;

  return (
    <div class="px-6 pt-4">
      <div class="mb-2 flex items-center justify-between">
        <span class="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
          Step {props.currentStep + 1} of {props.totalSteps}
        </span>
        <span class="text-[10px] font-medium text-muted-foreground/60">
          {Math.round(progress())}%
        </span>
      </div>
      <div class="h-1 w-full overflow-hidden rounded-full bg-muted/30">
        <div
          class="h-full rounded-full bg-primary transition-all duration-500 ease-out"
          style={{ width: `${progress()}%` }}
        />
      </div>
    </div>
  );
}
