import { Link } from "react-router";
import { SearchX } from "lucide-react";
import { EmptyState } from "@/shared/ui/States";

export function NotFound() {
  return (
    <EmptyState
      icon={<SearchX size={20} aria-hidden />}
      title="This page doesn't exist"
      description="The link may be out of date, or the item was removed."
      action={<Link to="/app">Go to your workspace</Link>}
    />
  );
}
