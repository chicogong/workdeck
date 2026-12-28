import SwiftUI
import WebKit

/// Only document rendering and multi-field protocol editors use WebKit.
/// Selection, capture, decisions, dragging and split views are owned by AppKit/SwiftUI.
@MainActor private let sharedPanelProcessPool = WKProcessPool()

struct EmbeddedPanel: NSViewRepresentable {
  let model: WorkspaceModel
  let route: PanelRoute
  func makeCoordinator() -> Coordinator { Coordinator(model: model, route: route) }
  private func requestURL(for route: PanelRoute) -> URL {
    var components = URLComponents(url: model.api.endpoint, resolvingAgainstBaseURL: false)!
    components.queryItems = [
      URLQueryItem(name: "panel", value: route.action),
      URLQueryItem(name: "arg", value: route.argument),
    ]
    return components.url!
  }
  func makeNSView(context: Context) -> WKWebView {
    let config = WKWebViewConfiguration()
    config.processPool = sharedPanelProcessPool
    config.websiteDataStore = .nonPersistent()
    config.userContentController.add(context.coordinator, name: "workdeckPanel")
    let web = WKWebView(frame: .zero, configuration: config)
    web.navigationDelegate = context.coordinator
    web.uiDelegate = context.coordinator
    web.load(URLRequest(url: requestURL(for: route)))
    return web
  }
  func updateNSView(_ nsView: WKWebView, context: Context) {
    guard context.coordinator.route != route else { return }
    context.coordinator.route = route
    nsView.load(URLRequest(url: requestURL(for: route)))
  }
  static func dismantleNSView(_ web: WKWebView, coordinator: Coordinator) {
    coordinator.active = false
    web.configuration.userContentController.removeScriptMessageHandler(forName: "workdeckPanel")
    web.stopLoading()
  }
  @MainActor
  final class Coordinator: NSObject, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler {
    let model: WorkspaceModel
    var route: PanelRoute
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
      // The coordinator can be reused for another panel while refresh() is pending,
      // so judge the result against the route that sent this event.
      let originatingRoute = route
      Task {
        await model.refresh()
        guard Self.shouldApplySavedPanelResult(
          active: active, originatingRoute: originatingRoute, coordinatorRoute: route,
          modelRoute: model.route)
        else { return }
        if let id = body["id"], let r = model.record(for: id) {
          if r.state == "agent" { model.showAgent(r.title) } else { model.reveal(r) }
        } else {
          model.route = nil
        }
      }
    }
    static func shouldApplySavedPanelResult(
      active: Bool, originatingRoute: PanelRoute, coordinatorRoute: PanelRoute,
      modelRoute: PanelRoute?
    ) -> Bool {
      active && coordinatorRoute == originatingRoute && modelRoute == originatingRoute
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
