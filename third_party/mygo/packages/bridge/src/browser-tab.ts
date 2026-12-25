// Entry point of the script a browser tab of `mygo dev` runs before the
// bridge (devbrowser.go in package mygo): it lends the bridge, configured
// with the endpoint of the tab, the transport of browsers, which windows'
// pages never need, so that their bridge does not carry it.
import { browserTransport } from "./browser";
import { BROWSER_TRANSPORT } from "./transport";

(() => {
  const w = window as any;
  if (w[BROWSER_TRANSPORT]) return;
  Object.defineProperty(w, BROWSER_TRANSPORT, {
    value: (endpoint: string, secret: string) =>
      browserTransport(endpoint, secret, {
        fetch: w.fetch.bind(w), // before the page can put its own in its place
        EventSource: w.EventSource,
        receive: (messages) => w.__mygo.receive(messages),
        reload: () => w.location.reload(),
        setTimeout: (fn, ms) => w.setTimeout(fn, ms),
      }),
  });
})();
