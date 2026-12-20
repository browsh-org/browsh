import { expect } from "chai";
import utils from "utils";
import TTYCommandsMixin from "background/tty_commands_mixin";

describe("URL bar input", () => {
  let commands;

  beforeEach(() => {
    const Commands = utils.mixins(TTYCommandsMixin);
    commands = new Commands();
    commands.config = { default_search_engine_base: "https://search/?q=" };
  });

  it("opens an IPv6 URL rather than searching for it", () => {
    expect(commands._getURLfromUserInput("http://[::1]:8080")).to.equal(
      "http://[::1]:8080"
    );
  });

  it("opens about:blank rather than searching for it", () => {
    expect(commands._getURLfromUserInput("about:blank")).to.equal(
      "about:blank"
    );
  });

  it("opens a dotless host with a hyphenated path", () => {
    expect(
      commands._getURLfromUserInput("http://localhost:8080/foo-bar")
    ).to.equal("http://localhost:8080/foo-bar");
  });

  it("still searches for plain words", () => {
    expect(commands._getURLfromUserInput("hello world")).to.equal(
      "https://search/?q=hello world"
    );
  });
});

describe("Navigation commands", () => {
  let commands, calls;

  beforeEach(() => {
    const Commands = utils.mixins(TTYCommandsMixin);
    commands = new Commands();
    commands.currentTab = () => ({ id: 7 });
    commands.log = () => {};
    calls = [];
    const record = (name) => (id) => {
      calls.push([name, id]);
      return Promise.reject(new Error("no history"));
    };
    global.browser = {
      tabs: {
        goBack: record("goBack"),
        goForward: record("goForward"),
        reload: record("reload"),
      },
    };
  });

  afterEach(() => {
    delete global.browser;
  });

  it("navigates the current tab", () => {
    commands.handleTerminalMessage("/history_back");
    commands.handleTerminalMessage("/history_forward");
    commands.handleTerminalMessage("/reload");
    expect(calls).to.deep.equal([
      ["goBack", 7],
      ["goForward", 7],
      ["reload", 7],
    ]);
  });
});
