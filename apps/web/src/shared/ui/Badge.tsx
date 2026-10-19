import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/shared/lib/cn";
const badgeVariants = cva("inline-flex items-center rounded-full border px-2.5 py-0.5 text-xs font-semibold transition-colors", { variants: { variant: { default: "border-transparent bg-primary text-primary-foreground", secondary: "border-transparent bg-secondary text-secondary-foreground", destructive: "border-transparent bg-destructive text-destructive-foreground", outline: "text-foreground", ai: "border-transparent bg-ai-muted text-ai-muted-foreground", success: "border-transparent bg-success-muted text-success-muted-foreground", warning: "border-transparent bg-warning-muted text-warning-muted-foreground", info: "border-transparent bg-info-muted text-info-muted-foreground", note: "border-transparent bg-note-muted text-note-muted-foreground" } }, defaultVariants: { variant: "default" } });
export interface BadgeProps extends React.HTMLAttributes<HTMLSpanElement>, VariantProps<typeof badgeVariants> {}
export function Badge({ className, variant, ...props }: BadgeProps) { return <span className={cn(badgeVariants({ variant }), className)} {...props} />; }
export { badgeVariants };
