import { addressKind } from "./plainHTTP";

// The browser's own idea of a URL's host: lower case, IPv6 in brackets, short IPv4 forms written out.
const kindOf = (url: string, secureCookies = true) => addressKind(new URL(url), secureCookies);

describe("addressKind", () => {
  it.each([
    "http://cassetta.lan",
    "http://192.168.1.10:8080",
    "http://localhost.example.org",
    "http://notlocalhost",
    "http://127.0.0.1.nip.io",
    "http://[2001:db8::1]:8080",
  ])("%s is insecure", (url) => {
    expect(kindOf(url)).toBe("insecure");
    expect(kindOf(url, false)).toBe("ok");
    expect(kindOf(url.replace("http:", "https:"))).toBe("ok");
  });

  it.each([
    "http://localhost:8080",
    "http://LOCALHOST",
    "http://cassetta.localhost",
    "http://127.0.0.1:8080",
    "http://127.1",
    "http://[::1]:8080",
  ])("%s is this computer", (url) => {
    expect(kindOf(url)).toBe("localhost");
    expect(kindOf(url, false)).toBe("ok");
    expect(kindOf(url.replace("http:", "https:"))).toBe("ok");
  });
});
