import { expect } from "chai";
import { setText } from "dom/text_fields";

function field(tagName, attributes = {}) {
  return {
    tagName,
    type: attributes.type || "text",
    getAttribute: (name) => attributes[name] || null,
  };
}

describe("Text fields", () => {
  describe("setText()", () => {
    const original = global.InputEvent;

    beforeEach(() => {
      global.InputEvent = function (type, init) {
        Object.assign(this, init, { type });
      };
    });

    afterEach(() => {
      global.InputEvent = original;
    });

    it("tells the page about new text, but only when it changed", () => {
      const seen = [];
      const input = field("INPUT");
      input.value = "";
      input.dispatchEvent = (event) => seen.push([event.type, input.value]);
      setText(input, "a");
      setText(input, "a");
      expect(seen).to.deep.equal([["input", "a"]]);
    });
  });
});
