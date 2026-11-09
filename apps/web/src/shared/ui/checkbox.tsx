import * as React from "react";
import * as P from "@radix-ui/react-checkbox";
import { Check } from "lucide-react";
import { cn } from "@/shared/lib/cn";
export const Checkbox = React.forwardRef<React.ComponentRef<typeof P.Root>, React.ComponentPropsWithoutRef<typeof P.Root>>(({ className, ...props }, ref) => <P.Root ref={ref} className={cn("peer size-4 shrink-0 rounded-sm border border-primary shadow focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50 data-[state=checked]:bg-primary data-[state=checked]:text-primary-foreground", className)} {...props}><P.Indicator className="grid place-items-center text-current"><Check className="size-3.5" /></P.Indicator></P.Root>); Checkbox.displayName = P.Root.displayName;
