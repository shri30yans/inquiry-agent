import { Pencil, Trash2 } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/shared/ui/table";
import type { EmailReplyTemplate } from "./api";

interface EmailReplyListProps {
  replies: EmailReplyTemplate[];
  /** Omitted for people who cannot manage templates. */
  onEdit: ((reply: EmailReplyTemplate) => void) | undefined;
  /** Omitted for people who cannot delete. */
  onDelete: ((reply: EmailReplyTemplate) => void) | undefined;
}

export function EmailReplyList({ replies, onEdit, onDelete }: EmailReplyListProps) {
  return (
    <Table>
      <TableHeader><TableRow><TableHead>Saved reply</TableHead><TableHead>Reply text</TableHead>{(onEdit || onDelete) && <TableHead className="text-right">Actions</TableHead>}</TableRow></TableHeader>
      <TableBody>
      {replies.map((reply) => (
        <TableRow key={reply.id}>
          <TableCell className="min-w-48"><strong className="break-words">{reply.label}</strong><p className="mt-1 break-words text-sm text-muted-foreground">{reply.subject || "No subject"}</p></TableCell>
          <TableCell><p className="line-clamp-2 whitespace-pre-line break-words text-sm text-secondary-foreground">{reply.body_text}</p></TableCell>
          {onEdit || onDelete ? (
            <TableCell className="text-right">
              <div className="flex justify-end gap-1">
              {onEdit ? (
                <Button size="icon" variant="ghost" aria-label={`Edit ${reply.label}`} onClick={() => { onEdit(reply); }}>
                  <Pencil size={14} aria-hidden />
                </Button>
              ) : null}
              {onDelete ? (
                <Button size="icon" variant="ghost" aria-label={`Delete ${reply.label}`} onClick={() => { onDelete(reply); }}>
                  <Trash2 size={14} aria-hidden />
                </Button>
              ) : null}
              </div>
            </TableCell>
          ) : null}
        </TableRow>
      ))}
      </TableBody>
    </Table>
  );
}
