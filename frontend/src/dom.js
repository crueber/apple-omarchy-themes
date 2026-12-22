const BOOL_PROPS = new Set([
  "disabled",
  "checked",
  "selected",
  "muted",
  "loop",
  "autoplay",
  "playsInline",
  "controls",
  "required",
  "readOnly",
]);

function appendChild(parent, child) {
  if (child === null || child === undefined || child === false || child === true) {
    return;
  }
  if (Array.isArray(child)) {
    for (const item of child) {
      appendChild(parent, item);
    }
    return;
  }
  if (child instanceof Node) {
    parent.appendChild(child);
    return;
  }
  parent.appendChild(document.createTextNode(String(child)));
}

/**
 * Safely creates a DOM element without using innerHTML on dynamic data.
 */
export function el(tag, attrs = null, ...children) {
  const node = document.createElement(tag);
  if (attrs) {
    for (const [key, val] of Object.entries(attrs)) {
      if (val === null || val === undefined || val === false) {
        if (BOOL_PROPS.has(key)) {
          node[key] = false;
        }
        continue;
      }
      if (key === "className") {
        node.className = val;
      } else if (key === "style" && typeof val === "object") {
        for (const [sk, sv] of Object.entries(val)) {
          if (sv === null || sv === undefined || sv === false) continue;
          if (sk.startsWith("--")) {
            node.style.setProperty(sk, String(sv));
          } else {
            node.style[sk] = String(sv);
          }
        }
      } else if (key === "dataset" && typeof val === "object") {
        for (const [dk, dv] of Object.entries(val)) {
          if (dv !== null && dv !== undefined) {
            node.dataset[dk] = String(dv);
          }
        }
      } else if (key.startsWith("on") && typeof val === "function") {
        node.addEventListener(key.slice(2).toLowerCase(), val);
      } else if (BOOL_PROPS.has(key)) {
        node[key] = Boolean(val);
      } else if (key === "value") {
        node.value = String(val);
      } else if (val === true) {
        node.setAttribute(key, "");
      } else {
        node.setAttribute(key, String(val));
      }
    }
  }
  for (const child of children) {
    appendChild(node, child);
  }
  return node;
}

/**
 * Replaces all child nodes of `parent` safely.
 */
export function setChildren(parent, ...children) {
  parent.textContent = "";
  for (const child of children) {
    appendChild(parent, child);
  }
}

/**
 * Creates a reusable accessible toggle switch matching `.toggle`.
 */
export function createToggle({ on, label, onToggle }) {
  return el(
    "button",
    {
      type: "button",
      className: `toggle ${on ? "on" : ""}`,
      "aria-label": label,
      "aria-pressed": on ? "true" : "false",
      onClick: onToggle,
    },
    el("span", { className: "toggle-knob" })
  );
}
