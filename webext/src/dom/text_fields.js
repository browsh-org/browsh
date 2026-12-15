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

export { setText };
