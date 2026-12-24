package api

// tjsContent is the self-hosted tracking script served at /t.js.
const tjsContent = `(function () {
  "use strict";
  if (typeof window === "undefined" || typeof document === "undefined") return;
  if (window.Polaris && window.Polaris.__loaded) return;

  var VISITOR_KEY = "polaris_vid";
  var SESSION_KEY = "polaris_sid";
  var memVid = null;
  var memSid = null;
  var pageviewSent = false;

  function uuid() {
    try {
      if (window.crypto && typeof window.crypto.randomUUID === "function") return window.crypto.randomUUID();
    } catch (e) {}
    var s = "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx";
    return s.replace(/[xy]/g, function (c) {
      var r = (Math.random() * 16) | 0;
      var v = c === "x" ? r : (r & 0x3) | 0x8;
      return v.toString(16);
    });
  }
  function getVisitorId() {
    try {
      var v = window.localStorage.getItem(VISITOR_KEY);
      if (!v) { v = uuid(); window.localStorage.setItem(VISITOR_KEY, v); }
      return v;
    } catch (e) {
      if (!memVid) memVid = uuid();
      return memVid;
    }
  }
  function getSessionId() {
    try {
      var s = window.sessionStorage.getItem(SESSION_KEY);
      if (!s) { s = uuid(); window.sessionStorage.setItem(SESSION_KEY, s); }
      return s;
    } catch (e) {
      if (!memSid) memSid = uuid();
      return memSid;
    }
  }
  function classifySource(ref) {
    if (!ref) return "direct";
    var host = "";
    try { host = new URL(ref, window.location.href).hostname.toLowerCase(); } catch (e) { return "direct"; }
    var self = (window.location.hostname || "").toLowerCase();
    if (!host || host === self) return "direct";
    if (/(chatgpt\.com|openai\.com|perplexity\.ai|gemini\.google\.com|bard\.google\.com|claude\.ai|copilot\.microsoft\.com|doubao\.com|kimi\.|deepseek\.com|yuanbao\.tencent\.com|yiyan\.baidu\.com|tongyi\.aliyun\.com|metaso\.cn|grok\.com|x\.ai)/.test(host)) return "ai";
    if (/bing\.com$/.test(host) && ref.indexOf("/chat") > -1) return "ai";
    if (/(google\.|bing\.com$|baidu\.com$|so\.com$|sogou\.com$|yandex\.|duckduckgo\.com$|naver\.com$|ecosia\.org$)/.test(host)) return "search";
    if (/(weibo\.|weixin\.|wechat\.|zhihu\.com$|xiaohongshu\.com$|douyin\.com$|tiktok\.com$|twitter\.com$|x\.com$|facebook\.com$|linkedin\.com$|reddit\.com$|youtube\.com$|bilibili\.com$)/.test(host)) return "social";
    return "external";
  }
  function buildPayload(event, extra) {
    var path = window.location.pathname + window.location.search;
    var payload = {
      event: event || "pageview",
      path: path,
      title: document.title || "",
      referer: document.referrer || "",
      visitor_id: getVisitorId(),
      session_id: getSessionId(),
      screen: (window.screen ? window.screen.width + "x" + window.screen.height : ""),
      language: (navigator.language || "")
    };
    payload.script_source = classifySource(payload.referer);
    if (extra && typeof extra === "object") {
      for (var k in extra) {
        if (Object.prototype.hasOwnProperty.call(extra, k)) payload[k] = extra[k];
      }
    }
    return payload;
  }
  function send(payload) {
    var url = "/api/v1/track";
    var body = JSON.stringify(payload);
    try {
      if (navigator.sendBeacon && navigator.sendBeacon(url, body)) return;
    } catch (e) {}
    try {
      if (window.fetch) {
        window.fetch(url, {
          method: "POST",
          body: body,
          headers: { "Content-Type": "application/json" },
          keepalive: true,
          credentials: "omit"
        }).catch(function () {});
      }
    } catch (e) {}
  }
  function track(event, extra) {
    try { send(buildPayload(event || "pageview", extra)); } catch (e) {}
  }
  function pageview() {
    if (pageviewSent) return;
    pageviewSent = true;
    track("pageview");
  }
  window.Polaris = { track: track, pageview: pageview, version: "1.0", __loaded: true };
  if (document.readyState === "complete") pageview();
  else window.addEventListener("load", pageview, { once: true });
})();
`
