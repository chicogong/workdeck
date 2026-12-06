import SwiftUI
import WebKit

/// Only document rendering and multi-field protocol editors use WebKit.
/// Selection, capture, decisions, dragging and split views are owned by AppKit/SwiftUI.
struct EmbeddedPanel: NSViewRepresentable {
  let model: WorkspaceModel
  let route: PanelRoute
  func makeCoordinator() -> Coordinator { Coordinator(model: model, route: route) }
  func makeNSView(context: Context) -> WKWebView {
    let config = WKWebViewConfiguration()
    config.websiteDataStore = .nonPersistent()
    config.userContentController.add(context.coordinator, name: "workdeckPanel")
    let web = WKWebView(frame: .zero, configuration: config)
    web.navigationDelegate = context.coordinator
    web.uiDelegate = context.coordinator
    var components = URLComponents(url: model.api.endpoint, resolvingAgainstBaseURL: false)!
    components.queryItems = [
      URLQueryItem(name: "panel", value: route.action),
      URLQueryItem(name: "arg", value: route.argument),
    ]
    web.load(URLRequest(url: components.url!))
    return web
  }
  func updateNSView(_ nsView: WKWebView, context: Context) {}
  static func dismantleNSView(_ web: WKWebView, coordinator: Coordinator) {
    coordinator.active = false
    web.configuration.userContentController.removeScriptMessageHandler(forName: "workdeckPanel")
    web.stopLoading()
  }
  @MainActor
  final class Coordinator: NSObject, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler {
    let model: WorkspaceModel
    let route: PanelRoute
    var active = true
    init(model: WorkspaceModel, route: PanelRoute) {
      self.model = model
      self.route = route
    }
    func userContentController(_ c: WKUserContentController, didReceive message: WKScriptMessage) {
      let origin = message.frameInfo.securityOrigin
      guard active, message.frameInfo.isMainFrame, origin.host == model.api.endpoint.host,
        origin.port == model.api.endpoint.port,
        let body = message.body as? [String: String]
      else { return }
      if body["event"] == "close" {
        model.route = nil
        return
      }
      guard body["event"] == "saved" else { return }
      Task {
        await model.refresh()
        guard active, model.route == route else { return }
        if let id = body["id"], let r = model.records.first(where: { $0.id == id }) {
          if r.state == "agent" { model.panel("agent", r.title) } else { model.reveal(r) }
        } else {
          model.route = nil
        }
      }
    }
    func webView(
      _ web: WKWebView, decidePolicyFor action: WKNavigationAction,
      decisionHandler: @escaping (WKNavigationActionPolicy) -> Void
    ) {
      guard let url = action.request.url else {
        decisionHandler(.cancel)
        return
      }
      if url.scheme == "http", url.host == model.api.endpoint.host,
        url.port == model.api.endpoint.port
      {
        decisionHandler(.allow)
        return
      }
      if action.navigationType == .linkActivated, url.scheme == "https" {
        NSWorkspace.shared.open(url)
      }
      decisionHandler(.cancel)
    }
    func webView(
      _ web: WKWebView, createWebViewWith configuration: WKWebViewConfiguration,
      for action: WKNavigationAction, windowFeatures: WKWindowFeatures
    ) -> WKWebView? {
      if action.navigationType == .linkActivated, let u = action.request.url, u.scheme == "https" {
        NSWorkspace.shared.open(u)
      }
      return nil
    }
  }
}
