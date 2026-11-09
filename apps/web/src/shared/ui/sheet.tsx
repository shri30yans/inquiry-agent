import * as React from "react";
import * as P from "@radix-ui/react-dialog";
import { cn } from "@/shared/lib/cn";
export const Sheet = P.Root; export const SheetTrigger = P.Trigger; export const SheetClose = P.Close; export const SheetPortal = P.Portal;
export const SheetOverlay = React.forwardRef<React.ComponentRef<typeof P.Overlay>, React.ComponentPropsWithoutRef<typeof P.Overlay>>(({ className, ...props }, ref) => <P.Overlay ref={ref} className={cn("fixed inset-0 z-50 bg-foreground/20", className)} {...props} />); SheetOverlay.displayName = P.Overlay.displayName;
export const SheetContent = React.forwardRef<React.ComponentRef<typeof P.Content>, React.ComponentPropsWithoutRef<typeof P.Content> & { side?: "top" | "right" | "bottom" | "left" }>(({ side = "right", className, ...props }, ref) => <SheetPortal><SheetOverlay /><P.Content ref={ref} className={cn("fixed z-50 gap-4 bg-background p-6 shadow-lg", side === "right" && "inset-y-0 right-0 h-full w-3/4 border-l border-border sm:max-w-sm", side === "left" && "inset-y-0 left-0 h-full w-3/4 border-r border-border sm:max-w-sm", side === "top" && "inset-x-0 top-0 border-b border-border", side === "bottom" && "inset-x-0 bottom-0 border-t border-border", className)} {...props} /></SheetPortal>); SheetContent.displayName = P.Content.displayName;
export const SheetHeader = ({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) => <div className={cn("flex flex-col gap-1.5", className)} {...props} />;
export const SheetFooter = ({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) => <div className={cn("flex flex-col-reverse gap-2 sm:flex-row sm:justify-end", className)} {...props} />;
export const SheetTitle = P.Title; export const SheetDescription = P.Description;
