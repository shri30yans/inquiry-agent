import type { ReactNode } from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/shared/lib/cn";

export const badgeVariants = cva(
  "inline-flex min-h-[22px] items-center gap-1 whitespace-nowrap rounded-full border px-2 text-xs font-medium transition-colors focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2",
  {
    variants: {
      tone: {
        neutral: "border-border bg-muted/70 text-secondary-foreground",
        success: "border-[#d4e8dc] bg-[#edf7f0] text-[#0f5239]",
        warning: "border-[#f2dfbd] bg-[#fff8eb] text-[#965708]",
        danger: "border-[#f1d4d1] bg-[#fff1f0] text-[#b0372e]",
        info: "border-[#d6e4f1] bg-[#eff6fc] text-[#2a5d86]",
      },
    },
    defaultVariants: { tone: "neutral" },
  },
);

export type Tone = NonNullable<VariantProps<typeof badgeVariants>["tone"]>;

export function Badge({ tone = "neutral", className, children }: { tone?: Tone; className?: string; children: ReactNode }) {
  return <span className={cn(badgeVariants({ tone }), className)}>{children}</span>;
}
