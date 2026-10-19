import { Plus } from "lucide-react";

const questions = [
  { q: "Where do the answers come from?", a: "Only from what you write: known answers you approve, and knowledge entries you publish. The Agent cites the entries it used, and nothing else is a source." },
  { q: "What if it does not know the answer?", a: "The message goes to a teammate with the full conversation, according to your handling policy. The question is also logged, so you can add an answer once and cover it next time." },
  { q: "Which channels does it work on?", a: "Email (IMAP in, SMTP out), WhatsApp through the Cloud API, and a website chat widget. All three share one inbox and one set of rules." },
  { q: "Can I import my website or help articles?", a: "Not yet. Knowledge is written in the app today. Importing from a URL or a file is next." },
  { q: "How do I check an Agent before customers see it?", a: "Run sample messages in the test panel to see the decision, the reply and the sources. Nothing is sent. When you publish, you can roll back to an earlier version." },
  { q: "How much does it cost?", a: "Pricing is not published yet." },
  { q: "Is my data kept separate from other teams?", a: "Each workspace is isolated from the others, and the passwords and tokens for connected channels are stored encrypted." },
];

export function Faq() {
  return (
    <section id="faq" className="mx-auto w-full max-w-7xl scroll-mt-24 px-4 py-16 sm:px-6 lg:py-24">
      <div className="grid gap-10 lg:grid-cols-[minmax(0,4fr)_minmax(0,7fr)] lg:gap-14">
        <h2 className="text-balance font-heading text-4xl font-normal leading-[1.04] tracking-[-0.035em] text-foreground sm:text-5xl">Questions, answered.</h2>
        <div className="divide-y divide-border border-y border-border">
          {questions.map((item) => (
            <details key={item.q} className="group py-1">
              <summary className="flex cursor-pointer list-none items-center justify-between gap-4 rounded-md py-4 text-base font-medium text-foreground focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring [&::-webkit-details-marker]:hidden">
                {item.q}
                <Plus size={18} aria-hidden className="shrink-0 text-muted-foreground transition-transform duration-base group-open:rotate-45" />
              </summary>
              <p className="max-w-[60ch] pb-4 text-base leading-relaxed text-muted-foreground">{item.a}</p>
            </details>
          ))}
        </div>
      </div>
    </section>
  );
}
