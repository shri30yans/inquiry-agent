import { Pencil, Trash2 } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import type { WhatsAppTemplate } from "./api";
import styles from "./TemplateList.module.css";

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
    <ul className={styles.list}>
      {templates.map((template) => (
        <li key={template.id} className={styles.row}>
          <div className={styles.copy}>
            <strong className={styles.title}>{template.label}</strong>
            <span className={styles.meta}>
              {template.provider_template_name} · {template.language} · {variableSummary(template.body_parameter_count)}
            </span>
            <span className={styles.meta}>
              {template.account_name ? `${template.account_name} · ${template.account_address}` : template.account_address}
            </span>
          </div>
          {onEdit || onDelete ? (
            <div className={styles.actions}>
              {onEdit ? (
                <Button size="sm" variant="ghost" icon={<Pencil size={14} aria-hidden />} aria-label={`Edit ${template.label}`} onClick={() => { onEdit(template); }}>
                  Edit
                </Button>
              ) : null}
              {onDelete ? (
            <Button size="sm" variant="ghost" icon={<Trash2 size={14} aria-hidden />} aria-label={`Delete ${template.label}`} onClick={() => { onDelete(template); }}>
              Delete
            </Button>
              ) : null}
            </div>
          ) : null}
        </li>
      ))}
    </ul>
  );
}
