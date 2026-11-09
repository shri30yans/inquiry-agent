(() => {
  const currentScript = document.currentScript;
  if (!currentScript) return;

  const channelID = currentScript.dataset.channelId;
  if (!channelID) {
    console.error("Inquiry chat: add data-channel-id to the embed script.");
    return;
  }
  const mountedChannels = window.__inquiryWidgetChannels || (window.__inquiryWidgetChannels = new Set());
  if (mountedChannels.has(channelID)) return;
  mountedChannels.add(channelID);

  const apiOrigin = new URL(currentScript.dataset.apiBase || currentScript.src, window.location.href).origin;
  const basePath = `${apiOrigin}/public/v1/websites/${encodeURIComponent(channelID)}`;
  const storageKey = `inquiry-widget:${channelID}:${window.location.origin}`;
  const mounted = window.__inquiryWidgetInstances || (window.__inquiryWidgetInstances = new Map());
  const commandAPI = window.inquiryWidget || function (command) {
    if (command === "reset") return Promise.all(Array.from(mounted.values(), (reset) => reset()));
    return Promise.reject(new Error("Unknown Inquiry widget command"));
  };
  window.inquiryWidget = commandAPI;

  const loadConfiguration = async () => {
    const response = await fetch(`${basePath}/config`, {
      headers: { Accept: "application/json" },
      credentials: "omit",
      cache: "no-store",
    });
    const value = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(value.error || `Configuration request failed (${response.status})`);
    if (!value || typeof value !== "object") throw new Error("Invalid widget configuration");
    return {
      title: boundedText(value.title, "Chat with us", 60),
      launcherLabel: boundedText(value.launcher_label, "Chat", 32),
      greeting: boundedText(value.greeting, "Hi there! How can we help?", 280),
      color: typeof value.color === "string" && /^#[0-9a-f]{6}$/i.test(value.color) ? value.color : "#2563eb",
      secondaryColor: typeof value.secondary_color === "string" && /^#[0-9a-f]{6}$/i.test(value.secondary_color) ? value.secondary_color : "#0f8278",
      roundness: ["rounded", "soft", "square"].includes(value.roundness) ? value.roundness : "rounded",
      sendIcon: ["arrow-up", "paper-plane", "arrow-right"].includes(value.send_icon) ? value.send_icon : "arrow-up",
      contactCapture: ["when_needed", "before_chat"].includes(value.contact_capture) ? value.contact_capture : "when_needed",
      contactFields: Array.isArray(value.contact_fields) ? value.contact_fields : [],
    };
  };

  const initialize = async () => {
    try {
      const config = await loadConfiguration();
      if (document.body) mount(config);
      else document.addEventListener("DOMContentLoaded", () => mount(config), { once: true });
    } catch (error) {
      mountedChannels.delete(channelID);
      console.error("Inquiry chat could not load. Check the channel ID and allowed website origins.", error);
    }
  };

  const mount = ({ title, launcherLabel, greeting, color, secondaryColor, roundness, sendIcon, contactCapture, contactFields }) => {
    if (!document.body) return;
    const host = document.createElement("div");
    host.setAttribute("data-inquiry-chat", channelID);
    host.style.setProperty("--iw-primary", color);
    host.style.setProperty("--iw-primary-foreground", primaryForeground(color));
    host.style.setProperty("--iw-secondary", secondaryColor);
    host.style.setProperty("--iw-secondary-foreground", primaryForeground(secondaryColor));
    const shape = {
      rounded: { panel: "24px", bubble: "17px", control: "999px", mark: "14px", launcher: "999px", close: "50%" },
      soft: { panel: "16px", bubble: "12px", control: "14px", mark: "10px", launcher: "14px", close: "10px" },
      square: { panel: "6px", bubble: "6px", control: "6px", mark: "5px", launcher: "6px", close: "5px" },
    }[roundness];
    host.style.setProperty("--iw-panel-radius", shape.panel);
    host.style.setProperty("--iw-bubble-radius", shape.bubble);
    host.style.setProperty("--iw-control-radius", shape.control);
    host.style.setProperty("--iw-mark-radius", shape.mark);
    host.style.setProperty("--iw-launcher-radius", shape.launcher);
    host.style.setProperty("--iw-close-radius", shape.close);
    const shadow = host.attachShadow({ mode: "open" });
    const stylesheet = document.createElement("link");
    stylesheet.rel = "stylesheet";
    stylesheet.href = new URL("v1.css", currentScript.src).href;
    shadow.append(stylesheet);

    const launcher = element("button", "launcher");
    launcher.type = "button";
    launcher.setAttribute("aria-expanded", "false");
    launcher.setAttribute("aria-controls", "panel");
    launcher.setAttribute("aria-label", `Open ${title}`);
    const mark = icon("chat");
    mark.classList.add("launcher-mark");
    launcher.append(mark, element("span", "launcher-label", launcherLabel));

    const panel = element("section", "panel");
    panel.id = "panel";
    panel.setAttribute("role", "dialog");
    panel.setAttribute("aria-label", title);
    panel.hidden = true;
    const header = element("header", "header");
    const headerCopy = element("div", "header-copy");
    const brandMark = element("span", "brand-mark", "i");
    brandMark.setAttribute("aria-hidden", "true");
    headerCopy.append(brandMark, element("strong", "", title), element("span", "", "Replies appear here"));
    const close = element("button", "close", "×");
    close.type = "button";
    close.setAttribute("aria-label", "Close chat");
    close.title = "Close chat";
    header.append(headerCopy, close);
    const messages = element("div", "messages");
    messages.setAttribute("aria-live", "polite");
    messages.setAttribute("aria-relevant", "additions text");
    messages.append(element("p", "greeting", greeting));
    const notice = element("p", "notice");
    notice.setAttribute("role", "status");
    notice.setAttribute("aria-live", "polite");
    const emailControl = element("section", "email-control");
    emailControl.hidden = true;
    const emailToggle = element("button", "email-toggle", "Email me this conversation");
    emailToggle.type = "button";
    emailToggle.setAttribute("aria-expanded", "false");
    emailToggle.setAttribute("aria-controls", "email-form");
    const emailForm = element("form", "email-form");
    emailForm.id = "email-form";
    emailForm.hidden = true;
    emailForm.noValidate = true;
    const emailLabel = element("label", "email-label", "Email address");
    const emailInput = element("input", "email-input");
    emailInput.type = "email";
    emailInput.name = "email";
    emailInput.autocomplete = "email";
    const emailError = element("span", "contact-error");
    emailError.id = "email-error";
    emailError.setAttribute("aria-live", "polite");
    emailInput.setAttribute("aria-describedby", emailError.id);
    emailLabel.append(emailInput, emailError);
    const emailSubmit = element("button", "email-submit", "Send conversation");
    emailSubmit.type = "submit";
    emailForm.append(emailLabel, emailSubmit);
    emailControl.append(emailToggle, emailForm);
    const form = element("form", "composer");
    const label = element("label", "visually-hidden", "Your message");
    label.htmlFor = "message";
    const input = element("textarea", "");
    input.id = "message";
    input.name = "message";
    input.rows = 1;
    input.maxLength = 16000;
    input.placeholder = "Write a message…";
    input.required = true;
    const send = element("button", "send");
    send.type = "submit";
    send.setAttribute("aria-label", "Send message");
    send.title = "Send message";
    send.append(icon(sendIcon));
    send.disabled = true;
    form.append(label, input, send);
    panel.append(header, messages, notice, emailControl, form, element("footer", "footer", "Powered by Inquiry"));
    shadow.append(launcher, panel);
    document.body.append(host);

    let session = null;
    let resumeCredential = readStoredCredential();
    let restored = false;
    let pollTimer;
    let retry = null;
    let pendingMessageID = null;
    let contactRequestPending = false;

    const reconnect = element("button", "reconnect", "Try again");
    reconnect.type = "button";
    reconnect.hidden = true;
    const noticeText = document.createElement("span");
    notice.replaceChildren(noticeText, reconnect);
    const showNotice = (message, isError = false, canReconnect = false) => {
      noticeText.textContent = message;
      notice.classList.toggle("error", isError);
      reconnect.hidden = !canReconnect;
    };

    const request = async (path, options = {}) => {
      const headers = { Accept: "application/json", ...(options.headers || {}) };
      if (options.body !== undefined) headers["Content-Type"] = "application/json";
      if (session?.token) headers.Authorization = `Bearer ${session.token}`;
      const response = await fetch(`${basePath}${path}`, {
        ...options,
        headers,
        credentials: "omit",
        cache: "no-store",
      });
      if (response.status === 204) return undefined;
      const payload = await response.json().catch(() => ({}));
      if (!response.ok) {
        const error = new Error(payload.error || `Request failed (${response.status})`);
        error.status = response.status;
        error.field_errors = payload.field_errors;
        throw error;
      }
      return payload;
    };

    const saveSession = (value) => {
      session = { token: value.token, expiresAt: value.expires_at };
      resumeCredential = value.token;
      window.localStorage.setItem(storageKey, resumeCredential);
    };

    const createSession = async () => {
      const saved = window.localStorage.getItem(storageKey);
      const value = await request("/sessions", { method: "POST", body: JSON.stringify(saved ? { token: saved } : {}) });
      saveSession(value);
    };

    const ensureSession = async () => {
      if (session && Date.parse(session.expiresAt) > Date.now() + 1000) return;
      session = null;
      await createSession();
    };

    const renderContactRequest = (item) => {
      const requestPayload = item.contact_request || {};
      const card = element("form", "contact-request");
      const title = element("strong", "contact-title", item.body);
      title.id = `contact-title-${item.id}`;
      card.setAttribute("aria-labelledby", title.id);
      card.append(title);
      if (requestPayload.state !== "requested") {
        card.append(element("p", "contact-complete", requestPayload.state === "answered" ? "Thanks, we’ll use those details to follow up." : "You can continue chatting without sharing contact details."));
        return card;
      }
      const qualificationFields = requestPayload.qualification_fields || [];
      const fields = qualificationFields.length
        ? qualificationFields
        : (requestPayload.fields || []).filter((field) => ["email", "phone", "name"].includes(field)).map((key) => ({ key, type: key === "email" ? "email" : key === "phone" ? "phone" : "text", label: key === "email" ? "Email" : key === "phone" ? "Phone" : "Name", required: (requestPayload.required_fields || []).includes(key) }));
      for (const field of fields) {
        const configured = contactFields.find((item) => item.name === field.key);
        const label = element("label", "contact-label", field.label || configured?.label || field.key);
        const input = element("input", "contact-input");
        input.name = field.key;
        input.type = field.type === "email" ? "email" : field.type === "phone" ? "tel" : field.type === "number" ? "number" : "text";
        input.autocomplete = field.key === "email" ? "email" : field.key === "phone" ? "tel" : field.key === "name" ? "name" : "off";
        input.required = Boolean(field.required) || (requestPayload.required_fields || []).includes(field.key);
        const error = element("span", "contact-error");
        error.id = `contact-error-${item.id}-${field}`;
        error.setAttribute("aria-live", "polite");
        input.setAttribute("aria-describedby", error.id);
        label.append(input, error);
        card.append(label);
      }
      const actions = element("div", "contact-actions");
      const submit = element("button", "contact-submit", "Send details");
      submit.type = "submit";
      const skip = element("button", "contact-skip", "Skip");
      skip.type = "button";
      actions.append(submit, skip);
      card.append(actions);
      const respond = async (action) => {
        const buttons = actions.querySelectorAll("button");
        buttons.forEach((button) => { button.disabled = true; });
        const body = { action };
        if (action === "answer") {
          if (qualificationFields.length) {
            body.fields = {};
            for (const input of card.querySelectorAll("input")) {
              const value = input.value.trim();
              if (value !== "") body.fields[input.name] = input.type === "number" ? Number(value) : value;
            }
          } else {
            for (const input of card.querySelectorAll("input")) body[input.name] = input.value.trim();
          }
        }
        try {
          await request("/contact-request", { method: "POST", body: JSON.stringify(body) });
          await refreshMessages();
        } catch (error) {
          if (error.field_errors) {
            for (const [field, message] of Object.entries(error.field_errors)) {
              const input = card.querySelector(`[name="${field}"]`);
              const errorNode = input?.parentElement.querySelector(".contact-error");
              if (errorNode) errorNode.textContent = message;
              if (input) input.setAttribute("aria-invalid", "true");
            }
          } else {
            showNotice("Could not save those details. Try again or skip.", true);
          }
        } finally {
          buttons.forEach((button) => { button.disabled = false; });
        }
      };
      card.addEventListener("submit", (event) => { event.preventDefault(); void respond("answer"); });
      skip.addEventListener("click", () => { void respond("skip"); });
      return card;
    };

    const renderMessages = (items, page) => {
      const greetingNode = messages.querySelector(".greeting");
      messages.replaceChildren();
      if (greetingNode) messages.append(greetingNode);
      contactRequestPending = false;
      for (const item of items || []) {
        if (item.kind === "contact_request" && item.contact_request) {
          if (item.contact_request.state === "requested") contactRequestPending = true;
          messages.append(renderContactRequest(item));
          continue;
        }
        const bubble = document.createElement("p");
        bubble.className = `bubble ${item.direction === "inbound" ? "visitor" : "team"}`;
        bubble.textContent = item.body;
        messages.append(bubble);
      }
      input.disabled = contactCapture === "before_chat" && contactRequestPending;
      send.disabled = input.disabled || !input.value.trim();
      emailControl.hidden = Boolean(page?.has_verified_email || page?.email_opted_in);
      messages.scrollTop = messages.scrollHeight;
    };

    const refreshMessages = async () => {
      if (!session || document.hidden || panel.hidden) return;
      try {
        if (Date.parse(session.expiresAt) <= Date.now() + 1000) await ensureSession();
        const page = await request("/messages?limit=50");
        renderMessages(page.messages, page);
        if (pendingMessageID) {
          const inboundIndex = page.messages.findIndex((item) => item.id === pendingMessageID && item.direction === "inbound");
          const hasReply = inboundIndex >= 0 && page.messages.slice(inboundIndex + 1).some((item) => item.direction === "outbound");
          if (hasReply) {
            pendingMessageID = null;
            showNotice("");
          }
        }
        return page;
      } catch (error) {
        if (error.status === 401) {
          session = null;
        }
        throw error;
      }
    };

    const restoreSession = async () => {
      if (restored) return;
      restored = true;
      try {
        await ensureSession();
        await refreshMessages();
      } catch (error) {
        if (error.status === 401) {
          session = null;
          showNotice("Couldn't reconnect. Try again", true, true);
        } else {
          showNotice("Couldn't reconnect. Try again", true, true);
        }
      }
    };

    const stopPolling = () => {
      if (pollTimer) window.clearInterval(pollTimer);
      pollTimer = undefined;
    };

    const startPolling = () => {
      stopPolling();
      if (session && !panel.hidden && !document.hidden) {
        pollTimer = window.setInterval(() => {
          refreshMessages().catch(() => showNotice("Couldn't reconnect. Try again", true, true));
        }, 5000);
      }
    };

    const openPanel = async () => {
      panel.hidden = false;
      launcher.setAttribute("aria-expanded", "true");
      launcher.hidden = true;
      showNotice(pendingMessageID ? "Thanks — we’ve received your message. Replies appear here." : "");
      await restoreSession();
      startPolling();
      input.focus();
    };

    const closePanel = () => {
      panel.hidden = true;
      launcher.hidden = false;
      launcher.setAttribute("aria-expanded", "false");
      launcher.focus();
      stopPolling();
    };

    const resetVisitor = async () => {
      if (!session && resumeCredential) {
        try { await ensureSession(); } catch (error) {
          if (error.status !== 401) throw error;
        }
      }
      if (session) await request("/session", { method: "DELETE" });
      session = null;
      resumeCredential = null;
      removeStoredCredential();
      stopPolling();
      renderMessages([]);
      showNotice("");
    };
    mounted.set(channelID, resetVisitor);
    window.addEventListener("storage", (event) => {
      if (event.key === storageKey) resumeCredential = event.newValue;
    });
    reconnect.addEventListener("click", async () => {
      reconnect.disabled = true;
      try { await ensureSession(); await refreshMessages(); showNotice(""); startPolling(); }
      catch { showNotice("Couldn't reconnect. Try again", true, true); }
      finally { reconnect.disabled = false; }
    });

    launcher.addEventListener("click", () => { void openPanel(); });
    close.addEventListener("click", closePanel);
    emailToggle.addEventListener("click", () => {
      const opening = emailForm.hidden;
      emailForm.hidden = !opening;
      emailToggle.setAttribute("aria-expanded", String(opening));
      if (opening) emailInput.focus();
    });
    emailInput.addEventListener("input", () => {
      emailError.textContent = "";
      emailInput.removeAttribute("aria-invalid");
    });
    emailForm.addEventListener("submit", async (event) => {
      event.preventDefault();
      emailError.textContent = "";
      emailInput.removeAttribute("aria-invalid");
      if (!emailInput.value.trim()) {
        emailError.textContent = "Enter your email address.";
        emailInput.setAttribute("aria-invalid", "true");
        emailInput.focus();
        return;
      }
      emailSubmit.disabled = true;
      try {
        await ensureSession();
        await request("/email-conversation", { method: "POST", body: JSON.stringify({ email: emailInput.value.trim() }) });
        emailControl.hidden = true;
        showNotice("Conversation email queued.");
      } catch (error) {
        if (error.field_errors?.email) {
          emailError.textContent = error.field_errors.email;
          emailInput.setAttribute("aria-invalid", "true");
          emailInput.focus();
        } else {
          showNotice("Could not email this conversation. Try again.", true);
        }
      } finally {
        emailSubmit.disabled = false;
      }
    });
    input.addEventListener("input", () => {
      input.style.height = "auto";
      input.style.height = `${Math.min(input.scrollHeight, 104)}px`;
      send.disabled = !input.value.trim();
    });
    input.addEventListener("keydown", (event) => {
      if (event.key === "Enter" && !event.shiftKey && !event.isComposing) {
        event.preventDefault();
        if (!send.disabled) form.requestSubmit();
      }
    });
    document.addEventListener("visibilitychange", () => {
      if (document.hidden) stopPolling();
      else startPolling();
    });
    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && !panel.hidden) closePanel();
    });

    form.addEventListener("submit", async (event) => {
      event.preventDefault();
      const body = input.value.trim();
      if (!body || send.disabled) return;
      if (!retry || retry.body !== body) retry = { body, id: createUUID() };
      send.disabled = true;
      input.disabled = true;
      showNotice("Sending…");
      let sent = false;
      try {
        await ensureSession();
        const sentMessage = await request("/messages", {
          method: "POST",
          body: JSON.stringify({ client_request_id: retry.id, body }),
        });
        retry = null;
        sent = true;
        input.value = "";
        input.style.height = "auto";
        pendingMessageID = sentMessage.id;
        try {
          await refreshMessages();
        } catch {
          showNotice("Thanks — we’ve received your message. Replies appear here.");
        }
        if (pendingMessageID) showNotice("Thanks — we’ve received your message. Replies appear here.");
        startPolling();
      } catch (error) {
        if (sent) {
          showNotice("Your message was sent. Replies will appear here when available.");
        } else {
          if (error.status === 401) {
            session = null;
          }
          showNotice(error.status === 403
            ? "This website is not enabled for chat. Please contact the site owner."
            : "Could not send your message. Check your connection and try again.", true);
        }
      } finally {
        send.disabled = !input.value.trim();
        input.disabled = false;
        input.focus();
      }
    });
  };

  initialize();

  function boundedText(value, fallback, maxLength) {
    if (typeof value !== "string") return fallback;
    const text = value.trim();
    return text && Array.from(text).length <= maxLength ? text : fallback;
  }

  function primaryForeground(hex) {
    const channels = [1, 3, 5].map((index) => Number.parseInt(hex.slice(index, index + 2), 16) / 255);
    const [red = 0, green = 0, blue = 0] = channels.map((value) =>
      value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4,
    );
    const luminance = 0.2126 * red + 0.7152 * green + 0.0722 * blue;
    const whiteContrast = 1.05 / (luminance + 0.05);
    const darkContrast = (luminance + 0.05) / 0.05;
    return whiteContrast >= darkContrast ? "#ffffff" : "#111827";
  }

  function readStoredCredential() {
    try { return window.localStorage.getItem(storageKey); }
    catch { return null; }
  }

  function removeStoredCredential() {
    try { window.localStorage.removeItem(storageKey); } catch { /* Storage may be disabled. */ }
  }

  function createUUID() {
    if (window.crypto?.randomUUID) return window.crypto.randomUUID();
    const bytes = new Uint8Array(16);
    window.crypto.getRandomValues(bytes);
    bytes[6] = (bytes[6] & 0x0f) | 0x40;
    bytes[8] = (bytes[8] & 0x3f) | 0x80;
    const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
    return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
  }

  function element(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  function icon(kind) {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("fill", "none");
    svg.setAttribute("stroke", "currentColor");
    svg.setAttribute("stroke-width", "2");
    svg.setAttribute("stroke-linecap", "round");
    svg.setAttribute("stroke-linejoin", "round");
    svg.setAttribute("aria-hidden", "true");
    if (kind === "arrow-up") {
      const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
      path.setAttribute("d", "M12 19V5m-7 7 7-7 7 7");
      svg.append(path);
    } else if (kind === "paper-plane") {
      const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
      path.setAttribute("d", "M22 2 15 22l-4-9-9-4 20-7ZM22 2 11 13");
      svg.append(path);
    } else if (kind === "arrow-right") {
      const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
      path.setAttribute("d", "M5 12h14m-7-7 7 7-7 7");
      svg.append(path);
    } else {
      const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
      path.setAttribute("d", "M20 11.5a7.5 7.5 0 0 1-7.5 7.5H5l1.8-3.2A7.5 7.5 0 1 1 20 11.5Z");
      svg.append(path);
    }
    return svg;
  }
})();
