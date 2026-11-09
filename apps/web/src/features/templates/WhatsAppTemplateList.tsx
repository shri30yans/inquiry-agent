import { Pencil, Trash2 } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/shared/ui/table";
import type { WhatsAppTemplate } from "./api";

interface WhatsAppTemplateListProps {
  templates: WhatsAppTemplate[];
  /** Omitted for people who cannot edit. */
  onEdit: ((template: WhatsAppTemplate) => void) | undefined;
  /** Omitted for people who cannot delete. */
  onDelete: ((template: WhatsAppTemplate) => void) | undefined;
}

export function variableSummary(count: number): string {
  return `${count} body variable${count === 1 ? "" : "s"}`;
}

export function WhatsAppTemplateList({ templates, onEdit, onDelete }: WhatsAppTemplateListProps) {
  return (
    <Table>
      <TableHeader><TableRow><TableHead>Template</TableHead><TableHead>WhatsApp number</TableHead>{(onEdit || onDelete) && <TableHead className="text-right">Actions</TableHead>}</TableRow></TableHeader>
      <TableBody>
      {templates.map((template) => (
        <TableRow key={template.id}>
          <TableCell className="min-w-48"><strong className="break-words">{template.label}</strong><p className="break-words text-sm text-muted-foreground">
              {template.provider_template_name} · {template.language} · {variableSummary(template.body_parameter_count)}
            </p></TableCell>
          <TableCell className="break-words text-sm text-muted-foreground">
              {template.account_name ? `${template.account_name} · ${template.account_address}` : template.account_address}
          </TableCell>
          {onEdit || onDelete ? (
            <TableCell className="text-right"><div className="flex justify-end gap-1">
              {onEdit ? (
                <Button size="icon" variant="ghost" aria-label={`Edit ${template.label}`} onClick={() => { onEdit(template); }}>
                  <Pencil size={14} aria-hidden />
                </Button>
              ) : null}
              {onDelete ? (
                <Button size="icon" variant="ghost" aria-label={`Delete ${template.label}`} onClick={() => { onDelete(template); }}>
                  <Trash2 size={14} aria-hidden />
                </Button>
              ) : null}
            </div></TableCell>
          ) : null}
        </TableRow>
      ))}
      </TableBody>
    </Table>
  );
}
