import { useState } from "react";
import { Check, Code2, Copy, Globe, ShieldCheck } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/shared/ui/tabs";
import { apiSnippet, identitySnippet, widgetSnippet } from "./install-snippets";

function CodeBlock({ code, label }: { code: string; label: string }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(code);
      setCopied(true);
      window.setTimeout(() => { setCopied(false); }, 1800);
    } catch {
      // Clipboard access can be blocked; the code stays selectable.
    }
  };
  return (
    <div className="relative rounded-xl bg-primary text-primary-foreground">
      <Button type="button" size="sm" variant="ghost" onClick={() => { void copy(); }} className="absolute right-2 top-2 text-primary-foreground hover:bg-primary-foreground/15 hover:text-primary-foreground" aria-label={`Copy ${label}`}>
        {copied ? <Check size={14} aria-hidden /> : <Copy size={14} aria-hidden />}{copied ? "Copied" : "Copy"}
      </Button>
      <pre tabIndex={0} className="overflow-x-auto p-5 pr-24 font-mono text-[0.8rem] leading-relaxed focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring"><code>{code}</code></pre>
    </div>
  );
}

function WidgetPreview() {
  return (
    <div aria-hidden className="mx-auto w-full max-w-[15rem] rounded-2xl border border-border bg-card p-3 shadow-pop">
      <div className="flex items-center gap-2 border-b border-border pb-2"><span className="grid size-7 place-items-center rounded-full bg-ai text-xs font-semibold text-ai-foreground">S</span><span className="text-sm font-medium text-foreground">Studio team</span></div>
      <p className="mt-3 w-fit max-w-[85%] rounded-xl rounded-bl-sm bg-secondary px-3 py-2 text-sm text-foreground">Hi! What can we help with?</p>
      <p className="ml-auto mt-2 w-fit max-w-[85%] rounded-xl rounded-br-sm bg-ai px-3 py-2 text-sm text-ai-foreground">Do you open on Saturdays?</p>
    </div>
  );
}

const points = [
  { icon: Globe, title: "Only your sites", body: "Set exact allowed origins. Requests from anywhere else are rejected." },
  { icon: ShieldCheck, title: "Know who is chatting", body: "Sign a short-lived claim on your server to link a visitor to your own customer." },
  { icon: Code2, title: "Or build your own", body: "Use the public visitor API to power any interface." },
];

export function InstallSection() {
  return (
    <section id="install" className="mx-auto w-full max-w-7xl scroll-mt-24 px-4 py-16 sm:px-6 lg:py-24">
      <div className="grid gap-10 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] lg:gap-14">
        <div>
          <h2 className="text-balance font-heading text-4xl font-normal leading-[1.04] tracking-[-0.035em] text-foreground sm:text-5xl">Live on your website with one line.</h2>
          <p className="mt-5 max-w-[44ch] text-lg leading-relaxed text-muted-foreground">Create a website channel, paste the snippet, and the widget is on your site. Email and WhatsApp connect from the same Channels page.</p>
          <ul className="mt-8 grid gap-5">
            {points.map(({ icon: Icon, title, body }) => (
              <li key={title} className="flex gap-3">
                <span className="grid size-9 shrink-0 place-items-center rounded-lg bg-secondary text-foreground"><Icon size={17} aria-hidden /></span>
                <span><span className="block text-sm font-semibold text-foreground">{title}</span><span className="block text-sm leading-relaxed text-muted-foreground">{body}</span></span>
              </li>
            ))}
          </ul>
        </div>
        <div className="grid content-start gap-6">
          <Tabs defaultValue="widget">
            <TabsList>
              <TabsTrigger value="widget">Widget</TabsTrigger>
              <TabsTrigger value="api">Visitor API</TabsTrigger>
              <TabsTrigger value="identity">Signed identity</TabsTrigger>
            </TabsList>
            <TabsContent value="widget" className="mt-3"><CodeBlock code={widgetSnippet} label="widget snippet" /></TabsContent>
            <TabsContent value="api" className="mt-3"><CodeBlock code={apiSnippet} label="API request" /></TabsContent>
            <TabsContent value="identity" className="mt-3"><CodeBlock code={identitySnippet} label="identity example" /></TabsContent>
          </Tabs>
          <WidgetPreview />
        </div>
      </div>
    </section>
  );
}
