import type { HTMLAttributes, ReactNode } from "react";
import { cn } from "@/shared/lib/cn";

export function Sidebar({ children, className, ...props }: HTMLAttributes<HTMLElement>) {
  return <aside role="navigation" className={cn("flex h-dvh min-h-0 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground", className)} {...props}>{children}</aside>;
}
export function SidebarHeader({ children, className }: { children: ReactNode; className?: string }) { return <div className={cn("flex min-h-14 items-center gap-2", className)}>{children}</div>; }
export function SidebarContent({ children, className }: { children: ReactNode; className?: string }) { return <div className={cn("min-h-0 flex-1 overflow-auto", className)}>{children}</div>; }
export function SidebarFooter({ children, className }: { children: ReactNode; className?: string }) { return <div className={cn("mt-auto grid gap-3 border-t border-border", className)}>{children}</div>; }
export function SidebarGroup({ children, className }: { children: ReactNode; className?: string }) { return <section className={cn("mb-5", className)}>{children}</section>; }
export function SidebarGroupLabel({ children }: { children: ReactNode }) { return <h2 className="mb-1 px-2 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">{children}</h2>; }
export function SidebarMenu({ children }: { children: ReactNode }) { return <ul className="grid gap-1">{children}</ul>; }
export function SidebarMenuItem({ children }: { children: ReactNode }) { return <li>{children}</li>; }
export function SidebarMenuButton({ children, active, ...props }: HTMLAttributes<HTMLAnchorElement> & { active?: boolean; href?: string }) {
  return <a {...props} className={cn("flex min-h-9 items-center gap-3 rounded-md px-3 text-sm font-medium text-sidebar-foreground transition-colors hover:bg-sidebar-accent hover:text-accent-foreground", active && "bg-sidebar-accent text-accent-foreground", props.className)}>{children}</a>;
}
