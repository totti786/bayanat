// The few things HTML and HTMX cannot do alone. Every page works without them,
// except adding lines to an invoice.
(() => {
  "use strict";
  const $ = (s, el = document) => el.querySelector(s);
  const $$ = (s, el = document) => [...el.querySelectorAll(s)];

  // HTMX leaves error pages alone unless told otherwise.
  document.addEventListener("htmx:beforeSwap", (e) => {
    if (e.detail.xhr.status === 422) e.detail.shouldSwap = true;
  });

  document.addEventListener("click", async (e) => {
    const copy = e.target.closest("[data-copy]");
    if (copy) {
      const field = document.getElementById(copy.dataset.copy);
      field.select();
      try { await navigator.clipboard.writeText(field.value); } catch { document.execCommand("copy"); }
      const label = copy.textContent;
      copy.textContent = copy.dataset.done;
      setTimeout(() => { copy.textContent = label; }, 1600);
    }
    // One small menu open at a time, closed by a click elsewhere.
    for (const d of $$("details.mini[open]")) if (!d.contains(e.target)) d.open = false;
  });

  document.addEventListener("change", (e) => {
    if (e.target.matches("[data-submit]")) e.target.form.requestSubmit();
  });

  // Chart: the figures of a month, on hover, focus or touch.
  const show = (li, on) => { if (li) $(".tip", li).hidden = !on; };
  const over = (on) => (e) => show(e.target.closest?.("[data-tip]"), on);
  document.addEventListener("focusin", over(true));
  document.addEventListener("focusout", over(false));
  for (const li of $$("[data-tip]")) {
    li.addEventListener("pointerenter", () => show(li, true));
    li.addEventListener("pointerleave", () => { if (li !== document.activeElement) show(li, false); });
  }

  // ---- the invoice form ----
  const form = $("[data-editor]");
  if (!form) return;
  const lines = $("#lines"), blank = $("#line");
  const redraw = () => form.dispatchEvent(new Event("rows"));

  const add = (values = {}) => {
    const li = blank.content.firstElementChild.cloneNode(true);
    for (const [name, v] of Object.entries(values)) $(`[name=${name}]`, li).value = v || "";
    // A line nobody has touched yet makes way for the new one.
    const last = lines.lastElementChild;
    if (last && Object.keys(values).length && $$("input, textarea", last).every((f) => !f.value || f.name === "itemQuantity")) last.remove();
    lines.append(li);
    return li;
  };
  const first = (li) => $$("input", li).find((f) => f.offsetParent)?.focus();

  form.addEventListener("click", (e) => {
    const li = e.target.closest(".line");
    if (e.target.closest("[data-add]")) first(add());
    else if (e.target.closest("[data-remove]")) {
      const next = li.nextElementSibling || li.previousElementSibling;
      li.remove();
      first(next);
      redraw();
    } else if (e.target.closest("[data-up]")) {
      li.previousElementSibling?.before(li);
      $("[data-up]", li).focus();
      redraw();
    }
  });

  form.addEventListener("change", (e) => {
    const f = e.target;
    if (f.matches("[data-catalog]")) {
      const d = f.selectedOptions[0].dataset;
      add({ itemTitle: d.title, itemTitleAr: d.titleAr, itemDescription: d.description, itemPrice: d.price, itemRate: d.rate });
      f.value = "";
      redraw();
    } else if (f.name === "client") {
      // What was agreed with this client: language, currency and days to pay.
      const d = f.selectedOptions[0].dataset;
      if (d.lang) { const r = $(`[name=lang][value="${d.lang}"]`, form); if (r) { r.checked = true; styles(); } }
      if (d.currency && [...form.currency.options].some((o) => o.value === d.currency)) form.currency.value = d.currency;
      if (d.terms && form.issueDate.value) {
        const due = new Date(form.issueDate.value + "T00:00:00Z");
        due.setUTCDate(due.getUTCDate() + Number(d.terms));
        form.dueDate.value = due.toISOString().slice(0, 10);
      }
    } else if (f.name === "lang") styles();
  });

  const styles = () => {
    const lang = form.elements.lang.value;
    for (const img of $$("[data-style]", form)) img.src = `/styles/${img.dataset.style}/${lang}?v=${img.dataset.v}`;
  };

  // Enter moves on within a line instead of saving a half-written invoice.
  form.addEventListener("keydown", (e) => {
    if (e.key !== "Enter" || e.target.tagName !== "INPUT" || e.isComposing) return;
    e.preventDefault();
    const li = e.target.closest(".line");
    if (!li) return;
    const fields = $$("input", li).filter((f) => f.offsetParent);
    const next = fields[fields.indexOf(e.target) + 1];
    if (next) next.focus();
    else first(li.nextElementSibling || add());
  });

  // Do not lose work by accident.
  let dirty = false, sent = false;
  form.addEventListener("input", () => { dirty = true; });
  form.addEventListener("submit", () => { sent = true; });
  addEventListener("beforeunload", (e) => { if (dirty && !sent) e.preventDefault(); });
})();
