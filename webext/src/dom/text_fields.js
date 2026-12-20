// These `<input>`s aren't for typing into, ENTER means something else for them
const NON_TEXT_INPUTS = [
  "button",
  "checkbox",
  "color",
  "file",
  "image",
  "radio",
  "range",
  "reset",
  "submit",
];

// Some sites, notably Google, use a <textarea> for what is really a one line search box.
// Only trust explicit hints from the site, because plenty of genuinely multi-line boxes,
// like those in chat apps, also start out with a single row.
function isSearchTextarea(element) {
  return (
    element.tagName === "TEXTAREA" &&
    (["combobox", "searchbox"].includes(element.getAttribute("role")) ||
      ["search", "go"].includes(element.getAttribute("enterkeyhint")))
  );
}

// Does pressing ENTER in this element submit it, rather than add a new line?
function submitsOnEnter(element) {
  if (element.tagName === "INPUT") {
    return !NON_TEXT_INPUTS.includes(element.type);
  }
  return isSearchTextarea(element);
}

// Changing a field from a script doesn't trigger any events. But many sites keep their own
// copy of what's typed, so without an event they think that the field is still empty.
function setText(element, text) {
  const property =
    element.getAttribute("role") == "textbox" ? "innerHTML" : "value";
  if (element[property] === text) return;
  element[property] = text;
  element.dispatchEvent(
    new InputEvent("input", { inputType: "insertText", bubbles: true })
  );
}

// Browsers don't do the default action of synthetic key events, so after giving the page
// its chance to handle the key we need to submit the form ourselves.
function pressEnter(element) {
  const form = element.form;
  const press = (type) =>
    element.dispatchEvent(
      new KeyboardEvent(type, {
        key: "Enter",
        code: "Enter",
        keyCode: 13,
        which: 13,
        bubbles: true,
        cancelable: true,
      })
    );
  // Older Firefoxes do submit for a synthetic keypress, so make sure not to submit twice
  let is_submitted = false;
  const note_submit = () => (is_submitted = true);
  if (form) form.addEventListener("submit", note_submit, true);
  const is_unhandled = press("keydown") && press("keypress");
  if (form) form.removeEventListener("submit", note_submit, true);
  if (form && is_unhandled && !is_submitted) submitForm(form);
  press("keyup");
}

// Like a real browser, prefer clicking the form's default button
function submitForm(form) {
  const button = Array.from(form.elements).find((e) => e.type === "submit");
  if (button) {
    button.click();
  } else {
    form.requestSubmit();
  }
}

export { submitsOnEnter, setText, pressEnter };
