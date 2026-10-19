import { ArrowRight, ArrowUp, Check, MessageCircle, Send } from "lucide-react";
import type { CSSProperties } from "react";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Textarea } from "@/shared/ui/textarea";
import type { WebsiteWidgetSettings } from "./api";
import { widgetForegroundColor, type WebsiteFieldErrors } from "./websiteForm";

interface WebsiteWidgetEditorProps {
  value: WebsiteWidgetSettings;
  errors: WebsiteFieldErrors;
  onChange: (value: Partial<WebsiteWidgetSettings>) => void;
}

const palette = [
  { name: "Blue", value: "#2563eb" }, { name: "Indigo", value: "#4f46e5" },
  { name: "Violet", value: "#7c3aed" }, { name: "Rose", value: "#e11d48" },
  { name: "Orange", value: "#ea580c" }, { name: "Green", value: "#16864a" },
  { name: "Teal", value: "#0f8278" }, { name: "Cyan", value: "#0891b2" },
  { name: "Amber", value: "#d97706" }, { name: "Slate", value: "#334155" },
];
const sendIcons = [
  { value: "arrow-up", label: "Arrow up", Icon: ArrowUp },
  { value: "paper-plane", label: "Paper plane", Icon: Send },
  { value: "arrow-right", label: "Arrow right", Icon: ArrowRight },
] as const;
const radii = { rounded: "1.25rem", soft: ".8rem", square: ".3rem" } as const;

export function WebsiteWidgetEditor({ value, errors, onChange }: WebsiteWidgetEditorProps) {
  const primary = /^#[0-9a-f]{6}$/i.test(value.color) ? value.color : "#2563eb";
  const secondary = /^#[0-9a-f]{6}$/i.test(value.secondary_color) ? value.secondary_color : "#0f8278";
  const radius = radii[value.roundness];
  const previewStyle = {
    "--widget-primary": primary,
    "--widget-primary-foreground": widgetForegroundColor(primary),
    "--widget-secondary": secondary,
    "--widget-secondary-foreground": widgetForegroundColor(secondary),
    "--widget-radius": radius,
  } as CSSProperties;
  const SendIcon = sendIcons.find((item) => item.value === value.send_icon)?.Icon ?? ArrowUp;

  return (
    <section className="grid gap-5" aria-labelledby="website-widget-editor-title">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div><h2 id="website-widget-editor-title" className="text-lg font-semibold">Customize your website chat</h2><p className="mt-1 text-sm text-muted-foreground">Adjust the copy and appearance, then save. Preview updates as you make changes.</p></div>
        <span className="rounded-full border border-border bg-muted px-3 py-1 text-xs font-medium">Preview</span>
      </header>
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(17rem,.9fr)_minmax(20rem,1.1fr)]">
        <div className="grid gap-4">
          <section className="grid gap-4 rounded-lg border border-border p-4"><h3 className="text-sm font-semibold">Content</h3>
            <Field id="widget-launcher-label" label="Launcher label" value={value.launcher_label} error={errors.widgetLauncherLabel} hint="Up to 32 characters." onChange={(launcher_label) => { onChange({ launcher_label }); }} />
            <Field id="widget-title" label="Chat title" value={value.title} error={errors.widgetTitle} hint="Up to 60 characters." onChange={(title) => { onChange({ title }); }} />
            <div className="grid gap-1.5"><Label htmlFor="widget-greeting">Welcome message</Label><Textarea id="widget-greeting" value={value.greeting} onChange={(event) => { onChange({ greeting: event.target.value }); }} maxLength={280} rows={3} aria-invalid={Boolean(errors.widgetGreeting)} />{errors.widgetGreeting ? <p className="text-xs text-destructive" role="alert">{errors.widgetGreeting}</p> : <p className="text-xs text-muted-foreground">Up to 280 characters. Line breaks are supported.</p>}</div>
          </section>
          <section className="grid gap-4 rounded-lg border border-border p-4"><h3 className="text-sm font-semibold">Appearance</h3>
            <ColorPicker label="Primary color" value={value.color} safeValue={primary} error={errors.widgetColor} hint="Used for the launcher, visitor messages and send button." onChange={(color) => { onChange({ color }); }} />
            <ColorPicker label="Secondary color" value={value.secondary_color} safeValue={secondary} error={errors.widgetSecondaryColor} hint="Used for the chat header accent and brand mark." onChange={(secondary_color) => { onChange({ secondary_color }); }} />
            <div className="grid gap-1.5"><Label htmlFor="widget-roundness">Corner style</Label><Select value={value.roundness} onValueChange={(roundness) => { onChange({ roundness: roundness as WebsiteWidgetSettings["roundness"] }); }}><SelectTrigger id="widget-roundness"><SelectValue /></SelectTrigger><SelectContent><SelectItem value="rounded">Rounded</SelectItem><SelectItem value="soft">Soft corners</SelectItem><SelectItem value="square">Square</SelectItem></SelectContent></Select><p className="text-xs text-muted-foreground">Controls the chat panel, message bubbles and launcher.</p>{errors.widgetRoundness ? <p role="alert" className="text-xs text-destructive">{errors.widgetRoundness}</p> : null}</div>
            <fieldset className="grid gap-2"><legend className="text-sm font-medium">Send button icon</legend><div className="grid grid-cols-3 gap-2">{sendIcons.map(({ value: icon, label, Icon }) => <button key={icon} type="button" className="grid min-h-16 justify-items-center gap-1 rounded-md border border-border p-2 text-xs hover:bg-accent focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring aria-pressed:border-primary aria-pressed:bg-accent" aria-pressed={value.send_icon === icon} onClick={() => { onChange({ send_icon: icon }); }}><Icon size={18} aria-hidden />{label}</button>)}</div>{errors.widgetSendIcon ? <p role="alert" className="text-xs text-destructive">{errors.widgetSendIcon}</p> : null}</fieldset>
          </section>
        </div>
        <aside className="relative grid min-h-[32rem] content-end justify-items-end gap-3 overflow-hidden rounded-xl border border-border bg-muted p-4 max-sm:min-h-[28rem]" style={previewStyle} aria-label="Website chat live preview">
          <div className="absolute inset-x-4 top-4 flex justify-between text-[10px] font-medium uppercase tracking-wider text-muted-foreground"><span>Your website</span><span>Live preview</span></div>
          <div className="absolute inset-x-4 bottom-4 top-12 rounded-lg border border-border bg-background p-4"><div className="flex h-8 items-center justify-between border-b border-border pb-2 text-xs text-muted-foreground"><strong className="text-foreground">Your website</strong><span>Products · About · Contact</span></div><div className="mt-8 grid max-w-56 gap-2 text-sm"><span className="font-semibold text-[var(--widget-primary)]">HERE TO HELP</span><strong className="text-xl leading-tight">Make every conversation count.</strong><span className="text-muted-foreground">See how your chat will look to visitors.</span></div></div>
          <div className="relative z-10 grid w-full max-w-[21rem] grid-rows-[auto_1fr_auto_auto] overflow-hidden border border-border bg-background shadow-lg" style={{ borderRadius: "var(--widget-radius)" }}>
            <header className="flex items-center gap-3 border-b border-border border-t-4 p-3" style={{ borderTopColor: "var(--widget-secondary)" }}><span className="grid size-9 place-items-center text-sm font-bold" style={{ borderRadius: "var(--widget-radius)", background: "var(--widget-secondary)", color: "var(--widget-secondary-foreground)" }}>i</span><div className="grid min-w-0"><strong className="truncate text-sm">{value.title || "Chat with us"}</strong><span className="text-xs text-muted-foreground">Replies appear here</span></div><span className="ml-auto text-muted-foreground" aria-hidden>×</span></header>
            <div className="flex min-h-28 items-end bg-muted/40 p-3"><p className="max-w-[90%] whitespace-pre-wrap break-words rounded-xl bg-muted p-3 text-xs">{value.greeting || "Your welcome message"}</p></div>
            <div className="mx-3 flex items-center gap-2 rounded-full border border-input px-3 py-1.5 text-xs text-muted-foreground"><span>Write a message…</span><span className="ml-auto grid size-8 place-items-center rounded-full" style={{ background: "var(--widget-primary)", color: "var(--widget-primary-foreground)" }}><SendIcon size={16} aria-hidden /></span></div>
            <small className="py-2 text-center text-xs text-muted-foreground">Powered by Inquiry</small>
          </div>
          <div className="relative z-10 flex min-h-11 items-center gap-2 px-4 text-sm font-medium shadow-md" style={{ borderRadius: "var(--widget-radius)", background: "var(--widget-primary)", color: "var(--widget-primary-foreground)" }}><MessageCircle size={18} aria-hidden /><span>{value.launcher_label || "Chat"}</span></div>
        </aside>
      </div>
    </section>
  );
}

function Field({ id, label, value, onChange, error, hint }: { id: string; label: string; value: string; onChange: (value: string) => void; error?: string; hint: string }) {
  return <div className="grid gap-1.5"><Label htmlFor={id}>{label}</Label><Input id={id} value={value} onChange={(event) => { onChange(event.target.value); }} aria-invalid={Boolean(error)} />{error ? <p className="text-xs text-destructive" role="alert">{error}</p> : <p className="text-xs text-muted-foreground">{hint}</p>}</div>;
}

function ColorPicker({ label, value, safeValue, error, hint, onChange }: { label: string; value: string; safeValue: string; error?: string; hint: string; onChange: (color: string) => void }) {
  const normalized = value.toLowerCase();
  return <fieldset className="grid gap-2"><legend className="mb-2 text-sm font-medium">{label}</legend><div className="flex flex-wrap gap-2">{palette.map((color) => <button key={color.value} type="button" className="grid size-8 place-items-center rounded-full border-2 border-transparent text-white ring-offset-background focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring aria-pressed:ring-2 aria-pressed:ring-ring" style={{ backgroundColor: color.value }} aria-label={`${label}: ${color.name} ${color.value}`} aria-pressed={normalized === color.value} onClick={() => { onChange(color.value); }}>{normalized === color.value ? <Check size={15} aria-hidden /> : null}</button>)}</div><div className="grid grid-cols-2 items-end gap-3"><label className="grid gap-1.5 text-sm font-medium"><span>Custom {label.toLowerCase()}</span><Input aria-label={`Choose a custom ${label.toLowerCase()}`} type="color" value={safeValue} onChange={(event) => { onChange(event.target.value); }} className="h-10 p-1" /></label><div className="grid gap-1.5"><Label htmlFor={`color-${label.replaceAll(" ", "-").toLowerCase()}`}>Hex value</Label><Input id={`color-${label.replaceAll(" ", "-").toLowerCase()}`} value={value} maxLength={7} placeholder="#2563eb" onChange={(event) => { onChange(event.target.value); }} aria-invalid={Boolean(error)} /></div></div>{error ? <p className="text-xs text-destructive" role="alert">{error}</p> : <p className="text-xs text-muted-foreground">{hint}</p>}</fieldset>;
}
