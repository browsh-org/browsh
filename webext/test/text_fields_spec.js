import { expect } from "chai";
import { pressEnter, setText, submitsOnEnter } from "dom/text_fields";

function field(tagName, attributes = {}) {
  return {
    tagName,
    type: attributes.type || "text",
    getAttribute: (name) => attributes[name] || null,
  };
}

describe("Text fields", () => {
  describe("submitsOnEnter()", () => {
    it("is true for text inputs but not for buttons", () => {
      expect(submitsOnEnter(field("INPUT"))).to.equal(true);
      expect(submitsOnEnter(field("INPUT", { type: "submit" }))).to.equal(
        false
      );
    });

    it("is true only for textareas used as a search box", () => {
      expect(submitsOnEnter(field("TEXTAREA", { role: "combobox" }))).to.equal(
        true
      );
      expect(
        submitsOnEnter(field("TEXTAREA", { enterkeyhint: "search" }))
      ).to.equal(true);
      expect(submitsOnEnter(field("TEXTAREA", { rows: "1" }))).to.equal(false);
    });
  });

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

  describe("pressEnter()", () => {
    let submits, listener, original;

    beforeEach(() => {
      submits = 0;
      listener = null;
      original = global.KeyboardEvent;
      global.KeyboardEvent = function (type, init) {
        Object.assign(this, init, { type });
      };
    });

    afterEach(() => {
      global.KeyboardEvent = original;
    });

    function inForm(elements, dispatchEvent) {
      const form = {
        elements,
        addEventListener: (_, callback) => (listener = callback),
        removeEventListener: () => {},
        requestSubmit: () => submits++,
      };
      return { form, dispatchEvent };
    }

    it("submits the form", () => {
      pressEnter(inForm([], () => true));
      expect(submits).to.equal(1);
    });

    it("clicks the form's submit button", () => {
      let clicks = 0;
      pressEnter(
        inForm([{ type: "submit", click: () => clicks++ }], () => true)
      );
      expect([clicks, submits]).to.deep.equal([1, 0]);
    });

    it("doesn't submit when the page handled the key", () => {
      pressEnter(inForm([], (event) => event.type !== "keydown"));
      expect(submits).to.equal(0);
    });

    it("doesn't submit twice when the browser already did", () => {
      pressEnter(
        inForm([], (event) => {
          if (event.type === "keypress") listener();
          return true;
        })
      );
      expect(submits).to.equal(0);
    });
  });
});
