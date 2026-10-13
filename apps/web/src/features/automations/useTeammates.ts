import { useMemo } from "react";
import { memberName, useMembers, type Member } from "@/features/members/api";
import type { NameOf } from "./describe";

export interface Teammates {
  members: Member[];
  /** Ids of active members, or undefined while the list is loading or unavailable. */
  memberIds: ReadonlySet<string> | undefined;
  nameOf: NameOf;
}

/** Active workspace members for assignee pickers and for naming people in rules and run traces. */
export function useTeammates(): Teammates {
  const query = useMembers();
  return useMemo(() => {
    const members = query.data ?? [];
    const byId = new Map(members.map((member) => [member.id, memberName(member)]));
    return {
      members,
      memberIds: query.data ? new Set(byId.keys()) : undefined,
      nameOf: (userId: string) => byId.get(userId) ?? "a former teammate",
    };
  }, [query.data]);
}
