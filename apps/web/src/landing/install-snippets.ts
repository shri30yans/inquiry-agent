/** Placeholders, not real hosts or IDs. They mirror docs/website-api.md. */
export const widgetSnippet = `<script async
  src="https://YOUR-INQUIRY-HOST/public/widget/v1.js"
  data-channel-id="YOUR_CHANNEL_ID"></script>`;

export const apiSnippet = `curl -X POST 'https://YOUR-INQUIRY-HOST/public/v1/websites/YOUR_CHANNEL_ID/sessions' \\
  -H 'Origin: https://shop.example.com' \\
  -H 'Content-Type: application/json' \\
  -d '{}'`;

export const identitySnippet = `import { createHmac } from "node:crypto";

// On your server, never in the browser.
const claim = Buffer.from(JSON.stringify({
  external_id: user.id,
  email: user.email,
  expires_at: Math.floor(Date.now() / 1000) + 240,
})).toString("base64url");

const signature = createHmac("sha256", process.env.INQUIRY_IDENTITY_SECRET)
  .update(claim)
  .digest("hex");

// Send { claim, signature } to POST /identity`;
