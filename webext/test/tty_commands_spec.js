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

  it("opens localhost with a port and no scheme", () => {
    expect(commands._getURLfromUserInput("localhost:8080")).to.equal(
      "http://localhost:8080"
    );
  });

  it("opens a dotless host with a port, path, and query and no scheme", () => {
    expect(
      commands._getURLfromUserInput("wso2-apim:8080/store?item=2#details")
    ).to.equal("http://wso2-apim:8080/store?item=2#details");
  });

  it("still searches for a colon followed by a nonnumeric value", () => {
    expect(commands._getURLfromUserInput("site:intranet")).to.equal(
      "https://search/?q=site:intranet"
    );
  });

  it("still searches for plain words", () => {
    expect(commands._getURLfromUserInput("hello world")).to.equal(
      "https://search/?q=hello world"
    );
  });
});
